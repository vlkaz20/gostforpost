package cmd

import (
	"github.com/spf13/cobra"
)

var (
	usageSince   string
	usageLimit   int
	usageUser    string
	usageApp     string
	usageGroupBy string
)

// Thin wrapper over gost_data_volume.
const usageSQL = `
SELECT group_key,
       queries,
       errors,
       rows_total,
       ROUND(total_ms::numeric, 2) AS total_ms
FROM gost_data_volume(now() - $1::interval, now(), NULLIF($2::text, ''), NULLIF($3::text, ''), $4::text, $5::integer)
`

var usageCmd = &cobra.Command{
	Use:   "usage",
	Short: "Row volume by user / application",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runReport(cmd, usageSQL, usageSince, usageUser, usageApp, usageGroupBy, usageLimit)
	},
}

func init() {
	usageCmd.Flags().StringVar(&usageSince, "since", "24h", "time window")
	usageCmd.Flags().IntVar(&usageLimit, "limit", 100, "maximum rows")
	usageCmd.Flags().StringVar(&usageUser, "user", "", "only this database user")
	usageCmd.Flags().StringVar(&usageApp, "app", "", "only this application_name")
	usageCmd.Flags().StringVar(&usageGroupBy, "group-by", "user_app", "user | app | user_app")
	rootCmd.AddCommand(usageCmd)
}
