package ui

import "math"

const (
	baseWindowWidth   = 250
	baseSettingsWidth = 320
	maxSettingsWidth  = 480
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

func scaledHeight(width, contentHeight, workHeight int) int {
	height := int(math.Ceil(float64(contentHeight*width) / baseWindowWidth))
	if workHeight > 0 {
		height = min(height, workHeight)
	}
	return height
}

func settingsWidthFor(windowWidth int) int {
	return max(baseSettingsWidth, min(baseSettingsWidth*windowWidth/baseWindowWidth, maxSettingsWidth))
}

func proportionalRect(rect sizingRect, edge sizingEdge, contentHeight int, dpiScale float64, workWidth, workHeight int) sizingRect {
	ratio := float64(contentHeight) / baseWindowWidth
	width := float64(rect.right - rect.left)
	widthFromHeight := float64(rect.bottom-rect.top) / ratio
	switch edge {
	case edgeLeft, edgeRight:
	case edgeTop, edgeBottom:
		width = widthFromHeight
	default:
		width = max(width, widthFromHeight)
	}

	widest := min(maxWindowWidth*dpiScale, float64(workWidth), float64(workHeight)/ratio)
	width = math.Round(max(minWindowWidth*dpiScale, min(width, widest)))
	height := min(int(math.Ceil(width*ratio)), workHeight)

	switch edge {
	case edgeLeft, edgeTopLeft, edgeBottomLeft:
		rect.left = rect.right - int(width)
	default:
		rect.right = rect.left + int(width)
	}
	switch edge {
	case edgeTop, edgeTopLeft, edgeTopRight:
		rect.top = rect.bottom - height
	default:
		rect.bottom = rect.top + height
	}
	return rect
}
