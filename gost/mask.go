package gost

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
	"unicode/utf8"
)

// MaskHash returns a stable 64-char hex SHA-256 digest of the SQL text.
//
// Bind parameters never reach the tracer, so for parameterized queries the
// digest identifies the statement shape without exposing any values. A hash is
// not encryption: if literals are inlined into the SQL string, low-entropy
// values (PINs, short codes) can be recovered by guessing, so avoid inlining.
func MaskHash(sql string) string {
	sum := sha256.Sum256([]byte(sql))
	return hex.EncodeToString(sum[:])
}

var quoted = regexp.MustCompile(`"[^"]*"|'[^']*'`)

// sanitizeErrorMessage removes data values from a server error message.
//
// PostgreSQL embeds offending values in messages, e.g.
//
//	invalid input syntax for type integer: "secret"
//	value "123456789012" is out of range for type integer
//	syntax error at or near "'secret'"
//
// Everything after the first colon is dropped, and for data exceptions
// (class 22) and syntax errors (42601) quoted fragments are replaced with "?".
// Identifier names (relation "users" does not exist) are kept for other classes.
func sanitizeErrorMessage(msg, sqlstate string) string {
	if i := strings.IndexByte(msg, ':'); i >= 0 {
		msg = msg[:i]
	}
	if strings.HasPrefix(sqlstate, "22") || sqlstate == "42601" {
		msg = quoted.ReplaceAllStringFunc(msg, func(m string) string {
			return string(m[0]) + "?" + string(m[0])
		})
	}
	return strings.TrimSpace(msg)
}

// truncate cuts s to at most n bytes without splitting a UTF-8 sequence
// (a split sequence makes PostgreSQL reject the whole INSERT).
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
