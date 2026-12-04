package engine

import "testing"

func TestSafeSlug(t *testing.T) {
	tests := map[string]string{
		"My App":        "my-app",
		"SMD Backend!!": "smd-backend",
		"  spaced  ":    "spaced",
		"a__b--c":       "a-b-c",
		"Ünïcode 2":     "n-code-2",
		"UPPER123":      "upper123",
	}
	for in, want := range tests {
		if got := safeSlug(in); got != want {
			t.Errorf("safeSlug(%q) = %q, want %q", in, got, want)
		}
	}
}
