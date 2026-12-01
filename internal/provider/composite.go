package provider

// A composite node is one node reached through another (#152): its landing,
// a node pasted in as a link or one of another provider's, dials out
// through its entry, one node of a provider or the fastest of it. It is a
// provider of its own with one node, so that it is a node like any other:
// selected, scoped into route groups, tested.
//
// Its file is its own: the link pasted in, or a copy of the landing's
// provider's file that SyncLanding keeps up with it, so that a password or
// port the subscription changes is the composite node's too. The core
// takes the landing out of it by name (core.ProviderRef.Only).
//
// A segment is always a plain node: neither the entry nor the landing is
// ever a composite node, so a chain can't lead back to itself.

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/robustio"
)

// Chain is what a composite node is made of.
type Chain struct {
	// Landing is the landing node's name as its file has it.
	Landing string `json:"landing"`
	// LandingFrom is the provider the landing node is one of, "" for a
	// link pasted in for it.
	LandingFrom string `json:"landingFrom,omitempty"`
	// EntryFrom is the provider whose node is the entry.
	EntryFrom string `json:"entryFrom"`
	// Entry is the entry node's name as EntryFrom's file has it, "" for
	// the fastest of EntryFrom's nodes.
	Entry string `json:"entry,omitempty"`
}

// udpTypes are the kinds of node that carry everything over UDP: their
// entry has to carry UDP, or nothing gets through at all.
var udpTypes = []string{"hysteria", "hysteria2", "hy2", "tuic", "wireguard", "wg"}

// node is what composite nodes need to know of a node.
type node struct {
	Type string
	UDP  bool // it says it carries UDP
}

// parseNodes reads each node's type and whether it carries UDP, as the
// core would: a Clash node carries UDP when it says so (or is of a kind
// that is all UDP), a link when its kind can (the core's converter turns
// UDP on for every link it reads but http).
func parseNodes(data []byte) map[string]node {
	out := map[string]node{}
	if list, _ := clashProxies(data); len(list) > 0 {
		for _, p := range list {
			t := strings.ToLower(str(p["type"]))
			out[str(p["name"])] = node{Type: t, UDP: p["udp"] == true || slices.Contains(udpTypes, t)}
		}
		return out
	}
	text := strings.TrimSpace(string(data))
	if !strings.Contains(text, "://") {
		if b := decodeB64(text); b != nil {
			text = string(b)
		}
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		name, _, ok := parseLink(line)
		if !ok {
			continue
		}
		scheme, _, _ := strings.Cut(line, "://")
		t := strings.ToLower(scheme)
		out[name] = node{Type: t, UDP: t != "http" && t != "https"}
	}
	return out
}

// NodeKind is a node's kind ("ss", "hysteria2", …) and whether it carries
// UDP, as composite nodes read them.
type NodeKind struct {
	Type string `json:"type"`
	UDP  bool   `json:"udp"`
}

// Kinds are provider id's nodes' kinds by their names in its file: what a
// composite node's form shows before the core has read them.
func (s *Store) Kinds(id string) map[string]NodeKind {
	b, _ := os.ReadFile(s.Path(id))
	out := map[string]NodeKind{}
	for name, n := range parseNodes(b) {
		out[name] = NodeKind{Type: n.Type, UDP: n.UDP}
	}
	return out
}

// AllUDP says whether a node of this kind carries everything over UDP.
func AllUDP(kind string) bool { return slices.Contains(udpTypes, strings.ToLower(kind)) }

// segmentOf is provider id when it can give a composite node a segment:
// there, and not a composite node itself.
func (s *Store) segmentOf(id string) (Provider, error) {
	p, ok := s.Get(id)
	switch {
	case !ok:
		return p, fmt.Errorf(i18n.T("没有这个 Provider: %s", "No such Provider: %s"), id)
	case p.Kind == Composite:
		return p, errors.New(i18n.T("复合节点不能再当另一个复合节点的入口或落地", "A composite node can't be the entry or landing of another"))
	}
	return p, nil
}

