// Copyright (c) 2026 Willingforce LLC
// SPDX-License-Identifier: GPL-3.0-only

package tunnel

import (
	"os"
	"path/filepath"
	"testing"
)

// A tunnel the app did not start runs the config made for the VPN on, where
// the app's last one was made with it off.
func TestReadConfig(t *testing.T) {
	const on, off = "mode: rule\ntun: {enable: true, mtu: 1}\n", "mode: rule\n"
	for _, c := range []struct {
		name, config, ready string
		mtu                 int // of the TUN that runs, 0 for an error
	}{
		{"the VPN was on", on, "tun: {mtu: 2}", 1},
		{"the VPN was off", off, "tun: {mtu: 2}", 2},
		{"off, nothing made for it", off, "", 0},
		{"off, and that one has none either", off, off, 0},
		{"no config", "", "tun: {mtu: 2}", 0},
	} {
		dir := t.TempDir()
		for name, text := range map[string]string{configFile: c.config, readyFile: c.ready} {
			if text == "" {
				continue
			}
			if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		_, tun, err := readConfig(dir)
		got, _ := tun["mtu"].(int)
		if got != c.mtu || (err != nil) != (c.mtu == 0) {
			t.Errorf("%s: mtu %d, %v; want %d", c.name, got, err, c.mtu)
		}
	}
}
