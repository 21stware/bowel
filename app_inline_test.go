package main

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/mihomo"
)

// inlineConfig keeps its nodes only in inline proxy-providers, as
// subscription converters write them, with an entry that only tells the
// traffic left.
const inlineConfig = `proxy-providers:
  main:
    type: inline
    payload:
      - {name: "剩余流量：1 GB", type: direct}
      - {name: I1, type: direct}
  more:
    type: inline
    payload:
      - {name: I2, type: direct}
proxy-groups:
  - {name: G, type: select, use: [main, more]}
rules:
  - MATCH,G
`

// A config whose nodes are all in its inline proxy-providers gives them to
// bowel's own routing as its Provider's nodes, and to its own routing,
// when that is in use, as before: never both at once.
func TestInlineProviderNodes(t *testing.T) {
	a, _ := routingApp(t, nil)
	v, err := a.addProvider(context.Background(), inlineConfig)
	if err != nil {
		t.Fatal(err)
	}
	// What the Provider's row lists: its nodes by the core's names.
	nodesOf := func() []string {
		t.Helper()
		a.mu.Lock()
		a.nodesSig = 0 // read the providers' lists again now
		a.mu.Unlock()
		a.refresh()
		a.mu.Lock()
		defer a.mu.Unlock()
		return slices.Sorted(slices.Values(a.provNodes[v.ID]))
	}
	if got, want := nodesOf(), []string{"I1" + core.NodeSep + v.ID, "I2" + core.NodeSep + v.ID}; !slices.Equal(got, want) {
		t.Fatalf("under bowel's routing: %q, want %q", got, want)
	}

	if err := a.setImportedRouting(v.ID); err != nil {
		t.Fatal(err)
	}
	// Its own providers go to the core as the config writes them.
	if got := nodesOf(); !slices.Contains(got, "I1") || !slices.Contains(got, "I2") {
		t.Fatalf("under its own routing: %q", got)
	}
	if got := coreProxies(t, a)["G"].All; !slices.Contains(got, "I1") || !slices.Contains(got, "I2") {
		t.Errorf("G = %v", got)
	}
	if err := a.coreCall(5*time.Second, func(ctx context.Context, c *mihomo.Client) error {
		pp, err := c.ProxyProviders(ctx)
		if _, twice := pp["p-"+v.ID]; twice {
			t.Error("its nodes are in the core twice")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}

	if err := a.setImportedRouting(""); err != nil {
		t.Fatal(err)
	}
	if got, want := nodesOf(), []string{"I1" + core.NodeSep + v.ID, "I2" + core.NodeSep + v.ID}; !slices.Equal(got, want) {
		t.Fatalf("back under bowel's routing: %q", got)
	}
}
