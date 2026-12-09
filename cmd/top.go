package cmd

import (
	"os"

	"github.com/spf13/cobra"
	"github.com/vlkaz20/gostforpost/internal/config"
	"github.com/vlkaz20/gostforpost/internal/report"
)

var (
	topSince string
	topLimit int
)

const topSQL = `
SELECT
    query_hash,
    COALESCE(min(query_text), query_hash) AS query,
    COUNT(*)                              AS calls,
    ROUND(AVG(duration_ms)::numeric, 2)   AS avg_ms,
    ROUND(MAX(duration_ms)::numeric, 2)   AS max_ms,
    ROUND(SUM(duration_ms)::numeric, 2)   AS total_ms,
    SUM(rows_affected)                    AS total_rows
FROM query_execution_log
WHERE status = 'ok' AND started_at >= now() - $1::interval
GROUP BY query_hash
ORDER BY max_ms DESC
LIMIT $2
`

var topCmd = &cobra.Command{
	Use:   "top",
	Short: "Top slow queries over a time window",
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

		rows, err := pool.Query(ctx, topSQL, topSince, topLimit)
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
	topCmd.Flags().StringVar(&topSince, "since", "24h", "time window (e.g. 1h, 24h, 7d)")
	topCmd.Flags().IntVar(&topLimit, "limit", 20, "maximum rows")
	rootCmd.AddCommand(topCmd)
}
