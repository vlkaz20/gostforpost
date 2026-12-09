package report

import (
	"bytes"
	"encoding/json"
	"math/big"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestFormatValue(t *testing.T) {
	cases := []struct {
		name string
		in   any
		want string
	}{
		{"nil", nil, ""},
		{"numeric with scale", pgtype.Numeric{Int: big.NewInt(30173), Exp: -2, Valid: true}, "301.73"},
		{"numeric integer", pgtype.Numeric{Int: big.NewInt(5), Exp: 0, Valid: true}, "5"},
		{"numeric null", pgtype.Numeric{}, ""},
		{"float", 301.73, "301.73"},
		{"int", int64(42), "42"},
		{"string", "abc", "abc"},
		{"bytes", []byte("xyz"), "xyz"},
		{"time", time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC), "2026-12-09T10:00:00Z"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := formatValue(c.in); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestPrintEmpty(t *testing.T) {
	var tbl, js bytes.Buffer
	if err := Print(&tbl, FormatTable, []string{"a"}, nil); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(tbl.Bytes(), []byte("(no rows)")) {
		t.Errorf("table output must mention empty result, got %q", tbl.String())
	}
	if err := Print(&js, FormatJSON, []string{"a"}, nil); err != nil {
		t.Fatal(err)
	}
	var out []map[string]string
	if err := json.Unmarshal(js.Bytes(), &out); err != nil {
		t.Fatalf("JSON output must stay valid even with no rows: %v (%q)", err, js.String())
	}
}
