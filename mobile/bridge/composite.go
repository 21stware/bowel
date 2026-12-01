package bridge

// Composite nodes (#152) on the phone: made and changed here as on the
// desktop (app_composite.go), from the same store, so a backup carries them
// from one to the other. config() gives each its entry group.

import (
	"context"
	"fmt"
	"time"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/geo"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/mihomo"
	"github.com/oboo/moho/internal/provider"
)

// chainOf is composite node p's segments for its row, with the entry the
// core goes out through now when px has it.
func (x *bridge) chainOf(p provider.Provider, px map[string]mihomo.Proxy) *chainData {
	ch := p.Chain
	_, kind := x.store.Landing(p.ID)
	entry, _ := x.store.Get(ch.EntryFrom)
	d := &chainData{Landing: ch.Landing, LandingFrom: ch.LandingFrom, LandingKind: kind, EntryFrom: ch.EntryFrom, EntryName: entry.Name, Entry: ch.Entry}
	if now := px[core.EntryGroup(p.ID)].Now; isNode(now) {
		d.Now = geo.Visible(display(now))
	}
	return d
}

// isNode is whether a group's now is a node, not one of the core's own
// stand-ins: REJECT for an entry with no node, COMPATIBLE for a group whose
// provider hasn't come in yet, as a new composite node's entry is until its
// first test.
func isNode(now string) bool {
	return now != "" && now != "REJECT" && now != "COMPATIBLE"
}

// segmentData is a provider a composite node can take its entry or landing
// from, with its nodes.
type segmentData struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Subscription bool          `json:"subscription"`
	Nodes        []segmentNode `json:"nodes"`
}

// segmentNode is one node of a segmentData: its name in its provider's file,
// which a chain names it by, and what people read.
type segmentNode struct {
	Name    string `json:"name"`
	Display string `json:"display"`
	Type    string `json:"type"`
	UDP     bool   `json:"udp"`
}

// segments are the providers a composite node's form offers, as the
// desktop's (UI.chainSegments): plain ones that are on and have nodes.
func (x *bridge) segments() []segmentData {
	out := []segmentData{}
	for _, p := range x.store.List() {
		if p.Chain != nil || !p.Enabled {
			continue
		}
		names := x.store.Names(p.ID)
		if len(names) == 0 {
			continue
		}
		kinds := x.store.Kinds(p.ID)
		s := segmentData{ID: p.ID, Name: p.Name, Subscription: p.Kind == provider.Subscription, Nodes: make([]segmentNode, 0, len(names))}
		for _, n := range names {
			show := geo.Visible(n)
			if len(names) == 1 && p.Kind == provider.Link {
				show = geo.Visible(p.Name) // as its node row calls it
			}
			k := kinds[n]
			s.Nodes = append(s.Nodes, segmentNode{Name: n, Display: show, Type: k.Type, UDP: k.UDP})
		}
		out = append(out, s)
	}
	return out
}

// addComposite makes a composite node of ch; link is its landing when ch
// takes none from a provider. A config the core refuses takes it away again.
func (x *bridge) addComposite(ctx context.Context, ch provider.Chain, link string) (string, error) {
	p, err := x.store.AddComposite(ch, link)
	if err != nil {
		return "", err
	}
	if err := x.applyConfig(ctx); err != nil {
		_ = x.store.Delete(p.ID)
		_ = x.applyConfig(ctx)
		return "", fmt.Errorf(i18n.T("没有添加：加上这个 Provider 后，内核不接受新的配置。%w", "Not added: with this Provider, the core refuses the new config. %w"), err)
	}
	go x.checkSoon(p.ID)
	return p.ID, nil
}

// editComposite changes what composite node id is made of; link as in
// addComposite, "" keeping a link it has. A config the core refuses puts the
// chain it had back.
func (x *bridge) editComposite(ctx context.Context, id string, ch provider.Chain, link string) error {
	before, ok := x.store.Get(id)
	if !ok || before.Chain == nil {
		return fmt.Errorf(i18n.T("没有这个复合节点: %s", "No such composite node: %s"), id)
	}
	old, _ := x.store.Content(id)
	if _, err := x.store.SetChain(id, ch, link); err != nil {
		return err
	}
	if err := x.applyConfig(ctx); err != nil {
		if before.Chain.LandingFrom != "" {
			_, _ = x.store.SetChain(id, *before.Chain, "")
		} else {
			_, _ = x.store.SetChain(id, *before.Chain, string(old))
		}
		_ = x.applyConfig(ctx)
		return fmt.Errorf(i18n.T("没有改：内核不接受改过的配置。%w", "Not changed: the core refuses the changed config. %w"), err)
	}
	go x.checkSoon(id)
	return nil
}

// checkSoon tests provider id's nodes, as the desktop does after adding
// one, so its row has a delay to show. Nothing while the core is stopped.
func (x *bridge) checkSoon(id string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	_ = x.testProvider(ctx, id)
}