// checkChain checks ch, its landing aside from a link: the providers are
// there and plain, and the nodes it names are among theirs.
func (s *Store) checkChain(ch Chain) error {
	if _, err := s.segmentOf(ch.EntryFrom); err != nil {
		return err
	}
	if ch.Entry != "" && !slices.Contains(s.Names(ch.EntryFrom), ch.Entry) {
		return fmt.Errorf(i18n.T("入口节点「%s」不在这个 Provider 里", "The entry node %s isn't in this Provider"), ch.Entry)
	}
	if ch.LandingFrom == "" {
		return nil
	}
	if _, err := s.segmentOf(ch.LandingFrom); err != nil {
		return err
	}
	if !slices.Contains(s.Names(ch.LandingFrom), ch.Landing) {
		return fmt.Errorf(i18n.T("落地节点「%s」不在这个 Provider 里", "The landing node %s isn't in this Provider"), ch.Landing)
	}
	if ch.LandingFrom == ch.EntryFrom && ch.Entry == ch.Landing {
		return errors.New(i18n.T("入口和落地不能是同一个节点", "The entry and the landing can't be the same node"))
	}
	return nil
}

// landingData is what a composite node's file is to hold for ch, link
// being the landing pasted in when ch has no LandingFrom. It fills in
// ch.Landing for a link.
func (s *Store) landingData(ch *Chain, link string) ([]byte, error) {
	if ch.LandingFrom != "" {
		return os.ReadFile(s.Path(ch.LandingFrom))
	}
	t := strings.TrimSpace(link)
	if k, err := Detect(t); err != nil {
		return nil, err
	} else if k != Link {
		return nil, errors.New(i18n.T("落地要粘贴一条节点链接", "Paste one node link for the landing"))
	}
	names := parseNames([]byte(t))
	switch {
	case len(names) == 0:
		return nil, errors.New(i18n.T("读不出这条链接里的节点", "No node can be read from this link"))
	case len(names) > 1:
		return nil, errors.New(i18n.T("落地只能是一个节点：请只粘贴一条链接", "The landing is one node: paste just one link"))
	case names[0] == "":
		return nil, errors.New(i18n.T("这条链接没有名字（# 后面的部分），给它起个名字再粘贴", "This link has no name (the part after #): give it one and paste it again"))
	}
	ch.Landing = names[0]
	return []byte(t), nil
}

// AddComposite makes a composite node of ch; link is its landing when ch
// has no LandingFrom. It is named after the landing.
func (s *Store) AddComposite(ch Chain, link string) (Provider, error) {
	data, err := s.landingData(&ch, link)
	if err != nil {
		return Provider{}, err
	}
	if err := s.checkChain(ch); err != nil {
		return Provider{}, err
	}
	return s.create(Provider{Kind: Composite, Name: s.unusedName(ch.Landing), Enabled: true, Chain: &ch}, data)
}

// SetChain changes what composite node id is made of; link as in
// AddComposite. Its name stays.
func (s *Store) SetChain(id string, ch Chain, link string) (Provider, error) {
	p, ok := s.Get(id)
	if !ok || p.Kind != Composite {
		return p, fmt.Errorf(i18n.T("没有这个复合节点: %s", "No such composite node: %s"), id)
	}
	if ch.LandingFrom == "" && strings.TrimSpace(link) == "" && p.Chain != nil && p.Chain.LandingFrom == "" {
		// The link it has stays.
		b, err := os.ReadFile(s.Path(id))
		if err != nil {
			return p, err
		}
		link = string(b)
	}
	data, err := s.landingData(&ch, link)
	if err != nil {
		return p, err
	}
	if err := s.checkChain(ch); err != nil {
		return p, err
	}
	if err := s.writeFile(id, data); err != nil {
		return p, err
	}
	return s.update(id, func(p *Provider) { p.Chain, p.UpdatedAt = &ch, time.Now() })
}

// writeFile replaces provider id's file whole: the core may be reading it.
func (s *Store) writeFile(id string, data []byte) error {
	tmp := s.Path(id) + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return robustio.Rename(tmp, s.Path(id))
}

// SyncLanding brings composite node id's copy of its landing's provider up
// to date, and says whether it changed. A link pasted in has nothing to
// keep up with, and nor has a landing whose provider is gone.
func (s *Store) SyncLanding(id string) (bool, error) {
	p, ok := s.Get(id)
	if !ok || p.Chain == nil || p.Chain.LandingFrom == "" {
		return false, nil
	}
	src, err := os.ReadFile(s.Path(p.Chain.LandingFrom))
	if err != nil {
		return false, nil
	}
	if cur, err := os.ReadFile(s.Path(id)); err == nil && bytes.Equal(cur, src) {
		return false, nil
	}
	return true, s.writeFile(id, src)
}

