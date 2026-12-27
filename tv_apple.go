//go:build tvos

package main

// tvosBuild is whether this is an Apple TV's app: GOOS=ios with the tag
// tvos, as Go has no tvOS of its own (third_party/mygo/cmd/mygo/tvos.go).
const tvosBuild = true

// An Apple TV has a remote and nothing else to drive it with, known from
// the start, where Android's is asked (ui_tv_focus_android.go).
func init() { tvRemote.Store(true) }
