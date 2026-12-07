// Command port-stubs writes port_stubs.go and port_stubs_test.go at the
// module's root, for the port to MyGo 1.0 (tmp/20261207-mygo-1.0/port-guide.md):
// each declaration of a file not yet ported, one marked `//go:build mygo0`,
// with its type kept and its body a panic (a parameterless new… returns
// the zero value, as newUI calls them), so that the files already
// ported build, vet and test on their own. Types that no longer exist in
// 1.0 become any. Run it from the module's root after tagging or
// untagging a file; both files are ignored by git, and this command goes
// with them once every file is ported.
package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/types"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
)

const tag = "mygo0"

func main() {
	cfg := &packages.Config{
		Mode:       packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo,
		Tests:      true,
		BuildFlags: []string{"-tags=" + tag},
	}
	pkgs, err := packages.Load(cfg, ".")
	if err != nil {
		fail(err)
	}
	// The test variant of the package has its files and its tests'.
	var p *packages.Package
	for _, q := range pkgs {
		if q.Name == "main" && strings.Contains(q.ID, ".test]") {
			p = q
		}
	}
	if p == nil {
		fail(fmt.Errorf("no test variant of the package in ."))
	}
	g := map[bool]*gen{false: newGen(p.Types), true: newGen(p.Types)}
	var tagged []string
	for _, f := range p.Syntax {
		name := p.Fset.Position(f.Pos()).Filename
		if !taggedFile(f) {
			continue
		}
		base := filepath.Base(name)
		tagged = append(tagged, base)
		g[strings.HasSuffix(base, "_test.go")].file(p, f, base)
	}
	sort.Strings(tagged)
	if err := g[false].write("port_stubs.go", ""); err != nil {
		fail(err)
	}
	var help bytes.Buffer
	help.WriteString("\n// portStubbed is the files not yet ported.\nvar portStubbed = map[string]bool{\n")
	for _, f := range tagged {
		fmt.Fprintf(&help, "\t%q: true,\n", f)
	}
	help.WriteString("}\n\n// needsPorted skips a test that runs code of a file not yet ported.\nfunc needsPorted(t testing.TB, files ...string) {\n\tt.Helper()\n\tfor _, f := range files {\n\t\tif portStubbed[f] {\n\t\t\tt.Skipf(\"needs %s ported to MyGo 1.0\", f)\n\t\t}\n\t}\n}\n")
	g[true].imports["testing"] = "testing"
	if err := g[true].write("port_stubs_test.go", help.String()); err != nil {
		fail(err)
	}
	fmt.Printf("%d files stubbed, %d declarations\n", len(tagged), g[false].n+g[true].n)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "port-stubs:", err)
	os.Exit(1)
}

// taggedFile says whether f's build constraint is exactly the tag.
func taggedFile(f *ast.File) bool {
	for _, cg := range f.Comments {
		if cg.Pos() > f.Package {
			break
		}
		for _, c := range cg.List {
			if strings.TrimSpace(c.Text) == "//go:build "+tag {
				return true
			}
		}
	}
	return false
}

type gen struct {
	self    *types.Package
	buf     bytes.Buffer
	imports map[string]string // name → path
	n       int
}

func newGen(self *types.Package) *gen { return &gen{self: self, imports: map[string]string{}} }

func (g *gen) qual(p *types.Package) string {
	if p == g.self {
		return ""
	}
	name := p.Name()
	for i := 2; ; i++ {
		if path, ok := g.imports[name]; !ok || path == p.Path() {
			break
		}
		name = fmt.Sprintf("%s%d", p.Name(), i)
	}
	g.imports[name] = p.Path()
	return name
}

var invalid = regexp.MustCompile(`invalid type`)

func (g *gen) typ(t types.Type) string {
	return invalid.ReplaceAllString(types.TypeString(t, g.qual), "any")
}

func (g *gen) file(p *packages.Package, f *ast.File, base string) {
	fmt.Fprintf(&g.buf, "\n// %s\n", base)
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil && (d.Name.Name == "init" || d.Name.Name == "main") {
				continue
			}
			fn, ok := p.TypesInfo.Defs[d.Name].(*types.Func)
			if !ok {
				continue
			}
			g.fun(fn)
		case *ast.GenDecl:
			for _, sp := range d.Specs {
				switch sp := sp.(type) {
				case *ast.TypeSpec:
					tn, ok := p.TypesInfo.Defs[sp.Name].(*types.TypeName)
					if !ok {
						continue
					}
					g.typeDecl(tn)
				case *ast.ValueSpec:
					for _, id := range sp.Names {
						if id.Name == "_" {
							continue
						}
						switch o := p.TypesInfo.Defs[id].(type) {
						case *types.Const:
							g.constDecl(o)
						case *types.Var:
							fmt.Fprintf(&g.buf, "var %s %s\n", o.Name(), g.typ(o.Type()))
							g.n++
						}
					}
				}
			}
		}
	}
}

