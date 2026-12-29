package iosvpn_test

import (
	"bytes"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The iOS packet tunnel links mihomo and is under GPL-3.0; the app is not and
// must not become part of the same program (TUNNEL-LICENSE.md). These tests
// keep the two apart, in what they say and in what they build from.

const (
	root      = "../../"
	appModule = "github.com/oboo/moho"
	core      = "github.com/metacubex/mihomo"
	spdx      = "SPDX-License-Identifier: GPL-3.0-only"
	// shared is the one module both use. It is offered under the GPL and
	// under Bowel's own license, each side taking one.
	shared     = appModule + "/process"
	sharedSPDX = spdx + " OR PolyForm-Noncommercial-1.0.0"
)

// tunnelParts is what TUNNEL-LICENSE.md puts under the GPL.
var tunnelParts = []string{"mobile/bridge", "mobile/ios/PacketTunnel", "mobile/ios/build-tunnel.sh"}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(root + path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestTunnelSaysItsLicense(t *testing.T) {
	doc := read(t, "TUNNEL-LICENSE.md")
	for _, part := range tunnelParts {
		if !strings.Contains(doc, "`"+part) {
			t.Errorf("TUNNEL-LICENSE.md does not name %s", part)
		}
		err := filepath.WalkDir(root+part, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			switch filepath.Ext(path) {
			case ".go", ".swift", ".sh":
			default:
				return nil
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			lines := bytes.SplitN(b, []byte("\n"), 6)
			if head := bytes.Join(lines[:min(5, len(lines))], []byte("\n")); !bytes.Contains(head, []byte(spdx)) {
				t.Errorf("%s: its first lines have no %q", path, spdx)
			}
			return nil
		})
		if err != nil {
			t.Error(err)
		}
	}

	gpl := read(t, "mobile/bridge/LICENSE")
	if !strings.Contains(gpl, "GNU GENERAL PUBLIC LICENSE") || !strings.Contains(gpl, "Version 3, 29 June 2007") {
		t.Error("mobile/bridge/LICENSE is not the GPL, version 3")
	}
	if read(t, "mobile/ios/PacketTunnel/LICENSE") != gpl {
		t.Error("mobile/ios/PacketTunnel/LICENSE is not mobile/bridge's")
	}
}

func TestTunnelUsesNothingOfTheApp(t *testing.T) {
	const bridge = appModule + "/mobile/bridge"
	err := filepath.WalkDir(root+"mobile/bridge", func(path string, d fs.DirEntry, err error) error {
		if err != nil || filepath.Ext(path) != ".go" {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, i := range f.Imports {
			p, _ := strconv.Unquote(i.Path.Value)
			if (p == appModule || strings.HasPrefix(p, appModule+"/")) && p != bridge && !strings.HasPrefix(p, bridge+"/") && p != shared {
				t.Errorf("%s imports %s, which is not under the GPL", path, p)
			}
		}
		return nil
	})
	if err != nil {
		t.Error(err)
	}

	// What the extension is compiled from, besides the Go package.
	_, cmd, ok := strings.Cut(read(t, "mobile/ios/build-tunnel.sh"), " swiftc ")
	cmd, _, end := strings.Cut(cmd, " -o ")
	sources := regexp.MustCompile(`\S+\.swift\b`).FindAllString(cmd, -1)
	if !ok || !end || len(sources) == 0 {
		t.Fatal("build-tunnel.sh: found no Swift files in its swiftc command")
	}
	for _, s := range sources {
		if !strings.HasPrefix(s, "mobile/ios/PacketTunnel/") {
			t.Errorf("build-tunnel.sh compiles %s into the tunnel, which is not under the GPL", s)
		}
	}
}

// The module both use says it is offered under both licenses, and takes in
// nothing that is under one alone: Go's own library is all it imports.
func TestSharedIsUnderBoth(t *testing.T) {
	if doc := read(t, "TUNNEL-LICENSE.md"); !strings.Contains(doc, "`process/`") {
		t.Error("TUNNEL-LICENSE.md does not name process/")
	}
	if mod := read(t, "process/go.mod"); strings.Contains(mod, "require") {
		t.Error("process/go.mod requires other modules")
	}
	err := filepath.WalkDir(root+"process", func(path string, d fs.DirEntry, err error) error {
		if err != nil || filepath.Ext(path) != ".go" {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if head, _, _ := strings.Cut(string(b), "\npackage "); !strings.Contains(head, sharedSPDX) {
			t.Errorf("%s: its first lines have no %q", path, sharedSPDX)
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, b, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, i := range f.Imports {
			p, _ := strconv.Unquote(i.Path.Value)
			if first, _, _ := strings.Cut(p, "/"); strings.Contains(first, ".") {
				t.Errorf("%s imports %s", path, p)
			}
		}
		return nil
	})
	if err != nil {
		t.Error(err)
	}
}

func TestAppUsesNothingOfTheTunnel(t *testing.T) {
	// go.sum names every module the app's own could bring in.
	for _, f := range []string{"go.mod", "go.sum"} {
		for _, m := range []string{core + " ", appModule + "/mobile/bridge "} {
			if strings.Contains(read(t, f), m) {
				t.Errorf("%s names %s: the app must not link what is under the GPL", f, strings.TrimSpace(m))
			}
		}
	}
	// The app's side of the VPN, and its widgets.
	for _, dir := range []string{"swift", root + "mobile/ios/Widget"} {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			if filepath.Ext(path) != ".swift" {
				return nil
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if regexp.MustCompile(`(?m)^\s*import\s+Tunnel\b|PacketTunnel/`).Match(b) {
				t.Errorf("%s uses the tunnel, which is under the GPL", path)
			}
			return nil
		})
		if err != nil {
			t.Error(err)
		}
	}
	if s := read(t, "mobile/ios/build-widget.sh"); regexp.MustCompile(`Tunnel\.(xc)?framework|PacketTunnel/|mobile/bridge`).MatchString(s) {
		t.Error("build-widget.sh builds the widgets from the tunnel, which is under the GPL")
	}
}
