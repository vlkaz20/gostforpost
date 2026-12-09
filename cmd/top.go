package cmd

import (
	"github.com/spf13/cobra"
)

var (
	topSince string
	topLimit int
	topUser  string
	topApp   string
	topSort  string
)

// Thin wrapper over gost_top_queries (see internal/schema/functions.sql).
const topSQL = `
SELECT left(query_hash, 12)                        AS hash,
       COALESCE(query_text, '(text not logged)')   AS query,
       calls,
       errors,
       ROUND(total_ms::numeric, 2)                 AS total_ms,
       ROUND(mean_ms::numeric, 2)                  AS mean_ms,
       ROUND(max_ms::numeric, 2)                   AS max_ms,
       rows_total
FROM gost_top_queries(now() - $1::interval, now(), NULLIF($2::text, ''), NULLIF($3::text, ''), $4::integer, $5::text)
`

var topCmd = &cobra.Command{
	Use:   "top",
	Short: "Top slow queries over a time window",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runReport(cmd, topSQL, topSince, topUser, topApp, topLimit, topSort)
	},
}

func init() {
	topCmd.Flags().StringVar(&topSince, "since", "24h", "time window (e.g. 1h, 24h, 7d)")
	topCmd.Flags().IntVar(&topLimit, "limit", 20, "maximum rows")
	topCmd.Flags().StringVar(&topUser, "user", "", "only this database user")
	topCmd.Flags().StringVar(&topApp, "app", "", "only this application_name")
	topCmd.Flags().StringVar(&topSort, "sort", "total", "total | mean | max | calls")
	rootCmd.AddCommand(topCmd)
}
