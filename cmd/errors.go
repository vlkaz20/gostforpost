package cmd

import (
	"github.com/spf13/cobra"
)

var (
	errorsSince   string
	errorsLimit   int
	errorsUser    string
	errorsApp     string
	errorsGroupBy string
)

// Thin wrapper over gost_error_stats. Query hashes (64 hex chars) are shortened for display.
const errorsSQL = `
SELECT CASE WHEN length(group_key) = 64 THEN left(group_key, 12) ELSE group_key END AS group_key,
       errors,
       total,
       error_pct,
       last_error_at,
       sample_message,
       sample_query
FROM gost_error_stats(now() - $1::interval, now(), NULLIF($2::text, ''), NULLIF($3::text, ''), $4::text, $5::integer)
`

var errorsCmd = &cobra.Command{
	Use:   "errors",
	Short: "Error frequency over a time window",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runReport(cmd, errorsSQL, errorsSince, errorsUser, errorsApp, errorsGroupBy, errorsLimit)
	},
}

func init() {
	errorsCmd.Flags().StringVar(&errorsSince, "since", "24h", "time window")
	errorsCmd.Flags().IntVar(&errorsLimit, "limit", 20, "maximum rows")
	errorsCmd.Flags().StringVar(&errorsUser, "user", "", "only this database user")
	errorsCmd.Flags().StringVar(&errorsApp, "app", "", "only this application_name")
	errorsCmd.Flags().StringVar(&errorsGroupBy, "group-by", "query", "sqlstate | user | app | query")
	rootCmd.AddCommand(errorsCmd)
}
