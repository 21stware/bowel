package provider

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/oboo/moho/internal/i18n"
)

// kindWords are the kinds of nodes a source can have, by the `type` a
// config gives them, with the names the core tells them by. The first are
// what Provider.HiddenTypes holds and what the core's exclude-type compares.
var kindWords = map[string]string{
	"ss": "Shadowsocks", "ssr": "ShadowsocksR", "snell": "Snell", "socks5": "Socks5", "http": "Http",
	"vmess": "Vmess", "vless": "Vless", "trojan": "Trojan", "hysteria": "Hysteria", "hysteria2": "Hysteria2",
	"wireguard": "WireGuard", "tuic": "Tuic", "ssh": "Ssh", "mieru": "Mieru", "anytls": "AnyTLS",
	"sudoku": "Sudoku", "masque": "Masque", "trusttunnel": "TrustTunnel", "shadowquic": "ShadowQuic",
	"openvpn": "OpenVPN", "tailscale": "Tailscale", "zerotier": "ZeroTier", "easytier": "EasyTier",
	"gost-relay": "GostRelay",
}

// KindWord is what the core calls nodes of `type` kind.
func KindWord(kind string) string {
	if w := kindWords[kind]; w != "" {
		return w
	}
	return kind
}

// KindOf is the `type` of the nodes the core calls word, "" for a word it
// is not known for.
func KindOf(word string) string {
	for k, w := range kindWords {
		if w == word {
			return k
		}
	}
	return ""
}

// linkKind is the `type` the core's converter gives a link of scheme.
func linkKind(scheme string) string {
	switch s := strings.ToLower(scheme); s {
	case "hy2", "hysteria2+realm", "hy2+realm":
		return "hysteria2"
	case "socks", "socks5h":
		return "socks5"
	case "https":
		return "http"
	case "mierus":
		return "mieru"
	default:
		return s
	}
}

// KindNode is a node of a source by its name in the content, with its
// `type`.
type KindNode struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// contentKinds are data's nodes in its order, without the entries that only
// carry information (IsInfo).
func contentKinds(data []byte) []KindNode {
	var out []KindNode
	if list, _ := clashProxies(data); len(list) > 0 {
		for _, p := range list {
			if n := str(p["name"]); n != "" && !IsInfo(n) {
				out = append(out, KindNode{n, strings.ToLower(str(p["type"]))})
			}
		}
		return out
	}
	for _, line := range linkLines(data) {
		if name, _, ok := parseLink(line); ok && !IsInfo(name) {
			scheme, _, _ := strings.Cut(line, "://")
			out = append(out, KindNode{name, linkKind(scheme)})
		}
	}
	return out
}

// ofKinds are data's nodes that leaving out kinds takes away, a name once.
// A name that a node of another kind has too stays: the core then uses that
// one.
func ofKinds(data []byte, kinds []string) []KindNode {
	if len(kinds) == 0 {
		return nil
	}
	all := contentKinds(data)
	seen := map[string]bool{}
	for _, n := range all {
		if !slices.Contains(kinds, n.Kind) {
			seen[n.Name] = true
		}
	}
	var out []KindNode
	for _, n := range all {
		if !seen[n.Name] {
			seen[n.Name] = true
			out = append(out, n)
		}
	}
	return out
}

// HideKind leaves out every node of `type` kind from provider id, those a
// later update brings too, or with hide false, brings them back; a node
// removed by its own name (Hide) stays removed. The list is replaced, never
// changed in place, as Hide's is.
func (s *Store) HideKind(id, kind string, hide bool) (Provider, error) {
	if kindWords[kind] == "" {
		return Provider{}, fmt.Errorf(i18n.T("不认识的协议：%s", "Unknown protocol: %s"), kind)
	}
	return s.update(id, func(p *Provider) {
		next := slices.DeleteFunc(slices.Clone(p.HiddenTypes), func(k string) bool { return k == kind })
		if hide {
			next = append(next, kind)
			slices.Sort(next)
		}
		if len(next) == 0 {
			next = nil
		}
		p.HiddenTypes = next
	})
}

// kindsSeen is what hiddenNodes answered for the store as it was at gen.
type kindsSeen struct {
	gen             uint64
	byKind, byNames []KindNode
}

// HiddenByKind are provider id's nodes that its HiddenTypes leave out, as
// its file has them now.
func (s *Store) HiddenByKind(id string) []KindNode { return s.hiddenNodes(id).byKind }

// HiddenByName are the nodes the user removed one by one (Hidden) that
// provider id's file has now, with their kinds.
func (s *Store) HiddenByName(id string) []KindNode { return s.hiddenNodes(id).byNames }

// hiddenNodes is asked at every refresh, so the file is read again only
// once something changed.
func (s *Store) hiddenNodes(id string) kindsSeen {
	p, ok := s.Get(id)
	if !ok || len(p.HiddenTypes) == 0 && len(p.Hidden) == 0 {
		return kindsSeen{}
	}
	s.mu.Lock()
	gen := s.gen
	seen, ok := s.kinds[id]
	s.mu.Unlock()
	if ok && seen.gen == gen {
		return seen
	}
	b, err := os.ReadFile(s.Path(id))
	if err != nil {
		return kindsSeen{}
	}
	seen = kindsSeen{gen: gen, byKind: ofKinds(b, p.HiddenTypes)}
	if len(p.Hidden) > 0 {
		names := map[string]bool{}
		for _, n := range p.Hidden {
			names[n] = true
		}
		for _, n := range contentKinds(b) {
			if names[n.Name] {
				delete(names, n.Name)
				seen.byNames = append(seen.byNames, n)
			}
		}
	}
	s.mu.Lock()
	next := maps.Clone(s.kinds)
	if next == nil {
		next = map[string]kindsSeen{}
	}
	next[id] = seen
	s.kinds = next
	s.mu.Unlock()
	return seen
}

// Out are the names of provider id's nodes that are out of use: those the
// user removed one by one (Hidden), then those of the kinds left out.
func (s *Store) Out(id string) []string {
	p, _ := s.Get(id)
	out := slices.Clone(p.Hidden)
	for _, n := range s.HiddenByKind(id) {
		if !slices.Contains(p.Hidden, n.Name) {
			out = append(out, n.Name)
		}
	}
	return out
}
