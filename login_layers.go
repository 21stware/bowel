package main

import "strings"

// Windows skips, at login, a Run entry whose program must be elevated:
// with no prompt and no message, so that 开机启动 is on in bowel and in
// Windows' Startup apps and bowel still doesn't open. bowel never asks to
// be elevated (TUN's core is, on its own), but the user can mark the
// program 以管理员身份运行 in its Compatibility tab, which Windows keeps in
// AppCompatFlags\Layers as RUNASADMIN under the program's path.

// layersKey is where Windows keeps a program's compatibility settings, in
// HKCU for the user's own and HKLM for 更改所有用户的设置.
const layersKey = `Software\Microsoft\Windows NT\CurrentVersion\AppCompatFlags\Layers`

// layerIsExe says whether the value name, a program's path, is one of
// paths: Windows compares paths without case.
func layerIsExe(name string, paths []string) bool {
	for _, p := range paths {
		if p != "" && strings.EqualFold(name, p) {
			return true
		}
	}
	return false
}

// hasRunAsAdmin says whether a Layers value, such as "~ RUNASADMIN
// WIN8RTM", makes the program run elevated.
func hasRunAsAdmin(layers string) bool {
	for _, f := range strings.Fields(layers) {
		if strings.EqualFold(f, "RUNASADMIN") {
			return true
		}
	}
	return false
}
