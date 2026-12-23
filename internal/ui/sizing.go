package ui

import (
	"math"

	"github.com/jmnote/ai-gauge/internal/config"
)

const (
	minLogicalWidth = 200
	maxLogicalWidth = 600
)

type sizingEdge int

const (
	edgeLeft sizingEdge = iota + 1
	edgeRight
	edgeTop
	edgeTopLeft
	edgeTopRight
	edgeBottom
	edgeBottomLeft
	edgeBottomRight
)

type sizingRect struct {
	left, top, right, bottom int
}

const sizingEvent = "aigauge:window-sizing"

type sizingUpdate struct {
	Active       bool    `json:"active"`
	LogicalWidth float64 `json:"logicalWidth"`
	Scale        int     `json:"scale"`
	Maximized    bool    `json:"maximized"`
	Restored     bool    `json:"restored"`
}

type dragState struct {
	active       bool
	scaling      bool
	logicalWidth float64
}

type windowRestore struct {
	scale, width, x, y int
}

type sizingContext struct {
	contentHeight int
	scale         float64
	logicalWidth  float64
	dpiScale      float64
	workWidth     int
	workHeight    int
}

func (edge sizingEdge) scales() bool { return edge != edgeLeft && edge != edgeRight }

func scaledHeight(contentHeight, scale, workHeight int) int {
	height := (contentHeight*scale + 99) / 100
	if workHeight > 0 {
		height = min(height, workHeight)
	}
	return height
}

func narrowestWidth(scale int) int {
	return max(minWindowWidth, (minLogicalWidth*scale+99)/100)
}

func rescaledWidth(width, from, to int) int {
	return max(minWindowWidth, min((width*to+from/2)/from, maxWindowWidth))
}

func maximizedScale(contentHeight, workHeight int) int {
	return max(config.MinUIScale, workHeight*100/contentHeight)
}

func anchoredX(x, oldWidth, newWidth, origin, extent int) int {
	touchesRight := x+oldWidth >= origin+extent-1
	if touchesRight && x > origin {
		return x + oldWidth - newWidth
	}
	return x
}

func dragScale(width, logicalWidth float64) int {
	return max(config.MinUIScale, min(int(math.Round(width/logicalWidth*100)), config.MaxUIScale))
}

func sizedRect(rect sizingRect, edge sizingEdge, ctx sizingContext) sizingRect {
	width := float64(rect.right - rect.left)
	contentHeight := float64(ctx.contentHeight)
	var height float64
	if edge.scales() {
		ratio := contentHeight / ctx.logicalWidth
		widthFromHeight := float64(rect.bottom-rect.top) / ratio
		if edge == edgeTop || edge == edgeBottom {
			width = widthFromHeight
		} else {
			width = max(width, widthFromHeight)
		}
		narrowest := max(minWindowWidth, ctx.logicalWidth*config.MinUIScale/100) * ctx.dpiScale
		widest := min(maxWindowWidth, ctx.logicalWidth*config.MaxUIScale/100) * ctx.dpiScale
		widest = min(widest, float64(ctx.workWidth), float64(ctx.workHeight)/ratio)
		width = math.Round(max(narrowest, min(width, widest)))
		height = width * ratio
	} else {
		narrowest := max(minWindowWidth, minLogicalWidth*ctx.scale) * ctx.dpiScale
		widest := min(maxWindowWidth, maxLogicalWidth*ctx.scale) * ctx.dpiScale
		width = math.Round(max(narrowest, min(width, widest, float64(ctx.workWidth))))
		height = contentHeight * ctx.scale * ctx.dpiScale
	}
	pixelHeight := min(int(math.Ceil(height)), ctx.workHeight)

	switch edge {
	case edgeLeft, edgeTopLeft, edgeBottomLeft:
		rect.left = rect.right - int(width)
	default:
		rect.right = rect.left + int(width)
	}
	switch edge {
	case edgeTop, edgeTopLeft, edgeTopRight:
		rect.top = rect.bottom - pixelHeight
	default:
		rect.bottom = rect.top + pixelHeight
	}
	return rect
}
