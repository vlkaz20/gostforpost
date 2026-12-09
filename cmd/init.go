package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/vlkaz20/gostforpost/internal/config"
	"github.com/vlkaz20/gostforpost/internal/schema"
)

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Create query_execution_log and verify pg_stat_statements",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()
		dsn, err := resolveDSN(ctx)
		if err != nil {
			return err
		}
		pool, err := config.Open(ctx, dsn, nil)
		if err != nil {
			return err
		}
		defer pool.Close()

		tx, err := pool.Begin(ctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(ctx) //nolint:errcheck // no-op after Commit
		if _, err := tx.Exec(ctx, schema.SQL); err != nil {
			return fmt.Errorf("apply schema: %w", err)
		}
		if _, err := tx.Exec(ctx, schema.FunctionsSQL); err != nil {
			return fmt.Errorf("apply functions: %w", err)
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
		fmt.Println("✓ schema applied: query_execution_log, gost_* report functions")

		if _, extErr := pool.Exec(ctx, "CREATE EXTENSION IF NOT EXISTS pg_stat_statements"); extErr != nil {
			fmt.Printf("warning: query logging is ready, but pg_stat_statements could not be enabled: %v\n", extErr)
			fmt.Println("         To enable it, add pg_stat_statements to shared_preload_libraries and restart PostgreSQL.")
			return nil
		}

		var n int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM pg_stat_statements").Scan(&n); err != nil {
			fmt.Printf("warning: query logging is ready, but pg_stat_statements is unavailable: %v\n", err)
			fmt.Println("         To enable it, add pg_stat_statements to shared_preload_libraries and restart PostgreSQL.")
			return nil
		}
		fmt.Printf("✓ pg_stat_statements available (%d rows)\n", n)
		return nil
	},
}

func init() { rootCmd.AddCommand(initCmd) }
