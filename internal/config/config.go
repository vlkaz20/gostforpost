package config

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/term"
)

// One reader for the whole process: a new bufio.Reader per prompt would swallow
// buffered input (several piped lines) and lose it for the next prompt.
var stdin = bufio.NewReader(os.Stdin)

// Load returns a connection string. Precedence: DATABASE_URL, then PG* env
// vars, then interactive prompts for whatever is missing. Nothing is written
// to disk.
func Load(ctx context.Context) (string, error) {
	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		return dsn, nil
	}

	user := os.Getenv("PGUSER")
	pass := os.Getenv("PGPASSWORD")
	host := os.Getenv("PGHOST")
	port := os.Getenv("PGPORT")
	db := os.Getenv("PGDATABASE")
	sslmode := os.Getenv("PGSSLMODE")

	if host == "" {
		host = prompt(stdin, os.Stderr, "host", "localhost")
	}
	if port == "" {
		port = prompt(stdin, os.Stderr, "port", "5432")
	}
	if db == "" {
		db = prompt(stdin, os.Stderr, "database", "")
		if db == "" {
			return "", fmt.Errorf("database name is required")
		}
	}
	if user == "" {
		user = prompt(stdin, os.Stderr, "user", "postgres")
	}
	if pass == "" && canPromptPassword() {
		pass = promptPassword("password")
	}
	if sslmode == "" {
		sslmode = "prefer"
	}
	return buildURL(host, port, db, user, pass, sslmode), nil
}

// buildURL assembles a postgres:// URL. Building it with net/url escapes
// passwords containing spaces, quotes, '@' or '%', which a key=value string
// would not survive.
func buildURL(host, port, db, user, pass, sslmode string) string {
	u := url.URL{Scheme: "postgres", Path: "/" + db}
	q := url.Values{}
	if strings.HasPrefix(host, "/") { // unix socket directory
		q.Set("host", host)
		q.Set("port", port)
	} else {
		u.Host = net.JoinHostPort(host, port)
	}
	if pass != "" {
		u.User = url.UserPassword(user, pass)
	} else {
		u.User = url.User(user)
	}
	q.Set("sslmode", sslmode)
	u.RawQuery = q.Encode()
	return u.String()
}

func prompt(r *bufio.Reader, w io.Writer, label, def string) string {
	if def != "" {
		fmt.Fprintf(w, "%s [%s]: ", label, def)
	} else {
		fmt.Fprintf(w, "%s: ", label)
	}
	s, _ := r.ReadString('\n') // on EOF s holds whatever was read; empty means default
	s = strings.TrimSpace(s)
	if s == "" {
		return def
	}
	return s
}

// canPromptPassword is true on an interactive terminal when libpq-style
// password files would not already supply one.
func canPromptPassword() bool {
	return term.IsTerminal(int(os.Stdin.Fd())) && !pgpassExists()
}

func pgpassExists() bool {
	if f := os.Getenv("PGPASSFILE"); f != "" {
		_, err := os.Stat(f)
		return err == nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	for _, name := range []string{".pgpass", filepath.Join("postgresql", "pgpass.conf")} {
		if _, err := os.Stat(filepath.Join(home, name)); err == nil {
			return true
		}
	}
	return false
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
// Connections without an explicit application_name are labelled "gst" so the
// CLI's own activity is distinguishable in reports.
func Open(ctx context.Context, dsn string, tracer pgx.QueryTracer) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	if cfg.ConnConfig.RuntimeParams == nil {
		cfg.ConnConfig.RuntimeParams = map[string]string{}
	}
	if cfg.ConnConfig.RuntimeParams["application_name"] == "" {
		cfg.ConnConfig.RuntimeParams["application_name"] = "gst"
	}
	if tracer != nil {
		cfg.ConnConfig.Tracer = tracer
	}
	return pgxpool.NewWithConfig(ctx, cfg)
}
