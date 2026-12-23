package ui

import "testing"

func TestSizedRect(t *testing.T) {
	base := sizingContext{contentHeight: 400, scale: 1, logicalWidth: 250, dpiScale: 1, workWidth: 1920, workHeight: 1000}
	scaled := base
	scaled.scale = 1.5
	highDPI := base
	highDPI.dpiScale = 1.5
	tall := base
	tall.contentHeight = 800
	for _, tc := range []struct {
		name string
		rect sizingRect
		edge sizingEdge
		ctx  sizingContext
		want sizingRect
	}{
		{"right changes only width", sizingRect{100, 100, 600, 500}, edgeRight, base, sizingRect{100, 100, 600, 500}},
		{"left keeps right edge", sizingRect{0, 100, 350, 500}, edgeLeft, base, sizingRect{0, 100, 350, 500}},
		{"width maximum", sizingRect{100, 100, 900, 500}, edgeRight, base, sizingRect{100, 100, 700, 500}},
		{"width minimum follows scale", sizingRect{100, 100, 200, 700}, edgeRight, scaled, sizingRect{100, 100, 400, 700}},
		{"width drag at high dpi", sizingRect{100, 100, 110, 700}, edgeRight, highDPI, sizingRect{100, 100, 400, 700}},
		{"bottom scales width", sizingRect{100, 100, 350, 700}, edgeBottom, base, sizingRect{100, 100, 475, 700}},
		{"top keeps bottom edge", sizingRect{100, 20, 350, 500}, edgeTop, base, sizingRect{100, 20, 400, 500}},
		{"top left keeps bottom right", sizingRect{0, 100, 350, 500}, edgeTopLeft, base, sizingRect{0, -60, 350, 500}},
		{"corner uses larger axis", sizingRect{100, 100, 400, 900}, edgeBottomRight, base, sizingRect{100, 100, 600, 900}},
		{"corner minimum", sizingRect{100, 100, 110, 110}, edgeBottomRight, base, sizingRect{100, 100, 350, 500}},
		{"corner maximum", sizingRect{100, 100, 1500, 500}, edgeBottomRight, base, sizingRect{100, 100, 600, 900}},
		{"corner limited by work height", sizingRect{100, 100, 1500, 500}, edgeBottomRight, tall, sizingRect{100, 100, 413, 1100}},
	} {
		if got := sizedRect(tc.rect, tc.edge, tc.ctx); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func TestDragScale(t *testing.T) {
	for _, tc := range []struct {
		width, logicalWidth float64
		want                int
	}{{250, 250, 100}, {315, 250, 126}, {100, 250, 100}, {1200, 250, 200}} {
		if got := dragScale(tc.width, tc.logicalWidth); got != tc.want {
			t.Errorf("dragScale(%v, %v) = %d, want %d", tc.width, tc.logicalWidth, got, tc.want)
		}
	}
}

func TestAnchoredX(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		x, oldWidth, newWidth int
		want                  int
	}{
		{"right edge stays docked", 1500, 420, 250, 1670},
		{"free window keeps left", 800, 420, 250, 800},
		{"left edge stays docked", 0, 420, 250, 0},
		{"full width keeps left", 0, 1920, 250, 0},
	} {
		if got := anchoredX(tc.x, tc.oldWidth, tc.newWidth, 0, 1920); got != tc.want {
			t.Errorf("%s: got %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestMaximizedScale(t *testing.T) {
	for _, tc := range []struct{ contentHeight, workHeight, want int }{
		{800, 1000, 125}, {450, 1232, 273}, {100, 1000, 1000}, {2000, 1000, 100},
	} {
		if got := maximizedScale(tc.contentHeight, tc.workHeight); got != tc.want {
			t.Errorf("maximizedScale(%d, %d) = %d, want %d", tc.contentHeight, tc.workHeight, got, tc.want)
		}
	}
}

func TestNarrowestWidth(t *testing.T) {
	for scale, want := range map[int]int{100: 200, 149: 298, 150: 300, 200: 400} {
		if got := narrowestWidth(scale); got != want {
			t.Errorf("narrowestWidth(%d) = %d, want %d", scale, got, want)
		}
	}
}
