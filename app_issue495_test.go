package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/routes"
)

func TestAppsInDirectoryFindsExecutablesRecursively(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"B.exe", "nested/A.EXE", "nested/readme.txt", ".hidden.exe"} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		mode := os.FileMode(0o755)
		if filepath.Base(path) == "readme.txt" {
			mode = 0o644
		}
		if err := os.WriteFile(path, nil, mode); err != nil {
			t.Fatal(err)
		}
	}
	got, err := appsInDirectory(root)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{"A.EXE", "B.exe"}) {
		t.Fatalf("appsInDirectory = %q, want sorted executable names", got)
	}
}

func TestExternalControllerUsesConfiguredAddress(t *testing.T) {
	m, err := core.New("/nonexistent/mihomo", filepath.Join(t.TempDir(), "core"))
	if err != nil {
		t.Fatal(err)
	}
	m.SetExternalController("127.0.0.1:9090", "secret")
	cfg, err := core.BuildConfig(core.Input{Routes: routes.Template(), Mode: "rule", Controller: m.ControllerFields(),
		Options: core.Options{ExtController: "127.0.0.1:9090", ExtSecret: "secret"}})
	if err != nil {
		t.Fatal(err)
	}
	if s := string(cfg); !strings.Contains(s, "external-controller: 127.0.0.1:9090") || !strings.Contains(s, "secret: secret") {
		t.Fatalf("config lacks the dashboards' controller:\n%s", s)
	}
}
