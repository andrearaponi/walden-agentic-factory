package lock

import (
	"strings"
	"testing"
)

func TestLock_ValidateResourceAndSeconds(t *testing.T) {
	for _, good := range []string{"plain", "wf-suite", "e2e_1.2", "a:b"} {
		if !ValidResource(good) {
			t.Errorf("ValidResource(%q) = false, want true", good)
		}
	}
	for _, bad := range []string{"", "-", "-bad", "--help", "a/b", "/abs", "dir/"} {
		if ValidResource(bad) {
			t.Errorf("ValidResource(%q) = true, want false", bad)
		}
	}

	goodCases := []struct {
		option, raw string
		min, want   int
	}{
		{"--timeout", "0", 0, 0},
		{"--timeout", "00", 0, 0},
		{"--timeout", "08", 0, 8},
		{"--timeout", "000123", 0, 123},
		{"--run-timeout", "45", 0, 45},
		{"--poll", "1", 1, 1},
		{"--poll", "08", 1, 8},
		{"--poll", "999999999", 1, 999999999},
		{"--poll", "1000000000", 1, 999999999},
		{"--poll", "9223372036854775808", 1, 999999999},
		{"--timeout", "00000000000000000000005", 0, 5},
	}
	for _, tc := range goodCases {
		got, err := ParseSeconds(tc.option, tc.raw, tc.min)
		if err != nil {
			t.Errorf("ParseSeconds(%q, %q, %d) unexpected error: %v", tc.option, tc.raw, tc.min, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseSeconds(%q, %q, %d) = %d, want %d", tc.option, tc.raw, tc.min, got, tc.want)
		}
	}

	badCases := []struct {
		option, raw string
		min         int
	}{
		{"--timeout", "", 0},
		{"--timeout", "nope", 0},
		{"--timeout", "1.5", 0},
		{"--timeout", "-1", 0},
		{"--timeout", "+1", 0},
		{"--timeout", " 5", 0},
		{"--run-timeout", "nope", 0},
		{"--poll", "0", 1},
		{"--poll", "00", 1},
		{"--poll", "0.5", 1},
		{"--poll", "-1", 1},
		{"--poll", "", 1},
	}
	for _, tc := range badCases {
		got, err := ParseSeconds(tc.option, tc.raw, tc.min)
		if err == nil {
			t.Errorf("ParseSeconds(%q, %q, %d) = %d, want error", tc.option, tc.raw, tc.min, got)
			continue
		}
		msg := err.Error()
		if !strings.HasPrefix(msg, "with-lock:") || !strings.Contains(msg, tc.option) || strings.Contains(msg, "\n") {
			t.Errorf("ParseSeconds(%q, %q, %d) bad error format: %q", tc.option, tc.raw, tc.min, msg)
		}
	}
}
