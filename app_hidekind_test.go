package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/mihomo"
	"github.com/oboo/moho/internal/provider"
)

// TestHiddenProtocolOnCore is issue 717 on a real core: a protocol taken out
// of use is gone from the core, the groups and the lists, a node of it that
// an update brings never gets in, and the core's names for the protocols
// are the ones provider.KindOf knows.
func TestHiddenProtocolOnCore(t *testing.T) {
	a, _ := routingApp(t, nil)
	body := "proxies:\n  - {name: web-1, type: http, server: 127.0.0.1, port: 9}\n  - {name: ss-1, type: ss, server: 127.0.0.1, port: 9, cipher: aes-128-gcm, password: p}\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, body) }))
	defer srv.Close()
	if _, err := a.addProvider(context.Background(), srv.URL+"/two"); err != nil {
		t.Fatal(err)
	}
	a.refresh()
	i := slices.IndexFunc(a.snapshot().Nodes, func(n NodeView) bool { return n.Display == "web-1" })
	if i < 0 {
		t.Fatal("the source's nodes are not there")
	}
	web := a.snapshot().Nodes[i]
	id := web.Provider
	if provider.KindOf(web.Type) != "http" {
		t.Fatalf("the core calls it %q", web.Type)
	}
	names := func() (core, page []string) {
		if err := a.coreCall(5*time.Second, func(ctx context.Context, c *mihomo.Client) error {
			p, err := c.ProxyProvider(ctx, "p-"+id)
			for _, n := range p.Proxies {
				core = append(core, display(n.Name))
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		for _, n := range a.snapshot().Nodes {
			if n.Provider == id {
				page = append(page, n.Display)
			}
		}
		slices.Sort(core)
		slices.Sort(page)
		return
	}
	n, _, err := a.hideKind(id, "http", true)
	if err != nil || n != 1 {
		t.Fatalf("%d nodes, %v", n, err)
	}
	a.refresh()
	if inCore, page := names(); !slices.Equal(inCore, []string{"ss-1"}) || !slices.Equal(page, []string{"ss-1"}) {
		t.Errorf("out of use: the core has %q, the page %q", inCore, page)
	}

	body = strings.ReplaceAll(body, "web-1", "web-2")
	if _, err := a.providers.Update(context.Background(), srv.Client(), id); err != nil {
		t.Fatal(err)
	}
	if err := a.applyConfig(); err != nil {
		t.Fatal(err)
	}
	a.refresh()
	if inCore, page := names(); !slices.Equal(inCore, []string{"ss-1"}) || !slices.Equal(page, []string{"ss-1"}) {
		t.Errorf("after an update: the core has %q, the page %q", inCore, page)
	}
	pv := a.providerView(mustProvider(t, a, id))
	if !slices.Equal(pv.HiddenTypes, []string{"http"}) || pv.Off() != 1 || pv.HiddenByKind[0].Name != "web-2" {
		t.Errorf("the source's page: %+v", pv)
	}

	if _, _, err := a.hideKind(id, "http", false); err != nil {
		t.Fatal(err)
	}
	a.refresh()
	if inCore, _ := names(); !slices.Equal(inCore, []string{"ss-1", "web-2"}) {
		t.Errorf("back in use: the core has %q", inCore)
	}
}

// TestInlineSourceAllOutOfUse: the core refuses a config whose inline
// provider comes out empty, so a source with every protocol out of use is
// left out of it rather than taking the core down.
func TestInlineSourceAllOutOfUse(t *testing.T) {
	a, _ := routingApp(t, nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "proxy-providers:\n  in:\n    type: inline\n    payload:\n      - {name: web-1, type: http, server: 127.0.0.1, port: 9}\nproxies:\n  - {name: web-0, type: http, server: 127.0.0.1, port: 9}\n")
	}))
	defer srv.Close()
	v, err := a.addProvider(context.Background(), srv.URL+"/inline")
	if err != nil {
		t.Fatal(err)
	}
	if len(a.providers.Payload(v.ID)) != 2 {
		t.Fatal("not an inline source")
	}
	if _, _, err := a.hideKind(v.ID, "http", true); err != nil {
		t.Fatalf("the config is refused: %v", err)
	}
	if st := a.core.Status(); st.State != core.Running {
		t.Errorf("the core is %+v", st)
	}
}
