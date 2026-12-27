// Package iosbars are an iPhone's and an iPad's own bars over Bowel's pages,
// which are drawn in one surface: the system's tab bar (UITabBar) and, over
// it, the field and the buttons of the tab shown, both of the system's Liquid
// Glass on iOS 26 and later. They are views above the surface, so what is drawn
// in it, a sheet as well, is under them: the app hides them while anything
// is over its pages. It is a native module, implemented in Swift (see
// AGENTS.md); elsewhere its constructor reports errors.ErrUnsupported.
//
// They stand on the window's first page, as UIKit's own do: a page pushed
// over it (ui.Router.SystemStack) slides over them, and they are back as it
// goes. The navigation bar of the pages pushed, which is the toolkit's, takes
// the look given here.
package iosbars

// Bars are the bars. The implementation applies what it is told together,
// at the main thread's next turn.
//
//mygo:native
//mygo:mainthread
type Bars interface {
	// Listen has the bars tell what the user does with them, once, before
	// anything else.
	//
	// onTab is a tab pressed, the one shown too. onText is what the field
	// holds as the user changes it, which SetText doesn't tell, and onFocus
	// whether it is being typed in. onSubmit is the keyboard's return key,
	// onErase its delete key in an empty field. onButton is a button
	// pressed, by its ID. onSize is how much of the screen's bottom the tab
	// bar covers, what the system covers there included, and how tall the
	// dock is, 0 without one.
	Listen(onTab func(i int), onText func(text string), onFocus func(on bool), onSubmit func(), onErase func(), onButton func(id string), onSize func(tabs, dock float64))
	// SetLook is how the bars look.
	SetLook(look Look)
	// Top reports whether the tab bar can stand at the screen's top, as an
	// iPad's own apps have it: from iPadOS 26.
	Top() bool
	// SetTop stands the tab bar at the screen's top, clear of the status
	// bar and of side at each end, or back at its bottom. At the top the
	// tabs are their titles alone, as in the system's own apps.
	SetTop(on bool, side float64)
	// SetTabs is the tab bar's tabs, and the one shown.
	SetTabs(tabs []Tab, shown int)
	// SetDock is the dock over the tab bar: nil for none.
	SetDock(dock *Dock)
	// SetText is what the dock's field holds.
	SetText(text string)
	// EndEditing puts the keyboard away.
	EndEditing()
	// SetShown slides the bars in or out at the screen's edge.
	SetShown(on bool)
	// SetLive says whether the bars take touches, the navigation bar too.
	// When they don't, what is drawn under them does: a menu open there
	// closes.
	SetLive(on bool)
	// SetOver says that a dialog or a sheet is drawn over the whole of a
	// page pushed, under the navigation bar, which dims with the page.
	SetOver(on bool)
}

// Look is a skin's look, its colors 0xRRGGBBAA. The glass is the system's,
// light or dark.
type Look struct {
	Dark bool
	Tint int64 // the tab shown, and a button that is on
	Rest int64 // the other tabs
	Ink  int64 // the other words and marks
	Hint int64 // a field's placeholder
	Warn int64 // a tab's badge
}

// Tab is a tab of the tab bar.
type Tab struct {
	Title  string
	Symbol string // an SF Symbol
	Badge  bool   // a dot on it
}

// Dock is a field with buttons after it.
type Dock struct {
	// ID says which dock it is: another one is made anew, its field empty.
	ID          string
	Placeholder string
	Label       string // the field's, for VoiceOver
	// Search makes the field a search, one line with a magnifying glass;
	// else it takes several lines, up to four in sight.
	Search bool
	// Cancel is the button that takes the others' place while the field is
	// being typed in, which puts the keyboard away: "" for none. Its ID is
	// "cancel".
	Cancel  string
	Buttons []Button
	// Over is how much of the page over the dock is the dock's too, in
	// points, as offers for what is being typed: a touch anywhere else on
	// the page puts the keyboard away.
	Over float64
}

// Button is a button of a dock: its symbol, its title, or both.
type Button struct {
	ID     string
	Title  string
	Symbol string // an SF Symbol
	Label  string // for VoiceOver
	On     bool   // filled with the tint
	Off    bool   // takes no press
}
