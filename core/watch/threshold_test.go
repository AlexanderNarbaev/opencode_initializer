package watch

import "testing"

func TestNumericAlarmThresholds(t *testing.T) {
	for _, tc := range []struct {
		kind, expected, threshold, observed string
		degraded                            bool
	}{
		{"latency", "200ms", "200ms", "150ms", false},
		{"latency", "200ms", "200ms", "0.2s", false},
		{"latency", "200ms", "200ms", "210ms", true},
		{"availability", "99.9%", "99.9%", "100%", false},
		{"availability", "99.9%", "99.9%", "99.8%", true},
		{"error-rate", "under 1%", "1%", "0.1%", false},
		{"error-rate", "under 1%", "1%", "1%", true},
		{"saturation", "under 70%", "70%", "69%", false},
		{"saturation", "under 70%", "70%", "75%", true},
		{"correctness", "none", "any", "none", false},
		{"correctness", "none", "any", "mismatch", true},
	} {
		o := Observation{Kind: tc.kind, Expected: tc.expected, Threshold: tc.threshold, Observed: tc.observed}
		if o.Degraded() != tc.degraded {
			t.Errorf("kind=%s expected=%s observed=%s want degraded=%v", tc.kind, tc.expected, tc.observed, tc.degraded)
		}
	}
}
