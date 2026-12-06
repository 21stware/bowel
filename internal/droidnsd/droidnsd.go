// Package droidnsd is 附近的 Bowel's announcement and search on Android:
// this Bowel advertised as _bowel._tcp and the others found, through the
// system's NsdManager. Go can't do either there: from Android 11 it can't
// list the interfaces multicast DNS needs. It is a native module,
// implemented in Kotlin (see internal/droidtv/AGENTS.md); elsewhere its
// constructor reports errors.ErrUnsupported.
package droidnsd

import "context"

// Nsd is the system's service discovery, for _bowel._tcp.
//
//mygo:native
type Nsd interface {
	// DeviceName is the name the device goes by: the one set in its
	// settings, else its model.
	DeviceName() string
	// Register announces this Bowel at port, its TXT record the fields
	// given, in place of what was announced before.
	Register(port int, id, name, kind, ver string)
	// Unregister withdraws the announcement.
	Unregister()
	// Browse is the Bowels that answer within ms, but self (an id), each
	// resolved to its IPv4 address.
	Browse(ctx context.Context, ms int, self string) ([]Found, error)
}

// Found is a Bowel found on the network.
type Found struct {
	ID   string
	Name string
	Kind string
	Ver  string
	// Addr is host:port.
	Addr string
}
