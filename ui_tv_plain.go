package main

// A TV draws plainly: what it shows, not what decorates it. Its GPU (a
// Mali-G52 in the OnePlus TV) shades a 1080p frame in tens of milliseconds,
// and a skin's texture laid over the whole window costs more than the
// rest of the frame, while the map's pulse around you redraws the window
// whole twenty times a second at rest. So on a TV no skin lays its
// texture (or its snow) over the window, and the map holds still: the
// pulse and the comets drawn where they stand at rest, asking for no
// frames. Desktops and phones draw as before: each asks tvPlain first.

// tvPlain reports whether the window draws plainly, as a TV does.
func tvPlain() bool { return tvMode() }

// tvNoMap reports whether the map's land, routes and places go undrawn,
// as on a TV: across a room the map says little that the groups and the
// numbers over it do not, and it is the most a TV's GPU draws. Its pane
// stays, with the speed, the stats and the traffic over it.
func tvNoMap() bool { return tvMode() }
