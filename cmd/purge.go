package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/vlkaz20/gostforpost/internal/config"
)

var purgeOlderThan string

const purgeSQL = `DELETE FROM query_execution_log WHERE started_at < now() - $1::interval`

var purgeCmd = &cobra.Command{
	Use:   "purge",
	Short: "Delete rows older than the given interval",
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

		tag, err := pool.Exec(ctx, purgeSQL, purgeOlderThan)
		if err != nil {
			return err
		}
		fmt.Printf("deleted %d rows\n", tag.RowsAffected())
		return nil
	},
}

func init() {
	purgeCmd.Flags().StringVar(&purgeOlderThan, "older-than", "30d", "delete rows older than this interval")
	rootCmd.AddCommand(purgeCmd)
}
