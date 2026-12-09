package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/vlkaz20/gostforpost/internal/config"
)

var purgeOlderThan string

// gost_purge rejects non-positive intervals, so "--older-than 0d" cannot wipe the table.
const purgeSQL = `SELECT gost_purge($1::text::interval)`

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

		var n int64
		if err := pool.QueryRow(ctx, purgeSQL, purgeOlderThan).Scan(&n); err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "deleted %d rows\n", n)
		return nil
	},
}

func init() {
	purgeCmd.Flags().StringVar(&purgeOlderThan, "older-than", "30d", "delete rows older than this interval")
	rootCmd.AddCommand(purgeCmd)
}
