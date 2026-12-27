package terminal

import "testing"

func TestValidSize(t *testing.T) {
	cases := []struct {
		cols, rows int
		want       bool
	}{
		{80, 24, true},
		{MaxColumns, MaxRows, true},
		{1, 1, true},
		{0, 24, false},
		{80, 0, false},
		{-1, 24, false},
		{MaxColumns + 1, 24, false},
		{80, MaxRows + 1, false},
	}
	for _, tc := range cases {
		if got := ValidSize(tc.cols, tc.rows); got != tc.want {
			t.Fatalf("ValidSize(%d, %d) = %v, want %v", tc.cols, tc.rows, got, tc.want)
		}
	}
}
