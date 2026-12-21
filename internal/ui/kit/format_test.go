package kit

import (
	"testing"
	"time"
)

// TestFormatTokens checks the K/M rules the meter and the usage pages share:
// whole K from 100 up, one decimal below, two decimals at most in M, and
// the 1000K carry written as 1M.
func TestFormatTokens(t *testing.T) {
	cases := map[int64]string{
		0: "0", 999: "999", 1000: "1K",
		8400: "8.4K", 32300: "32.3K", 43000: "43K", 128000: "128K", 500000: "500K",
		999950: "1M", 1050000: "1.05M", 1200000: "1.2M", 100000000: "100M",
		-2500: "-2.5K",
	}
	for in, want := range cases {
		if got := FormatTokens(in); got != want {
			t.Errorf("FormatTokens(%d) = %q, want %q", in, got, want)
		}
	}
}

// TestFormatSpanAndClock checks run durations and clock times.
func TestFormatSpanAndClock(t *testing.T) {
	spans := map[time.Duration]string{
		0: "0s", 400 * time.Millisecond: "0.4s", 12 * time.Second: "12s",
		90 * time.Second: "1m 30s", 2*time.Hour + 5*time.Minute: "2h 5m",
		-3 * time.Second: "0s",
	}
	for in, want := range spans {
		if got := FormatSpan(in); got != want {
			t.Errorf("FormatSpan(%v) = %q, want %q", in, got, want)
		}
	}
	at := time.Date(2026, 12, 21, 9, 5, 0, 0, time.UTC)
	if got := FormatClock(at); got != "09:05" {
		t.Errorf("FormatClock = %q, want 09:05", got)
	}
}

// TestContextTone checks the three bands of the context meter: under 60%
// normal, 60% through 85% warning, above 85% danger.
func TestContextTone(t *testing.T) {
	cases := map[float64]ContextLevel{
		0: ContextNormal, 59.9: ContextNormal, 60: ContextWarn, 85: ContextWarn,
		85.1: ContextDanger, 100: ContextDanger, 140: ContextDanger,
	}
	for in, want := range cases {
		if got := ContextTone(in); got != want {
			t.Errorf("ContextTone(%v) = %v, want %v", in, got, want)
		}
	}
}
