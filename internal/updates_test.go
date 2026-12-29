package internal

import "testing"

func TestIsNewerVersion(t *testing.T) {
	cases := []struct {
		current string
		latest  string
		want    bool
	}{
		{"1.0.0", "1.0.1", true},
		{"1.0.0", "v1.1.0", true},
		{"1.2.0", "1.2.0", false},
		{"1.2.0", "1.1.9", false},
		{"1.0.0", "2.0.0-beta.1", true},
	}
	for _, tc := range cases {
		if got := IsNewerVersion(tc.current, tc.latest); got != tc.want {
			t.Errorf("IsNewerVersion(%q, %q) = %v, want %v", tc.current, tc.latest, got, tc.want)
		}
	}
}
