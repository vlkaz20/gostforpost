package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/vlkaz20/gostforpost/internal/config"
	"github.com/vlkaz20/gostforpost/internal/report"
)

var (
	statFilter string
	statLimit  int
)

const statSQL = `
SELECT
    queryid,
    userid,
    dbid,
    calls,
    ROUND(total_exec_time::numeric, 2) AS total_exec_ms,
    ROUND(mean_exec_time::numeric, 2)  AS mean_exec_ms,
    rows,
    LEFT(query, 120) AS query
FROM pg_stat_statements
WHERE ($1::text = '' OR query ILIKE '%' || $1 || '%')
ORDER BY total_exec_time DESC
LIMIT $2
`

var statCmd = &cobra.Command{
	Use:   "stat",
	Short: "Direct pg_stat_statements view with filters",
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

		var canSeeAll bool
		err = pool.QueryRow(ctx, `
			SELECT pg_has_role(current_user, 'pg_read_all_stats', 'MEMBER')
			    OR (SELECT rolsuper FROM pg_roles WHERE rolname = current_user)
		`).Scan(&canSeeAll)
		if err == nil && !canSeeAll {
			fmt.Fprintln(os.Stderr,
				"warning: no pg_read_all_stats; you see only your own statements")
		}

		rows, err := pool.Query(ctx, statSQL, statFilter, statLimit)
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
	statCmd.Flags().StringVar(&statFilter, "filter", "", "substring filter on query text")
	statCmd.Flags().IntVar(&statLimit, "limit", 20, "maximum rows")
	rootCmd.AddCommand(statCmd)
}
