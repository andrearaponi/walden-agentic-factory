package lock

import (
	"fmt"
	"strconv"
	"strings"
)

const maxSeconds = 999999999

// ValidResource reports whether name is a valid exclusive resource name:
// non-empty, does not start with "-", and contains no "/".
func ValidResource(name string) bool {
	if name == "" || strings.HasPrefix(name, "-") || strings.Contains(name, "/") {
		return false
	}
	return true
}

// ParseSeconds parses whole ASCII decimal seconds for option (--timeout,
// --run-timeout, --poll). Leading zeros are stripped so "08" parses as 8 and
// "00" as 0. Values longer than 9 digits after stripping leading zeros clamp
// to 999999999. On invalid input or a value below min, it returns a single-line
// error starting with "with-lock:" and naming option.
func ParseSeconds(option, raw string, min int) (int, error) {
	bad := func() error {
		if min >= 1 {
			return fmt.Errorf("with-lock: %s needs whole seconds, at least %d", option, min)
		}
		return fmt.Errorf("with-lock: %s needs whole seconds", option)
	}
	if raw == "" {
		return 0, bad()
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return 0, bad()
		}
	}
	trimmed := strings.TrimLeft(raw, "0")
	var val int
	switch {
	case trimmed == "":
		val = 0
	case len(trimmed) > 9:
		val = maxSeconds
	default:
		n, err := strconv.Atoi(trimmed)
		if err != nil {
			return 0, bad()
		}
		val = n
	}
	if val < min {
		return 0, bad()
	}
	return val, nil
}
