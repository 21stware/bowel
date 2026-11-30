//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

const (
	// GWL_EXSTYLE is -20, spelled as the unsigned value the API takes.
	gwlExStyle    = ^uintptr(19)
	wsExAppWindow = 0x00040000
)

var (
	user32               = syscall.NewLazyDLL("user32.dll")
	procEnumWindows      = user32.NewProc("EnumWindows")
	procGetWindowPID     = user32.NewProc("GetWindowThreadProcessId")
	procIsWindowVisible  = user32.NewProc("IsWindowVisible")
	procGetWindowTextW   = user32.NewProc("GetWindowTextW")
	procGetWindowLongPtr = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtr = user32.NewProc("SetWindowLongPtrW")
	procShowWindow       = user32.NewProc("ShowWindow")
)

// taskbarWindow gives this process's own window a taskbar entry.
//
// mygo creates it with WS_EX_WINDOWEDGE alone, and Windows keeps a window that
// has neither WS_EX_APPWINDOW nor an owner off the taskbar: the app could be
// reached from the tray only, and looking for it in the taskbar found nothing.
//
// Called after the window is shown, so the taskbar sees the new style on the
// next show it is given.
func taskbarWindow(title string) {
	self := uint32(syscall.Getpid())
	cb := syscall.NewCallback(func(hwnd syscall.Handle, _ uintptr) uintptr {
		var pid uint32
		procGetWindowPID.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&pid)))
		if pid != self {
			return 1
		}
		if v, _, _ := procIsWindowVisible.Call(uintptr(hwnd)); v == 0 {
			return 1
		}
		var buf [64]uint16
		n, _, _ := procGetWindowTextW.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if n == 0 || syscall.UTF16ToString(buf[:n]) != title {
			return 1
		}
		ex, _, _ := procGetWindowLongPtr.Call(uintptr(hwnd), gwlExStyle)
		if ex&wsExAppWindow != 0 {
			return 0
		}
		procSetWindowLongPtr.Call(uintptr(hwnd), gwlExStyle, ex|wsExAppWindow)
		// The taskbar reads the style when the window is shown again.
		procShowWindow.Call(uintptr(hwnd), 0)
		procShowWindow.Call(uintptr(hwnd), 5)
		return 0
	})
	procEnumWindows.Call(cb, 0)
}
