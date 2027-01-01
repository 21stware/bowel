//go:build ios || android || (!darwin && !linux && !windows)

package procinfo

func listeners(uint16) []listener { return nil }

func programPath(int) string { return "" }
