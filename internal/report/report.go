package report

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"text/tabwriter"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type Format int

const (
	FormatTable Format = iota
	FormatJSON
)

func Print(w io.Writer, format Format, headers []string, rows [][]string) error {
	switch format {
	case FormatJSON:
		return printJSON(w, headers, rows)
	default:
		if len(rows) == 0 {
			fmt.Fprintln(w, "(no rows)")
		}
		return printTable(w, headers, rows)
	}
}

func printTable(w io.Writer, headers []string, rows [][]string) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, joinTab(headers))
	for _, r := range rows {
		fmt.Fprintln(tw, joinTab(r))
	}
	return tw.Flush()
}

func printJSON(w io.Writer, headers []string, rows [][]string) error {
	out := make([]map[string]string, 0, len(rows))
	for _, r := range rows {
		m := make(map[string]string, len(headers))
		for i, h := range headers {
			if i < len(r) {
				m[h] = r[i]
			}
		}
		out = append(out, m)
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

func joinTab(s []string) string {
	out := ""
	for i, v := range s {
		if i > 0 {
			out += "\t"
		}
		out += v
	}
	return out
}

// RowsToTable consumes a pgx.Rows fully, closes it (which fires TraceQueryEnd),
// and returns headers, string data and the command tag.
func RowsToTable(rows pgx.Rows) (headers []string, data [][]string, tag pgconn.CommandTag, err error) {
	defer rows.Close()
	fields := rows.FieldDescriptions()
	headers = make([]string, len(fields))
	for i, f := range fields {
		headers[i] = string(f.Name)
	}
	for rows.Next() {
		vals, e := rows.Values()
		if e != nil {
			err = e
			return
		}
		r := make([]string, len(vals))
		for i, v := range vals {
			r[i] = formatValue(v)
		}
		data = append(data, r)
	}
	err = rows.Err()
	tag = rows.CommandTag()
	return
}

// FormatValue turns a value returned by pgx.Rows.Values into display text.
// numeric arrives as pgtype.Numeric (a struct), so types that implement
// driver.Valuer are rendered through Value() instead of fmt.Sprint.
func FormatValue(v any) string { return formatValue(v) }

func formatValue(v any) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case time.Time:
		return x.Format(time.RFC3339Nano)
	case []byte:
		return string(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(x), 'f', -1, 32)
	case driver.Valuer:
		dv, err := x.Value()
		if err != nil || dv == nil {
			return ""
		}
		return formatValue(dv)
	default:
		return fmt.Sprint(v)
	}
}
