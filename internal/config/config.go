package config

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/term"
)

// Load returns a DSN. Precedence: DATABASE_URL, PG* env vars, interactive prompt
// for missing pieces. Nothing is written to disk.
func Load(ctx context.Context) (string, error) {
	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		return dsn, nil
	}

	user := os.Getenv("PGUSER")
	pass := os.Getenv("PGPASSWORD")
	host := os.Getenv("PGHOST")
	port := os.Getenv("PGPORT")
	db := os.Getenv("PGDATABASE")

	if host == "" {
		host = prompt("host", "localhost")
	}
	if port == "" {
		port = prompt("port", "5432")
	}
	if db == "" {
		db = prompt("database", "")
		if db == "" {
			return "", fmt.Errorf("database name is required")
		}
	}
	if user == "" {
		user = prompt("user", "postgres")
	}
	if pass == "" {
		pass = promptPassword("password")
	}

	kv := []string{
		"user=" + user,
		"host=" + host,
		"port=" + port,
		"dbname=" + db,
		"sslmode=prefer",
	}
	if pass != "" {
		kv = append(kv, "password="+pass)
	}
	return strings.Join(kv, " "), nil
}

func prompt(label, def string) string {
	if def != "" {
		fmt.Fprintf(os.Stderr, "%s [%s]: ", label, def)
	} else {
		fmt.Fprintf(os.Stderr, "%s: ", label)
	}
	s, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	s = strings.TrimSpace(s)
	if s == "" {
		return def
	}
	return s
}

func promptPassword(label string) string {
	fmt.Fprintf(os.Stderr, "%s: ", label)
	b, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return ""
	}
	return string(b)
}

// Open creates a pool, optionally attaching a tracer to every connection.
func Open(ctx context.Context, dsn string, tracer pgx.QueryTracer) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	if tracer != nil {
		cfg.ConnConfig.Tracer = tracer
	}
	return pgxpool.NewWithConfig(ctx, cfg)
}
