package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32               = windows.NewLazySystemDLL("user32.dll")
	procMsgWaitMultiple  = user32.NewProc("MsgWaitForMultipleObjectsEx")
	procPeekMessage      = user32.NewProc("PeekMessageW")
	procTranslateMessage = user32.NewProc("TranslateMessage")
	procDispatchMessage  = user32.NewProc("DispatchMessageW")
	procPostQuitMessage  = user32.NewProc("PostQuitMessage")
)

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      struct{ x, y int32 }
	private uint32
}

const (
	wmQuit             = 0x0012
	pmRemove           = 0x0001
	qsAllInput         = 0x04FF
	mwmoInputAvailable = 0x0004
)

// pumpUntil keeps the main thread's messages flowing until done closes.
// What other goroutines ask of the main thread (mygo's onMain: a tray
// icon, a window) arrives as a message; blocked instead, a shutdown that
// waits on any of it never ends, and the process with it, holding the
// single instance lock (#437). On the main thread.
func pumpUntil(done <-chan struct{}) {
	var m winMsg
	for {
		select {
		case <-done:
			return
		default:
		}
		procMsgWaitMultiple.Call(0, 0, 50, qsAllInput, mwmoInputAvailable)
		for {
			r, _, _ := procPeekMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, pmRemove)
			if r == 0 {
				break
			}
			if m.message == wmQuit {
				// For the loop outside, which ends the app: here only wait.
				procPostQuitMessage.Call(m.wParam)
				<-done
				return
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			procDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
		}
	}
}
