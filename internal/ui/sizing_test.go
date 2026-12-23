package ui

import "testing"

func TestProportionalRect(t *testing.T) {
	start := sizingRect{100, 100, 350, 500}
	for _, tc := range []struct {
		name string
		rect sizingRect
		edge sizingEdge
		dpi  float64
		want sizingRect
	}{
		{"right grows height", sizingRect{100, 100, 600, 500}, edgeRight, 1, sizingRect{100, 100, 600, 900}},
		{"left keeps right edge", sizingRect{0, 100, 350, 500}, edgeLeft, 1, sizingRect{0, 100, 350, 660}},
		{"bottom grows width", sizingRect{100, 100, 350, 700}, edgeBottom, 1, sizingRect{100, 100, 475, 700}},
		{"top keeps bottom edge", sizingRect{100, 20, 350, 500}, edgeTop, 1, sizingRect{100, 20, 400, 500}},
		{"top left keeps bottom right", sizingRect{0, 100, 350, 500}, edgeTopLeft, 1, sizingRect{0, -60, 350, 500}},
		{"bottom right uses larger axis", sizingRect{100, 100, 400, 900}, edgeBottomRight, 1, sizingRect{100, 100, 600, 900}},
		{"minimum", sizingRect{100, 100, 110, 500}, edgeRight, 1, sizingRect{100, 100, 300, 420}},
		{"limited by work height", sizingRect{100, 100, 1500, 500}, edgeRight, 1, sizingRect{100, 100, 725, 1100}},
		{"minimum follows dpi", sizingRect{100, 100, 110, 500}, edgeRight, 1.5, sizingRect{100, 100, 400, 580}},
		{"unchanged", start, edgeRight, 1, start},
	} {
		if got := proportionalRect(tc.rect, tc.edge, 400, tc.dpi, 1920, 1000); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func TestSettingsWidthFor(t *testing.T) {
	for width, want := range map[int]int{200: 320, 250: 320, 312: 399, 375: 480, 1000: 480} {
		if got := settingsWidthFor(width); got != want {
			t.Errorf("settingsWidthFor(%d) = %d, want %d", width, got, want)
		}
	}
}
