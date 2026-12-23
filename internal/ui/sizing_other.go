//go:build !windows

package ui

func (rt *runtime) interceptMessage(uintptr, uint32, uintptr, uintptr) (uintptr, bool) {
	return 0, false
}
