package main

import (
	"time"

	"golang.org/x/sys/windows"
)

var procGetDoubleClickTime = windows.NewLazySystemDLL("user32.dll").NewProc("GetDoubleClickTime")

// doubleClickTime is the double click time set in Windows' mouse settings.
func doubleClickTime() time.Duration {
	if procGetDoubleClickTime.Find() != nil {
		return defaultDoubleClick
	}
	ms, _, _ := procGetDoubleClickTime.Call()
	if ms == 0 {
		return defaultDoubleClick
	}
	return time.Duration(ms) * time.Millisecond
}