func (g *gen) fun(fn *types.Func) {
	sig := fn.Type().(*types.Signature)
	g.buf.WriteString("func ")
	if r := sig.Recv(); r != nil {
		name := r.Name()
		if name == "" || name == "_" {
			name = "_"
		}
		fmt.Fprintf(&g.buf, "(%s %s) ", name, g.typ(r.Type()))
	}
	g.buf.WriteString(fn.Name())
	var s bytes.Buffer
	types.WriteSignature(&s, sig, g.qual)
	g.buf.WriteString(invalid.ReplaceAllString(s.String(), "any"))
	// A test of a file not yet ported is skipped, not failed, so that the
	// whole suite runs past it.
	if sig.Recv() == nil && sig.Params().Len() == 1 && sig.Params().At(0).Type().String() == "*testing.T" && sig.Params().At(0).Name() != "" && sig.Params().At(0).Name() != "_" && strings.HasPrefix(fn.Name(), "Test") {
		fmt.Fprintf(&g.buf, " { %s.Skip(%q) }\n", sig.Params().At(0).Name(), "not ported to MyGo 1.0")
		g.n++
		return
	}
	// A constructor of a page's state (newHomeUI) is called by newUI, which
	// the ported files' tests need: it makes the zero state instead.
	if sig.Recv() == nil && sig.Params().Len() == 0 && sig.Results().Len() == 1 && strings.HasPrefix(fn.Name(), "new") {
		fmt.Fprintf(&g.buf, " { var r %s; return r }\n", g.typ(sig.Results().At(0).Type()))
		g.n++
		return
	}
	fmt.Fprintf(&g.buf, " { panic(%q) }\n", "not ported to MyGo 1.0: "+fn.Name())
	g.n++
}

func (g *gen) typeDecl(tn *types.TypeName) {
	g.n++
	if tn.IsAlias() {
		fmt.Fprintf(&g.buf, "type %s = %s\n", tn.Name(), g.typ(types.Unalias(tn.Type())))
		return
	}
	named := tn.Type().(*types.Named)
	tps := ""
	if l := named.TypeParams(); l != nil && l.Len() > 0 {
		var parts []string
		for i := range l.Len() {
			tp := l.At(i)
			parts = append(parts, tp.Obj().Name()+" "+g.typ(tp.Constraint()))
		}
		tps = "[" + strings.Join(parts, ", ") + "]"
	}
	fmt.Fprintf(&g.buf, "type %s%s %s\n", tn.Name(), tps, g.typ(named.Underlying()))
}

func (g *gen) constDecl(c *types.Const) {
	g.n++
	if c.Val().Kind() == 0 { // unknown: the expression did not type-check
		fmt.Fprintf(&g.buf, "var %s %s\n", c.Name(), g.typ(c.Type()))
		return
	}
	if b, ok := c.Type().(*types.Basic); ok && b.Info()&types.IsUntyped != 0 {
		fmt.Fprintf(&g.buf, "const %s = %s\n", c.Name(), c.Val().ExactString())
		return
	}
	fmt.Fprintf(&g.buf, "const %s %s = %s\n", c.Name(), g.typ(c.Type()), c.Val().ExactString())
}

func (g *gen) write(name, extra string) error {
	var out bytes.Buffer
	out.WriteString("// Code generated by scripts/port-stubs; DO NOT EDIT.\n\n//go:build !" + tag + "\n\npackage main\n\n")
	if len(g.imports) > 0 {
		names := make([]string, 0, len(g.imports))
		for n := range g.imports {
			names = append(names, n)
		}
		sort.Strings(names)
		out.WriteString("import (\n")
		for _, n := range names {
			fmt.Fprintf(&out, "\t%s %q\n", n, g.imports[n])
		}
		out.WriteString(")\n")
	}
	out.Write(g.buf.Bytes())
	out.WriteString(extra)
	src, err := format.Source(out.Bytes())
	if err != nil {
		os.WriteFile(name, out.Bytes(), 0o644)
		return fmt.Errorf("%s: %v", name, err)
	}
	return os.WriteFile(name, src, 0o644)
}
