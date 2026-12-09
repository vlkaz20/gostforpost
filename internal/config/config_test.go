package config

import (
	"bufio"
	"bytes"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestBuildURLRoundTrip(t *testing.T) {
	passwords := []string{"gst", "my pass", `a'b"c`, "p@ss:w/rd%", "ключ 123"}
	for _, pw := range passwords {
		t.Run(pw, func(t *testing.T) {
			dsn := buildURL("db.example.com", "6432", "my db", "app user", pw, "require")
			cfg, err := pgconn.ParseConfig(dsn)
			if err != nil {
				t.Fatalf("pgx cannot parse %q: %v", dsn, err)
			}
			if cfg.Password != pw || cfg.User != "app user" || cfg.Database != "my db" ||
				cfg.Host != "db.example.com" || cfg.Port != 6432 {
				t.Errorf("round trip lost data: %+v", cfg)
			}
		})
	}
}

func TestBuildURLNoPasswordAndSocket(t *testing.T) {
	cfg, err := pgconn.ParseConfig(buildURL("localhost", "5432", "db", "u", "", "disable"))
	if err != nil || cfg.Password != "" || cfg.User != "u" {
		t.Fatalf("unexpected: %+v %v", cfg, err)
	}
	cfg, err = pgconn.ParseConfig(buildURL("/var/run/postgresql", "5433", "db", "u", "", "disable"))
	if err != nil || cfg.Host != "/var/run/postgresql" || cfg.Port != 5433 {
		t.Fatalf("unix socket host lost: %+v %v", cfg, err)
	}
}

// Regression: with one reader per prompt, the first prompt consumed all piped
// lines and the following prompts saw EOF.
func TestPromptSharedReaderConsumesPipedLines(t *testing.T) {
	r := bufio.NewReader(strings.NewReader("myhost\n6543\nmydb\nmyuser\n"))
	var out bytes.Buffer
	got := []string{
		prompt(r, &out, "host", "localhost"),
		prompt(r, &out, "port", "5432"),
		prompt(r, &out, "database", ""),
		prompt(r, &out, "user", "postgres"),
	}
	want := []string{"myhost", "6543", "mydb", "myuser"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("answer %d: got %q, want %q", i, got[i], want[i])
		}
	}
}

func TestPromptDefaultsOnEmptyAndEOF(t *testing.T) {
	r := bufio.NewReader(strings.NewReader("\n"))
	var out bytes.Buffer
	if got := prompt(r, &out, "host", "localhost"); got != "localhost" {
		t.Errorf("empty line must give default, got %q", got)
	}
	if got := prompt(r, &out, "port", "5432"); got != "5432" {
		t.Errorf("EOF must give default, got %q", got)
	}
}
