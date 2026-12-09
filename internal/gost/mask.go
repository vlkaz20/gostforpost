package gost

import (
	"crypto/sha256"
	"encoding/hex"
)

// MaskHash returns a stable 64-char hex SHA-256 digest of the SQL text.
// Query values arriving as bind parameters never reach the tracer, so the
// digest is safe to store even when literals appear in the SQL string.
func MaskHash(sql string) string {
	sum := sha256.Sum256([]byte(sql))
	return hex.EncodeToString(sum[:])
}
