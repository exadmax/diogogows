package main

import "testing"

func TestDOSAutoCandidate(t *testing.T) {
	for _, tc := range []struct{ installed, latest, failure, want string }{
		{"8.5.3", "8.5.4", "", "8.5.4"},
		{"8.5.4", "8.5.3", "", ""},
		{"8.5.4", "8.5.4", "", ""},
		{"8.5.3", "8.6.0-rc.1", "", ""},
		{"8.5.3", "8.5.4", "timeout", ""},
		{"", "8.5.4", "", ""},
	} {
		if got := dosAutoCandidate(tc.installed, updResult{Latest: tc.latest, Err: tc.failure}); got != tc.want {
			t.Errorf("%+v: got %q", tc, got)
		}
	}
}
