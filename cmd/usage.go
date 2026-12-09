package cmd

import (
	"os"

	"github.com/spf13/cobra"
	"github.com/vlkaz20/gostforpost/internal/config"
	"github.com/vlkaz20/gostforpost/internal/report"
)

var (
	usageSince string
	usageLimit int
)

const usageSQL = `
SELECT
    COALESCE(user_name, '')        AS user_name,
    COALESCE(application_name, '') AS application_name,
    COUNT(*)                       AS events,
    SUM(rows_affected)             AS total_rows,
    ROUND(SUM(duration_ms)::numeric, 2) AS total_ms
FROM query_execution_log
WHERE started_at >= now() - $1::interval
GROUP BY user_name, application_name
ORDER BY total_rows DESC NULLS LAST
LIMIT $2
`

var usageCmd = &cobra.Command{
	Use:   "usage",
	Short: "Row volume by user / application",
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

		rows, err := pool.Query(ctx, usageSQL, usageSince, usageLimit)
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
	usageCmd.Flags().StringVar(&usageSince, "since", "24h", "time window")
	usageCmd.Flags().IntVar(&usageLimit, "limit", 100, "maximum rows")
	rootCmd.AddCommand(usageCmd)
}