// Landing is composite node id's landing node: its name, and its kind
// ("ss", "hysteria2", …) where that can be read.
func (s *Store) Landing(id string) (name, kind string) {
	p, ok := s.Get(id)
	if !ok || p.Chain == nil {
		return "", ""
	}
	b, _ := os.ReadFile(s.Path(id))
	return p.Chain.Landing, parseNodes(b)[p.Chain.Landing].Type
}

// EntryNodes are the nodes composite node id's entry may be, by their names
// in the entry's provider: the one node of a fixed entry, or for the
// fastest, all of the provider's but the landing itself. A landing that is
// all UDP takes only the nodes that say they carry UDP: through any other,
// nothing would get through. A node the provider no longer has is none.
func (s *Store) EntryNodes(id string) []string {
	p, ok := s.Get(id)
	if !ok || p.Chain == nil {
		return nil
	}
	ch := *p.Chain
	names := s.Names(ch.EntryFrom)
	if ch.Entry != "" {
		if slices.Contains(names, ch.Entry) {
			return []string{ch.Entry}
		}
		return nil
	}
	_, kind := s.Landing(id)
	b, _ := os.ReadFile(s.Path(ch.EntryFrom))
	nodes := parseNodes(b)
	var out []string
	for _, n := range names {
		if ch.EntryFrom == ch.LandingFrom && n == ch.Landing {
			continue
		}
		if AllUDP(kind) && !nodes[n].UDP {
			continue
		}
		out = append(out, n)
	}
	return out
}

// Problem says why composite node id can't carry anything, "" when it
// can: a segment gone, off, or with nothing left to be.
func (s *Store) Problem(id string) string {
	p, ok := s.Get(id)
	if !ok || p.Chain == nil {
		return ""
	}
	ch := *p.Chain
	if ch.LandingFrom != "" {
		lp, ok := s.Get(ch.LandingFrom)
		switch {
		case !ok:
			return i18n.T("落地节点所在的 Provider 已删除", "The landing node's Provider was deleted")
		case !lp.Enabled:
			return fmt.Sprintf(i18n.T("落地节点所在的「%s」已停用", "%s, which has the landing node, is turned off"), lp.Name)
		case !slices.Contains(s.Names(ch.LandingFrom), ch.Landing):
			return fmt.Sprintf(i18n.T("落地节点「%s」已不在「%s」里", "The landing node %s is no longer in %s"), ch.Landing, lp.Name)
		}
	}
	ep, ok := s.Get(ch.EntryFrom)
	switch {
	case !ok:
		return i18n.T("入口所在的 Provider 已删除", "The entry's Provider was deleted")
	case !ep.Enabled:
		return fmt.Sprintf(i18n.T("入口所在的「%s」已停用", "%s, which has the entry, is turned off"), ep.Name)
	case !s.OwnNodes(ch.EntryFrom):
		return fmt.Sprintf(i18n.T("「%s」的节点都来自它自己的订阅，不能当入口", "%s's nodes all come from its own subscriptions: they can't be an entry"), ep.Name)
	}
	if len(s.EntryNodes(id)) > 0 {
		return ""
	}
	if ch.Entry != "" {
		return fmt.Sprintf(i18n.T("入口节点「%s」已不在「%s」里", "The entry node %s is no longer in %s"), ch.Entry, ep.Name)
	}
	if _, kind := s.Landing(id); AllUDP(kind) && len(s.Names(ch.EntryFrom)) > 0 {
		return fmt.Sprintf(i18n.T("「%s」里没有支持 UDP 的节点，而 %s 落地只走 UDP", "%s has no node that carries UDP, and a %s landing goes by UDP alone"), ep.Name, kind)
	}
	return fmt.Sprintf(i18n.T("「%s」里没有节点可以当入口", "%s has no node to be the entry"), ep.Name)
}

// Composites are the composite nodes whose entry or landing is a node of
// provider id.
func (s *Store) Composites(id string) []Provider {
	var out []Provider
	for _, p := range s.List() {
		if p.Chain != nil && (p.Chain.EntryFrom == id || p.Chain.LandingFrom == id) {
			out = append(out, p)
		}
	}
	return out
}
