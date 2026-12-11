// Package telemetry implements the OpenTelemetry core and OTLP/HTTP JSON
// exporter of walden-agentic-factory using only the Go standard library.
package telemetry

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// SHA returns the first size lowercase hex characters of SHA-256(text).
// If every character is '0', the last character is replaced with '1' so the
// identifier is never all zeros.
func SHA(text string, size int) string {
	sum := sha256.Sum256([]byte(text))
	full := hex.EncodeToString(sum[:])
	if size < len(full) {
		full = full[:size]
	}
	return nonZeroHex(full)
}

func nonZeroHex(h string) string {
	if len(h) == 0 {
		return h
	}
	for i := 0; i < len(h); i++ {
		if h[i] != '0' {
			return h
		}
	}
	return h[:len(h)-1] + "1"
}

// RoundID returns the deterministic 16-hex identifier of a factory round,
// derived from the factory folder's real path and ROUND from factory.env.
func RoundID(realFactory, roundName string) string {
	return SHA("walden-agentic-factory/round\x00"+realFactory+"\x00"+roundName, 16)
}

// TraceID returns the deterministic 32-hex trace identifier of an item in the
// round, or of the round itself when item is empty.
func TraceID(roundID, item string) string {
	if item != "" {
		return SHA("trace\x00"+roundID+"\x00"+item, 32)
	}
	return SHA("trace\x00"+roundID, 32)
}

// RoundSpanID returns the deterministic 16-hex span identifier of factory.round.
func RoundSpanID(roundID string) string {
	return SHA("round.span\x00"+roundID, 16)
}

// ItemSpanID returns the deterministic 16-hex span identifier of factory.item.
func ItemSpanID(roundID, item string) string {
	return SHA("factory.item\x00"+roundID+"\x00"+item, 16)
}

// DerivedSpanID returns the deterministic 16-hex span identifier for a spool
// record that did not provide its own span_id.
func DerivedSpanID(source string, generation int, offset int64) string {
	return SHA(fmt.Sprintf("span\x00%s\x00%d\x00%d", source, generation, offset), 16)
}

// ValidHex16 reports whether s is 16 lowercase hexadecimal characters and not all zeros.
func ValidHex16(s string) bool {
	return validLowerHex(s, 16)
}

// ValidHex32 reports whether s is 32 lowercase hexadecimal characters and not all zeros.
func ValidHex32(s string) bool {
	return validLowerHex(s, 32)
}

func validLowerHex(s string, length int) bool {
	if len(s) != length {
		return false
	}
	nonZero := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		isDigit := c >= '0' && c <= '9'
		isHex := c >= 'a' && c <= 'f'
		if !isDigit && !isHex {
			return false
		}
		if c != '0' {
			nonZero = true
		}
	}
	return nonZero
}
