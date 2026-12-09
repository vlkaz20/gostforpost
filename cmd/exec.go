package cmd

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/vlkaz20/gostforpost/gost"
	"github.com/vlkaz20/gostforpost/internal/config"
	"github.com/vlkaz20/gostforpost/internal/report"
)

var execCmd = &cobra.Command{
	Use:   "exec <SQL>",
	Short: "Execute SQL through a traced pool (writes every query execution to the log)",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()
		dsn, err := resolveDSN(ctx)
		if err != nil {
			return err
		}

		// Pool B — no tracer, used only by Store for INSERTs.
		poolB, err := config.Open(ctx, dsn, nil)
		if err != nil {
			return err
		}
		defer poolB.Close()

		// Warn early if init wasn't run.
		var exists bool
		_ = poolB.QueryRow(ctx,
			`SELECT EXISTS(SELECT 1 FROM information_schema.tables
			   WHERE table_schema = current_schema()
			     AND table_name = 'query_execution_log')`,
		).Scan(&exists)
		if !exists {
			return fmt.Errorf("query_execution_log not found; run `gst init` first")
		}

		store := gost.NewStore(poolB)
		// Registered before poolA's Close: runs after the traced pool is closed
		// and before poolB goes away, so queued records are flushed in between.
		defer flushStore(store)
		tracer := gost.NewTracer(store, gost.TracerOptionsFromEnv())

		// Pool A — with tracer.
		poolA, err := config.Open(ctx, dsn, tracer)
		if err != nil {
			return err
		}
		defer poolA.Close()

		sql := strings.Join(args, " ")
		start := time.Now()
		rows, err := poolA.Query(ctx, sql)
		if err != nil {
			return err
		}
		headers, data, tag, err := report.RowsToTable(rows)
		if err != nil {
			return err
		}
		elapsed := time.Since(start).Round(time.Microsecond)

		if len(headers) == 0 {
			fmt.Fprintf(os.Stderr, "-- OK, %d rows affected in %v\n", tag.RowsAffected(), elapsed)
			return nil
		}
		fmt.Fprintf(os.Stderr, "-- %d rows in %v\n", len(data), elapsed)
		return report.Print(os.Stdout, outputFormat(), headers, data)
	},
}

func init() { rootCmd.AddCommand(execCmd) }

// flushStore waits (briefly) until the background writer has stored everything
// queued by the tracer; without it a short-lived CLI would exit with records
// still in memory.
func flushStore(store *gost.Store) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := store.Close(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "warning: query log was not fully written:", err)
	}
	if n := store.Dropped(); n > 0 {
		fmt.Fprintf(os.Stderr, "warning: %d log records dropped (queue full)\n", n)
	}
}
