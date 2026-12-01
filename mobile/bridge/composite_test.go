package bridge

import (
	"context"
	"slices"
	"testing"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/mihomo"
	"github.com/oboo/moho/internal/provider"
)

// The landing of the composite nodes here: aes-128-gcm:x at 192.0.2.9.
const homeLink = "ss://YWVzLTEyOC1nY206eA==@192.0.2.9:8388#家宽"

// configGroup is the group of cfg called name, nil when there is none.
func configGroup(cfg map[string]any, name string) map[string]any {
	for _, g := range cfg["proxy-groups"].([]any) {
		if g := g.(map[string]any); g["name"] == name {
			return g
		}
	}
	return nil
}

// A composite node made on the phone goes out through its entry, as on the
// desktop: its provider keeps the landing and dials through a hidden group
// of the entry's provider's nodes.
func TestCompositeReachesConfig(t *testing.T) {
	x := testBridge(t)
	ctx := context.Background()
	entry := x.store.List()[0].ID
	id, err := x.addComposite(ctx, provider.Chain{EntryFrom: entry}, homeLink)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config(t, x)
	pv, ok := cfg["proxy-providers"].(map[string]any)["p-"+id].(map[string]any)
	if !ok {
		t.Fatalf("no provider for the composite node: %v", cfg["proxy-providers"])
	}
	if via := pv["override"].(map[string]any)["dialer-proxy"]; via != core.EntryGroup(id) {
		t.Errorf("dialer-proxy = %v, want %s", via, core.EntryGroup(id))
	}
	g := configGroup(cfg, core.EntryGroup(id))
	if g == nil {
		t.Fatal("no entry group")
	}
	if g["type"] != "url-test" || !slices.Equal(g["use"].([]any), []any{"p-" + entry}) {
		t.Errorf("entry group = %v, want the fastest of p-%s", g, entry)
	}

	// A fixed entry is that node alone.
	if err := x.editComposite(ctx, id, provider.Chain{EntryFrom: entry, Entry: "香港 02"}, ""); err != nil {
		t.Fatal(err)
	}
	g = configGroup(config(t, x), core.EntryGroup(id))
	if g["type"] != "select" {
		t.Errorf("fixed entry group = %v, want a select", g)
	}
	if p, _ := x.store.Get(id); p.Chain.Landing != "家宽" {
		t.Errorf("landing = %q, want the link it had kept", p.Chain.Landing)
	}
}

// Its row says what it is made of, and its one node goes by its name.
func TestCompositeView(t *testing.T) {
	x := testBridge(t)
	ctx := context.Background()
	entry := x.store.List()[0]
	id, err := x.addComposite(ctx, provider.Chain{EntryFrom: entry.ID}, homeLink)
	if err != nil {
		t.Fatal(err)
	}
	v := x.view()
	i := slices.IndexFunc(v.Providers, func(p providerData) bool { return p.ID == id })
	if i < 0 {
		t.Fatal("no row for the composite node")
	}
	p := v.Providers[i]
	if p.Kind != "composite" || p.Chain == nil || p.Chain.EntryName != entry.Name || p.Chain.LandingKind != "ss" || p.Error != "" {
		t.Errorf("row = %+v, chain %+v", p, p.Chain)
	}
	if !slices.ContainsFunc(v.Nodes, func(n nodeData) bool { return n.Provider == id && n.Display == p.Name }) {
		t.Errorf("no node %q of the composite node among %v", p.Name, v.Nodes)
	}

	// With its entry's provider off it carries nothing: it says so, leaves
	// the config, and its node is on offer nowhere.
	if err := x.setProviderEnabled(ctx, entry.ID, false); err != nil {
		t.Fatal(err)
	}
	v = x.view()
	p = v.Providers[slices.IndexFunc(v.Providers, func(p providerData) bool { return p.ID == id })]
	if p.Error == "" {
		t.Error("no problem said with the entry's provider off")
	}
	if slices.ContainsFunc(v.Nodes, func(n nodeData) bool { return n.Provider == id }) {
		t.Error("a composite node that can't carry anything is on offer")
	}
	// prepareTunnel wants a provider that is on: the landing's link is one.
	cfg := config(t, x)
	pp, _ := cfg["proxy-providers"].(map[string]any)
	if _, ok := pp["p-"+id]; ok {
		t.Error("a composite node that can't carry anything is in the config")
	}
}

// Until its entry group's first test the core answers COMPATIBLE for it: the
// row names no entry then, rather than the core's stand-in.
func TestCompositeEntryNow(t *testing.T) {
	x := testBridge(t)
	entry := x.store.List()[0].ID
	id, err := x.addComposite(context.Background(), provider.Chain{EntryFrom: entry}, homeLink)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := x.store.Get(id)
	for now, want := range map[string]string{"COMPATIBLE": "", "REJECT": "", "": "", "东京 01" + core.NodeSep + entry: "东京 01"} {
		px := map[string]mihomo.Proxy{core.EntryGroup(id): {Now: now}}
		if got := x.chainOf(p, px).Now; got != want {
			t.Errorf("entry group at %q: now = %q, want %q", now, got, want)
		}
	}
}

// The form offers the plain providers that are on, with each node's kind,
// and never a composite node.
func TestSegments(t *testing.T) {
	x := testBridge(t)
	entry := x.store.List()[0].ID
	if _, err := x.addComposite(context.Background(), provider.Chain{EntryFrom: entry}, homeLink); err != nil {
		t.Fatal(err)
	}
	segs := x.segments()
	if len(segs) != 1 || segs[0].ID != entry {
		t.Fatalf("segments = %+v, want only %s", segs, entry)
	}
	if n := segs[0].Nodes; len(n) != 2 || n[0].Name != "东京 01" || n[0].Type != "ss" {
		t.Errorf("nodes = %+v", n)
	}
}

// A landing that is no single named link is refused, and nothing is added.
func TestCompositeRefusesBadLanding(t *testing.T) {
	x := testBridge(t)
	entry := x.store.List()[0].ID
	if _, err := x.addComposite(context.Background(), provider.Chain{EntryFrom: entry}, "not a link"); err == nil {
		t.Fatal("a landing that is no link was taken")
	}
	if n := len(x.store.List()); n != 1 {
		t.Errorf("%d providers after a refused composite node, want 1", n)
	}
}
