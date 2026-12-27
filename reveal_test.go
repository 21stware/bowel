package main

import (
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// A phone's app opens a link, and hands over a file, through the system: it
// has no program to do it with, and iOS lets an app start none. The iPhone's
// links once ran macOS's open, for iOS built from the Mac's file, and each
// said "executable file not found". No test runs on a phone, so this reads
// the file each phone's system is built from.
func TestPhonesOpenLinksThroughTheSystem(t *testing.T) {
	want := map[string]string{"openURL": "mygo.Shell.OpenExternal", "revealFile": "mygo.Shell.ShowItemInFolder"}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, goos := range []string{"ios", "android"} {
		ctx := build.Default
		ctx.GOOS, ctx.GOARCH, ctx.CgoEnabled = goos, "arm64", true
		found := map[string]string{} // the function, and the file it is in
		for _, name := range files {
			if strings.HasSuffix(name, "_test.go") {
				continue
			}
			if ok, err := ctx.MatchFile(".", name); err != nil {
				t.Fatal(err)
			} else if !ok {
				continue
			}
			f, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range f.Decls {
				fn, ok := d.(*ast.FuncDecl)
				if !ok || fn.Recv != nil || want[fn.Name.Name] == "" {
					continue
				}
				found[fn.Name.Name] = name
				if calls := callsIn(fn); len(calls) != 1 || calls[0] != want[fn.Name.Name] {
					t.Errorf("%s: %s in %s calls %q, want %s alone", goos, fn.Name.Name, name, calls, want[fn.Name.Name])
				}
			}
		}
		for fn := range want {
			if found[fn] == "" {
				t.Errorf("%s: no file it is built from has %s", goos, fn)
			}
		}
	}
}

// callsIn are the functions fn calls, as its source writes them: "a.b.C".
func callsIn(fn *ast.FuncDecl) []string {
	var dotted func(ast.Expr) string
	dotted = func(e ast.Expr) string {
		switch e := e.(type) {
		case *ast.Ident:
			return e.Name
		case *ast.SelectorExpr:
			return dotted(e.X) + "." + e.Sel.Name
		case *ast.CallExpr:
			return dotted(e.Fun) + "()"
		}
		return "?"
	}
	var calls []string
	ast.Inspect(fn, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			calls = append(calls, dotted(c.Fun))
		}
		return true
	})
	return calls
}
