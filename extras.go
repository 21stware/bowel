package main

// Where what is built in from outside this repository joins the app: a build
// may lay more files over these (go build -overlay) and add to the lists
// below from an init. A build of this repository alone leaves them empty.
var (
	// extraStart runs as the app starts, on the main thread, before anything
	// is drawn and before the core has its config. It is where a page of the
	// settings is added (settingsSections, settingsGroups).
	extraStart []func(a *App)
	// extraLinks see each link the system opens Bowel with before Bowel does;
	// one that returns true has taken it.
	extraLinks []func(a *App, raw string) bool
)
