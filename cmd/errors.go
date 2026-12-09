package cmd

import (
	"os"

	"github.com/spf13/cobra"
	"github.com/vlkaz20/gostforpost/internal/config"
	"github.com/vlkaz20/gostforpost/internal/report"
)

var (
	errorsSince string
	errorsLimit int
)

const errorsSQL = `
SELECT
    query_hash,
    COALESCE(min(query_text), query_hash) AS query,
    sqlstate,
    min(error_message)                    AS sample_error,
    COUNT(*)                              AS errors,
    max(started_at)                       AS last_seen
FROM query_execution_log
WHERE status = 'error' AND started_at >= now() - $1::interval
GROUP BY query_hash, sqlstate
ORDER BY errors DESC
LIMIT $2
`

var errorsCmd = &cobra.Command{
	Use:   "errors",
	Short: "Error frequency over a time window",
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

		rows, err := pool.Query(ctx, errorsSQL, errorsSince, errorsLimit)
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
	errorsCmd.Flags().StringVar(&errorsSince, "since", "24h", "time window")
	errorsCmd.Flags().IntVar(&errorsLimit, "limit", 20, "maximum rows")
	rootCmd.AddCommand(errorsCmd)
}
