package cmd

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/vlkaz20/gostforpost/internal/config"
	"github.com/vlkaz20/gostforpost/internal/report"
)

var (
	flagJSON bool
	flagDSN  string
)

var rootCmd = &cobra.Command{
	Use:           "gst",
	Short:         "gost — extended PostgreSQL statistics on top of pg_stat_statements",
	SilenceUsage:  true,
	SilenceErrors: true,
}

func Execute() error {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return err
	}
	return nil
}

func init() {
	rootCmd.PersistentFlags().BoolVar(&flagJSON, "json", false, "output as JSON")
	rootCmd.PersistentFlags().StringVar(&flagDSN, "dsn", "", "PostgreSQL DSN (overrides env)")
}

func resolveDSN(ctx context.Context) (string, error) {
	if flagDSN != "" {
		return flagDSN, nil
	}
	return config.Load(ctx)
}

func outputFormat() report.Format {
	if flagJSON {
		return report.FormatJSON
	}
	return report.FormatTable
}
