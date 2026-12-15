package choice

import (
	"strings"
	"testing"
)

// TestCompletionBoundRefusesRather than clamping fixes the transport's own rule:
// when no cap is declared the reference bound applies, and a declared value the
// transport cannot serve is refused with a message naming the setting, because a
// silently shrunk cap would hide a provider misconfiguration.
func TestCompletionBoundRefusesRatherThanClamping(t *testing.T) {
	cases := []struct {
		name     string
		settings map[string]any
		want     int
		wantErr  string
	}{
		{"no setting", nil, DefaultMaxTokens, ""},
		{"empty settings", map[string]any{}, DefaultMaxTokens, ""},
		{"one token", map[string]any{SettingMaxTokens: float64(1)}, 1, ""},
		{"largest served", map[string]any{SettingMaxTokens: float64(MaxMaxTokens)}, MaxMaxTokens, ""},
		{"above largest", map[string]any{SettingMaxTokens: float64(MaxMaxTokens + 1)}, 0, "must be at most"},
		{"zero", map[string]any{SettingMaxTokens: float64(0)}, 0, "positive integer"},
		{"negative", map[string]any{SettingMaxTokens: float64(-1)}, 0, "positive integer"},
		{"fraction", map[string]any{SettingMaxTokens: 1.5}, 0, "positive integer"},
		{"not a number", map[string]any{SettingMaxTokens: "128"}, 0, "must be a number"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := completionBound(tc.settings)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("completionBound(%v) error = %v, want none", tc.settings, err)
				}
				if got != tc.want {
					t.Fatalf("completionBound(%v) = %d, want %d", tc.settings, got, tc.want)
				}
				return
			}
			if err == nil {
				t.Fatalf("completionBound(%v) = %d, want an error containing %q", tc.settings, got, tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("completionBound(%v) error = %q, want it to contain %q", tc.settings, err, tc.wantErr)
			}
			if !strings.Contains(err.Error(), SettingMaxTokens) {
				t.Fatalf("completionBound(%v) error = %q, want it to name %q", tc.settings, err, SettingMaxTokens)
			}
			if got != 0 {
				t.Fatalf("completionBound(%v) returned %d on error, want 0", tc.settings, got)
			}
		})
	}
}
