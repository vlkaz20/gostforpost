package cmd

import (
	"github.com/spf13/cobra"
	"github.com/vlkaz20/gostforpost/internal/config"
	"github.com/vlkaz20/gostforpost/internal/report"
)

// runReport executes a read-only query on a plain (untraced) pool and prints
// the result in the format chosen by --json.
func runReport(cmd *cobra.Command, sql string, args ...any) error {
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

	rows, err := pool.Query(ctx, sql, args...)
	if err != nil {
		return err
	}
	headers, data, _, err := report.RowsToTable(rows)
	if err != nil {
		return err
	}
	return report.Print(cmd.OutOrStdout(), outputFormat(), headers, data)
}
