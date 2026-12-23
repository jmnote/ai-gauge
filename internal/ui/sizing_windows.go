package ui

import (
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/w32"
)

const wmSizing = 0x0214

func (rt *runtime) interceptMessage(hwnd uintptr, msg uint32, wParam, lParam uintptr) (uintptr, bool) {
	switch msg {
	case w32.WM_ENTERSIZEMOVE:
		rt.sizing.Store(true)
		rt.drag = dragState{}
	case w32.WM_EXITSIZEMOVE:
		drag := rt.drag
		rt.drag = dragState{}
		if drag.scaling {
			rt.uiScale.Store(int32(dragScale(windowWidthDIP(hwnd), drag.logicalWidth)))
		}
		rt.sizing.Store(false)
		if drag.active {
			go rt.finishSizing()
		} else {
			go rt.fitContentHeight()
		}
	case wmSizing:
		rect := *(**w32.RECT)(unsafe.Pointer(&lParam))
		if rt.maximized.Load() {
			*rect = *w32.GetWindowRect(hwnd)
			return 1, true
		}
		contentHeight := int(rt.contentHeight.Load())
		monitor := w32.MonitorFromWindow(hwnd, w32.MONITOR_DEFAULTTONEAREST)
		var info w32.MONITORINFO
		info.CbSize = uint32(unsafe.Sizeof(info))
		if contentHeight <= 0 || !w32.GetMonitorInfo(monitor, &info) {
			return 0, false
		}
		edge := sizingEdge(wParam)
		scale := float64(rt.uiScale.Load()) / 100
		if !rt.drag.active {
			rt.drag = dragState{active: true, scaling: edge.scales(), logicalWidth: windowWidthDIP(hwnd) / scale}
			update := sizingUpdate{Active: true}
			if rt.drag.scaling {
				update.LogicalWidth = rt.drag.logicalWidth
			}
			go rt.application.Event.Emit(sizingEvent, update)
		}
		sized := sizedRect(
			sizingRect{int(rect.Left), int(rect.Top), int(rect.Right), int(rect.Bottom)}, edge,
			sizingContext{
				contentHeight: contentHeight,
				scale:         scale,
				logicalWidth:  rt.drag.logicalWidth,
				dpiScale:      dpiScale(hwnd),
				workWidth:     int(info.RcWork.Right - info.RcWork.Left),
				workHeight:    int(info.RcWork.Bottom - info.RcWork.Top),
			},
		)
		rect.Left, rect.Top = int32(sized.left), int32(sized.top)
		rect.Right, rect.Bottom = int32(sized.right), int32(sized.bottom)
		return 1, true
	}
	return 0, false
}

func dpiScale(hwnd uintptr) float64 { return float64(w32.GetDpiForWindow(hwnd)) / 96 }

func windowWidthDIP(hwnd uintptr) float64 {
	rect := w32.GetWindowRect(hwnd)
	return float64(rect.Right-rect.Left) / dpiScale(hwnd)
}
