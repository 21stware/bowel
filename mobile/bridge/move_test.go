package bridge

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Providers move as on the desktop: to another's place, the ones between
// shifting by one, and their nodes listed in the new order everywhere.
func TestMoveProvider(t *testing.T) {
	x := testBridge(t)
	ctx := context.Background()
	for _, name := range []string{"second", "third"} {
		file := filepath.Join(x.dir, name+".yaml")
		body := strings.NewReplacer("东京 01", name+" 东京", "香港 02", name+" 香港").Replace(nodesYAML)
		if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := x.addFile(ctx, file); err != nil {
			t.Fatal(err)
		}
	}
	names := func() []string {
		var out []string
		for _, p := range x.view().Providers {
			out = append(out, p.Name)
		}
		return out
	}
	ids := map[string]string{}
	for _, p := range x.view().Providers {
		ids[p.Name] = p.ID
	}
	want := func(order ...string) {
		t.Helper()
		if got := names(); !slices.Equal(got, order) {
			t.Fatalf("providers %v, want %v", got, order)
		}
		// The nodes follow: the first of each provider's comes in its order.
		var firsts []string
		seen := map[string]bool{}
		for _, n := range x.view().Nodes {
			if !seen[n.Provider] {
				seen[n.Provider] = true
				firsts = append(firsts, n.Provider)
			}
		}
		var wantIDs []string
		for _, o := range order {
			wantIDs = append(wantIDs, ids[o])
		}
		if !slices.Equal(firsts, wantIDs) {
			t.Fatalf("nodes by provider %v, want %v", firsts, wantIDs)
		}
	}
	want("nodes", "second", "third")

	if err := x.moveProvider(ctx, ids["third"], ids["nodes"]); err != nil {
		t.Fatal(err)
	}
	want("third", "nodes", "second")
	if err := x.moveProvider(ctx, ids["third"], ids["second"]); err != nil {
		t.Fatal(err)
	}
	want("nodes", "second", "third")

	// Nothing to do: no error, no change.
	for _, c := range [][2]string{{ids["nodes"], ids["nodes"]}, {ids["nodes"], "nope"}, {"nope", ids["third"]}} {
		if err := x.moveProvider(ctx, c[0], c[1]); err != nil {
			t.Errorf("%s to the place of %s: %v", c[0], c[1], err)
		}
	}
	want("nodes", "second", "third")
}

// Rule sets move within their group, and the core tries them in the new
// order; a set does not take the place of a set in another group, nor of a
// service that is not a set.
func TestMoveRuleSet(t *testing.T) {
	x := testBridge(t)
	ctx := context.Background()
	g := newGroup(t, x, "国内 DNS")
	a, _, _ := importChinaDNS(t, x, g.ID)
	_, base := serve(t, strings.ReplaceAll(chinaDNS, "ChinaDNS", "Other"))
	b, err := x.importRuleSet(ctx, callArgs{Input: base + "/rule/Other.yaml", Route: g.ID})
	if err != nil {
		t.Fatal(err)
	}
	want := func(first, second string) {
		t.Helper()
		var sets []string
		for _, s := range group(t, x, "国内 DNS").Services {
			if s.Set != nil {
				sets = append(sets, s.ID)
			}
		}
		if !slices.Equal(sets, []string{first, second}) {
			t.Fatalf("sets %v, want %v", sets, []string{first, second})
		}
		_, rules := rulesOfConfig(t, x)
		at := func(id string) int {
			return slices.IndexFunc(rules, func(r string) bool { return strings.HasPrefix(r, "RULE-SET,rs-"+id+",") })
		}
		if i, j := at(first), at(second); i < 0 || j < 0 || i > j {
			t.Fatalf("rs-%s at %d, rs-%s at %d: the first should come first", first, i, second, j)
		}
	}
	want(a, b)
	if err := x.routeOp(ctx, callArgs{Op: "moveRuleSet", ID: b, To: a}); err != nil {
		t.Fatal(err)
	}
	want(b, a)
	if err := x.routeOp(ctx, callArgs{Op: "moveRuleSet", ID: b, To: a}); err != nil {
		t.Fatal(err)
	}
	want(a, b)

	other := newGroup(t, x, "别的")
	c, err := x.importRuleSet(ctx, callArgs{Input: base + "/rule/Third.yaml", Route: other.ID})
	if err != nil {
		t.Fatal(err)
	}
	for _, to := range []string{c, "nope", group(t, x, "国内 DNS").Services[0].ID} {
		if err := x.routeOp(ctx, callArgs{Op: "moveRuleSet", ID: a, To: to}); err != nil {
			t.Errorf("to the place of %s: %v", to, err)
		}
	}
	want(a, b)
}
