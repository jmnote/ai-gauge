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
	case w32.WM_EXITSIZEMOVE:
		rt.sizing.Store(false)
		go rt.fitContentHeight()
	case wmSizing:
		contentHeight := int(rt.contentHeight.Load())
		monitor := w32.MonitorFromWindow(hwnd, w32.MONITOR_DEFAULTTONEAREST)
		var info w32.MONITORINFO
		info.CbSize = uint32(unsafe.Sizeof(info))
		if contentHeight <= 0 || !w32.GetMonitorInfo(monitor, &info) {
			return 0, false
		}
		rect := *(**w32.RECT)(unsafe.Pointer(&lParam))
		sized := proportionalRect(
			sizingRect{int(rect.Left), int(rect.Top), int(rect.Right), int(rect.Bottom)},
			sizingEdge(wParam), contentHeight, float64(w32.GetDpiForWindow(hwnd))/96,
			int(info.RcWork.Right-info.RcWork.Left), int(info.RcWork.Bottom-info.RcWork.Top),
		)
		rect.Left, rect.Top = int32(sized.left), int32(sized.top)
		rect.Right, rect.Bottom = int32(sized.right), int32(sized.bottom)
		return 1, true
	}
	return 0, false
}
