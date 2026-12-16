package server

import "testing"

func TestListenCount(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want int
	}{
		{"", 0}, {"invalid", 0}, {"-1", 0}, {"0", 0},
		{"1", 1}, {"025", 25}, {"999", 999}, {"1000", 1000}, {"1001", 1000},
		{"2147483648", 1000}, {"9223372036854775808", 1000},
		{"-9223372036854775809", 0},
	} {
		if got := listenCount(tc.raw); got != tc.want {
			t.Errorf("listenCount(%q) = %d, want %d", tc.raw, got, tc.want)
		}
	}
}
