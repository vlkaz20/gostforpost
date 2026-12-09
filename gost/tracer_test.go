package gost

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestSanitizeErrorMessage(t *testing.T) {
	cases := []struct {
		name, msg, state, want string
	}{
		{"value after colon", `invalid input syntax for type integer: "secret-pin-1234"`, "22P02", "invalid input syntax for type integer"},
		{"value in quotes, no colon", `value "123456789012" is out of range for type integer`, "22003", `value "?" is out of range for type integer`},
		{"syntax error fragment", `syntax error at or near "'secret'"`, "42601", `syntax error at or near "?"`},
		{"identifier is kept", `relation "users" does not exist`, "42P01", `relation "users" does not exist`},
		{"constraint name is kept", `duplicate key value violates unique constraint "users_email_key"`, "23505", `duplicate key value violates unique constraint "users_email_key"`},
		{"plain", "division by zero", "22012", "division by zero"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := sanitizeErrorMessage(c.msg, c.state)
			if got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
			if strings.Contains(got, "secret") || strings.Contains(got, "123456789012") {
				t.Errorf("value leaked: %q", got)
			}
		})
	}
}

func TestTruncateKeepsUTF8(t *testing.T) {
	s := strings.Repeat("я", 10) // 2 bytes per rune
	got := truncate(s, 5)
	if got != strings.Repeat("я", 2) {
		t.Errorf("got %q", got)
	}
	if truncate("abc", 10) != "abc" {
		t.Error("short strings must be returned as is")
	}
}

func TestMaskHashStable(t *testing.T) {
	a, b := MaskHash("SELECT 1"), MaskHash("SELECT 1")
	if a != b || len(a) != 64 {
		t.Fatalf("hash must be stable and 64 hex chars, got %q / %q", a, b)
	}
	if a == MaskHash("SELECT 2") {
		t.Fatal("different statements must hash differently")
	}
}

func TestBuildRecord(t *testing.T) {
	start := time.Now().Add(-250 * time.Millisecond)
	st := &traceState{start: start, sql: "SELECT * FROM t WHERE id = $1"}
	end := time.Now()

	t.Run("select reports rows and hides text by default", func(t *testing.T) {
		r := buildRecord(st, end, pgconn.NewCommandTag("SELECT 3"), nil, "u", "app", 7, false)
		if r.Status != StatusOK || r.RowsAffected == nil || *r.RowsAffected != 3 {
			t.Fatalf("unexpected record: %+v", r)
		}
		if r.QueryText != nil {
			t.Error("query text must not be stored by default")
		}
		if r.QueryHash != MaskHash(st.sql) || r.DurationMs < 249 {
			t.Errorf("hash/duration wrong: %+v", r)
		}
	})
	t.Run("ddl has no row count", func(t *testing.T) {
		r := buildRecord(st, end, pgconn.NewCommandTag("CREATE TABLE"), nil, "u", "app", 7, false)
		if r.RowsAffected != nil {
			t.Errorf("DDL must not report rows, got %d", *r.RowsAffected)
		}
	})
	t.Run("text is stored when enabled", func(t *testing.T) {
		r := buildRecord(st, end, pgconn.NewCommandTag("SELECT 1"), nil, "u", "app", 7, true)
		if r.QueryText == nil || *r.QueryText != st.sql {
			t.Errorf("expected text, got %v", r.QueryText)
		}
	})
	t.Run("error is sanitized by default", func(t *testing.T) {
		perr := &pgconn.PgError{Code: "22P02", Message: `invalid input syntax for type integer: "secret"`}
		r := buildRecord(st, end, pgconn.CommandTag{}, perr, "u", "app", 7, false)
		if r.Status != StatusError || r.SQLState != "22P02" || r.RowsAffected != nil {
			t.Fatalf("unexpected record: %+v", r)
		}
		if strings.Contains(r.ErrorMessage, "secret") {
			t.Errorf("value leaked: %q", r.ErrorMessage)
		}
	})
	t.Run("full error when text logging is on", func(t *testing.T) {
		perr := &pgconn.PgError{Code: "22P02", Message: `invalid input syntax for type integer: "secret"`}
		r := buildRecord(st, end, pgconn.CommandTag{}, perr, "u", "app", 7, true)
		if !strings.Contains(r.ErrorMessage, "secret") {
			t.Errorf("full message expected, got %q", r.ErrorMessage)
		}
	})
	t.Run("non-pg error", func(t *testing.T) {
		r := buildRecord(st, end, pgconn.CommandTag{}, errors.New("context canceled"), "u", "app", 7, false)
		if r.Status != StatusError || r.SQLState != "" || r.ErrorMessage != "context canceled" {
			t.Errorf("unexpected record: %+v", r)
		}
	})
}
