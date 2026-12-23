package ui

import "testing"

func TestRescaleWindowWidth(t *testing.T) {
	for _, tc := range []struct {
		width, from, to, want int
	}{
		{250, 100, 125, 313},
		{313, 125, 100, 250},
		{250, 100, 150, 375},
		{375, 150, 100, 250},
		{200, 100, 150, 300},
		{300, 150, 100, 200},
		{500, 100, 150, 600},
		{320, 0, 150, 320},
		{250, 0, 150, 300},
		{200, 0, 100, 200},
	} {
		if got := rescaleWindowWidth(tc.width, tc.from, tc.to); got != tc.want {
			t.Errorf("rescaleWindowWidth(%d, %d, %d) = %d, want %d", tc.width, tc.from, tc.to, got, tc.want)
		}
	}
}
