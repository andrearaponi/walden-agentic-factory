package cli

import (
	"math"
	"testing"
	"time"
)

func TestTelemetryDaemon_R20_AC9_DurationOverflowClamp(t *testing.T) {
	// Finding 1.4: huge positive finite float (1e20) must clamp to math.MaxInt64 instead of wrapping negative to 1ns.
	d, err := parsePositiveSeconds("interval", "1e20")
	if err != nil {
		t.Fatalf("parsePositiveSeconds(1e20) err: %v", err)
	}
	if d != time.Duration(math.MaxInt64) {
		t.Fatalf("parsePositiveSeconds(1e20) = %v, want %v (MaxInt64)", d, time.Duration(math.MaxInt64))
	}
	dSmall, err := parsePositiveSeconds("interval", "0.25")
	if err != nil || dSmall != 250*time.Millisecond {
		t.Fatalf("parsePositiveSeconds(0.25) = (%v, %v), want 250ms", dSmall, err)
	}
}
