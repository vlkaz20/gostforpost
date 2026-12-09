package cmd

import (
	"os"

	"github.com/spf13/cobra"
	"github.com/vlkaz20/gostforpost/internal/config"
	"github.com/vlkaz20/gostforpost/internal/report"
)

var logsLimit int

const logsSQL = `
SELECT id, started_at, ROUND(duration_ms::numeric, 2) AS duration_ms,
       status, user_name, application_name, session_pid,
       rows_affected, query_hash,
       COALESCE(query_text, '[SQL text disabled; see query_hash]') AS query,
       sqlstate, error_message
FROM query_execution_log
ORDER BY started_at DESC
LIMIT $1
`

var logsCmd = &cobra.Command{
	Use:   "logs",
	Short: "Show recent query execution log entries",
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
		rows, err := pool.Query(ctx, logsSQL, logsLimit)
		if err != nil {
			return err
		}
		headers, data, _, err := report.RowsToTable(rows)
		if err != nil {
			return err
		}
		return report.Print(os.Stdout, outputFormat(), headers, data)
	},
}

func init() {
	logsCmd.Flags().IntVar(&logsLimit, "limit", 50, "maximum number of recent records")
	rootCmd.AddCommand(logsCmd)
}
