package main

import "runtime"

// What the app is by the system it runs on. A phone's system is Android or
// iOS: no tray, no menu bar, no window but the one, no system proxy to
// set (taking over is the system's VPN), no other program to start the app
// or reach it, a keyboard that comes up over the page. What only Android
// has (its updates as an APK, the apps left out of the VPN, the VPN's
// notification, a TV) goes by onAndroid, and what only iOS has by onIOS.

// mobileOS is whether goos is a phone's or a tablet's system.
func mobileOS(goos string) bool { return goos == "android" || goos == "ios" }

// onMobile is whether the app runs on a phone's or a tablet's system.
// A var, as onTV is, for tests to draw a phone's window on a computer.
var onMobile = mobileOS(runtime.GOOS)

// desktopServices is whether the app has what only a computer's does: a
// tray or menu bar icon, a global shortcut, an MCP server for the agents
// beside it. A phone's system has no tray, no shortcut that reaches an app
// in the background, and no other program that may reach the app's socket.
func desktopServices() bool { return !onMobile }

// corePorts is whether the core listens for what is set to it by hand: the
// local port's apps, the LAN's devices. Not on iOS, where the core is in
// the VPN's tunnel and opens no port (tunnelConfig), so nothing there
// offers one.
func corePorts() bool { return !onIOS }

// namesApps is whether the system tells which app a connection is of. iOS
// tells a VPN of none, so there the traffic goes by its sites, and nothing
// offers to look for an app.
func namesApps() bool { return !onIOS }

// onIOS is whether the app runs on an iPhone, an iPad or an Apple TV, where
// the core is the VPN's tunnel's (app_ios.go). A var, for the tests.
var onIOS = runtime.GOOS == "ios"

// appleTV is whether it is an Apple TV: iOS's app, driven by a remote, with
// the pages other TVs show, a tablet's. What an iPhone has and it doesn't:
// a camera, files to pick, a clipboard, a browser to open a page in, and a
// folder the system leaves alone (app_tvkeep.go). A var, for the tests.
var appleTV = tvosBuild

// filesAndCamera is whether the user can give the app a file or a code to
// scan. An Apple TV has neither: a link comes from a phone (ui_tv.go).
func filesAndCamera() bool { return !appleTV }

// clipboard is whether there is one to copy to and paste from.
func clipboard() bool { return !appleTV }
