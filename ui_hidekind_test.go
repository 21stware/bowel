package main

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/provider"
)

// TestProtocolOutOfUseInTheTable: grouped by protocol, one out of use keeps
// its group, which says so and brings it back; its nodes say what they are
// and can't be brought back one by one. A filtered group stands for the
// nodes it shows, not the protocol.
func TestProtocolOutOfUseInTheTable(t *testing.T) {
	defer i18n.Set(i18n.Lang())
	i18n.Set("zh-CN")
	u := providersUIFixture(t)
	tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{})
	tt.Advance(time.Second)
	id := ui.Untrack(func() string { return u.snap.Get().Providers[0].ID })
	u.editSnap(func(s *Snapshot) {
		pv := &s.Providers[0]
		pv.HiddenTypes = []string{"http"}
		pv.HiddenByKind = []provider.KindNode{{Name: "网页 01", Kind: "http"}, {Name: "网页 02", Kind: "http"}}
		pv.Hidden = []string{"网页 02", "旧节点"} // one of them by its own name too
	})
	u.prov.group.Set("proto")
	tt.Frame()
	tt.Advance(time.Second)
	shot(t, tt, "providers-protocol-off")
	texts := tt.Texts()
	for _, want := range []string{"Http", "2 个 · 不使用", "网页 01", "网页 02", "旧节点"} {
		if !slices.Contains(texts, want) {
			t.Errorf("no %q in %q", want, texts)
		}
	}
	n := 0
	for _, s := range texts {
		if s == "网页 02" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("网页 02 is listed %d times", n)
	}
	if _, ok := tt.Find("整个 Http 协议都不使用。要恢复，按协议分组后勾上它"); !ok {
		t.Error("a node's tick does not say how to bring it back")
	}
	noUntracked(t, tt)

	pv := ui.Untrack(func() ProviderView { return u.providerView(id) })
	if pv.Off() != 3 {
		t.Errorf("%d out of use, want 3", pv.Off())
	}
	kinds := ui.Untrack(func() []provKind { return u.provKinds(pv) })
	i := slices.IndexFunc(kinds, func(k provKind) bool { return k.kind == "http" })
	if i < 0 || !kinds[i].off || kinds[i].n != 2 || !slices.ContainsFunc(kinds, func(k provKind) bool { return !k.off && k.n > 0 }) {
		t.Errorf("更多 has %+v", kinds)
	}
	// Nodes removed one by one, before a protocol could be: theirs is on
	// the list, still in use, so that it can be left out as a whole.
	pv.HiddenTypes, pv.HiddenByKind = nil, nil
	pv.HiddenByName = []provider.KindNode{{Name: "网页 02", Kind: "http"}}
	kinds = ui.Untrack(func() []provKind { return u.provKinds(pv) })
	if i := slices.IndexFunc(kinds, func(k provKind) bool { return k.kind == "http" }); i < 0 || kinds[i].off || kinds[i].n != 1 {
		t.Errorf("with its nodes removed by name, 更多 has %+v", kinds)
	}
	if ui.Untrack(u.provFiltered) {
		t.Error("nothing is filtered yet")
	}
	u.prov.q.Set("网页")
	if !ui.Untrack(u.provFiltered) {
		t.Error("a keyword is a filter")
	}
	u.prov.q.Set("")
}
