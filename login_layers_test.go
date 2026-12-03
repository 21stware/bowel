package main

import "testing"

func TestHasRunAsAdmin(t *testing.T) {
	for v, want := range map[string]bool{
		"~ RUNASADMIN":                     true,
		"~ WIN8RTM RUNASADMIN":             true,
		"runasadmin":                       true,
		"~ HIGHDPIAWARE":                   false,
		"~ RUNASADMINX":                    false,
		"":                                 false,
		"~ DISABLEDXMAXIMIZEDWINDOWEDMODE": false,
	} {
		if got := hasRunAsAdmin(v); got != want {
			t.Errorf("hasRunAsAdmin(%q) = %v, want %v", v, got, want)
		}
	}
}

func TestLayerIsExe(t *testing.T) {
	paths := []string{`C:\Users\a\scoop\apps\bowel\current\bowel.exe`, `C:\Users\a\scoop\apps\bowel\0.4.12\bowel.exe`}
	if !layerIsExe(`c:\users\a\scoop\apps\bowel\0.4.12\BOWEL.EXE`, paths) {
		t.Error("a path in other case is the same program")
	}
	if layerIsExe(`C:\Users\a\scoop\shims\bowel.exe`, paths) {
		t.Error("the shim is another program")
	}
	if layerIsExe("", []string{""}) {
		t.Error("an empty path matches nothing")
	}
}
