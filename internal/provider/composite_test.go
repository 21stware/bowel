package provider

import (
	"os"
	"slices"
	"strings"
	"testing"
)

const airNodes = "proxies:\n" +
	"  - {name: HK, type: ss, server: hk.example, port: 1, udp: true}\n" +
	"  - {name: JP, type: vmess, server: jp.example, port: 1}\n" +
	"  - {name: home, type: hysteria2, server: home.example, port: 1}\n"

func compositeStore(t *testing.T) (*Store, Provider) {
	t.Helper()
	s, _ := Open(t.TempDir())
	air, err := s.create(Provider{Kind: Subscription, Name: "服务商", Enabled: true}, []byte(airNodes))
	if err != nil {
		t.Fatal(err)
	}
	return s, air
}

// A landing pasted in as a link is the composite node's one node, named
// after it; its entry is the fastest of a provider unless one node is set.
func TestAddCompositeLink(t *testing.T) {
	s, air := compositeStore(t)
	p, err := s.AddComposite(Chain{EntryFrom: air.ID}, "ss://YWVzLTEyOC1nY206cA@1.2.3.4:8388#家宽")
	if err != nil {
		t.Fatal(err)
	}
	if p.Kind != Composite || p.Name != "家宽" || p.Chain.Landing != "家宽" || p.Chain.LandingFrom != "" {
		t.Fatalf("%+v %+v", p, p.Chain)
	}
	if got := s.Names(p.ID); !slices.Equal(got, []string{"家宽"}) {
		t.Errorf("names = %v", got)
	}
	if got := s.EntryNodes(p.ID); !slices.Equal(got, []string{"HK", "JP", "home"}) {
		t.Errorf("entry nodes = %v", got)
	}
	if got := s.Problem(p.ID); got != "" {
		t.Errorf("problem = %q", got)
	}
	for _, bad := range []string{"", "https://sub.example/x", "ss://YWVzLTEyOC1nY206cA@1.2.3.4:8388#a\nss://YWVzLTEyOC1nY206cA@1.2.3.4:8388#b", "ss://YWVzLTEyOC1nY206cA@1.2.3.4:8388"} {
		if _, err := s.AddComposite(Chain{EntryFrom: air.ID}, bad); err == nil {
			t.Errorf("took %q", bad)
		}
	}
}

// A landing taken from another provider is a copy of that provider's file
// that keeps up with it, narrowed to the one node; it is gone when the node
// is.
func TestCompositeFollowsLanding(t *testing.T) {
	s, air := compositeStore(t)
	home, _ := s.create(Provider{Kind: Link, Name: "home", Enabled: true}, []byte("trojan://p@old.example:443#家"))
	p, err := s.AddComposite(Chain{Landing: "家", LandingFrom: home.ID, EntryFrom: air.ID, Entry: "HK"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := s.EntryNodes(p.ID); !slices.Equal(got, []string{"HK"}) {
		t.Errorf("fixed entry = %v", got)
	}
	os.WriteFile(s.Path(home.ID), []byte("trojan://p@new.example:443#家"), 0o600)
	if changed, err := s.SyncLanding(p.ID); !changed || err != nil {
		t.Fatalf("sync: %v %v", changed, err)
	}
	if got := s.Servers(p.ID); got["家"] != "new.example" {
		t.Errorf("servers after sync = %v", got)
	}
	if changed, _ := s.SyncLanding(p.ID); changed {
		t.Error("synced again with nothing new")
	}
	os.WriteFile(s.Path(home.ID), []byte("trojan://p@new.example:443#别的"), 0o600)
	if got := s.Problem(p.ID); !strings.Contains(got, "家") {
		t.Errorf("a renamed landing: %q", got)
	}
	s.SetEnabled(air.ID, false)
	os.WriteFile(s.Path(home.ID), []byte("trojan://p@new.example:443#家"), 0o600)
	if got := s.Problem(p.ID); !strings.Contains(got, "服务商") {
		t.Errorf("an entry turned off: %q", got)
	}
	s.SetEnabled(air.ID, true)
	s.Delete(home.ID)
	if got := s.Problem(p.ID); got == "" {
		t.Error("a deleted landing is no problem")
	}
	if got := s.Composites(air.ID); len(got) != 1 || got[0].ID != p.ID {
		t.Errorf("composites of the entry = %v", got)
	}
}

// A landing that goes by UDP alone takes only entries that carry UDP; with
// none, the composite node says so.
func TestCompositeUDPLanding(t *testing.T) {
	s, air := compositeStore(t)
	p, err := s.AddComposite(Chain{EntryFrom: air.ID}, "hysteria2://pw@5.6.7.8:443#vps")
	if err != nil {
		t.Fatal(err)
	}
	if got := s.EntryNodes(p.ID); !slices.Equal(got, []string{"HK", "home"}) {
		t.Errorf("entry nodes = %v", got)
	}
	tcp, _ := s.create(Provider{Kind: Link, Name: "tcp", Enabled: true}, []byte("proxies:\n  - {name: a, type: vmess, server: a.example, port: 1}\n"))
	if _, err := s.SetChain(p.ID, Chain{EntryFrom: tcp.ID}, ""); err != nil {
		t.Fatal(err)
	}
	if got := s.Problem(p.ID); !strings.Contains(got, "UDP") {
		t.Errorf("problem = %q", got)
	}
	if got, _ := s.Get(p.ID); got.Chain.Landing != "vps" {
		t.Errorf("the link did not stay: %+v", got.Chain)
	}
}

// A segment is a plain node: never a composite node, never the landing
// itself; and the landing is left out of its own fastest entry.
func TestCompositeSegmentsArePlain(t *testing.T) {
	s, air := compositeStore(t)
	p, _ := s.AddComposite(Chain{EntryFrom: air.ID}, "ss://YWVzLTEyOC1nY206cA@1.2.3.4:8388#家宽")
	if _, err := s.AddComposite(Chain{EntryFrom: p.ID}, "ss://YWVzLTEyOC1nY206cA@1.2.3.4:8388#x"); err == nil {
		t.Error("a composite node as an entry")
	}
	if _, err := s.AddComposite(Chain{Landing: "家宽", LandingFrom: p.ID, EntryFrom: air.ID}, ""); err == nil {
		t.Error("a composite node as a landing")
	}
	if _, err := s.AddComposite(Chain{Landing: "HK", LandingFrom: air.ID, EntryFrom: air.ID, Entry: "HK"}, ""); err == nil {
		t.Error("a node as its own entry")
	}
	q, err := s.AddComposite(Chain{Landing: "JP", LandingFrom: air.ID, EntryFrom: air.ID}, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := s.EntryNodes(q.ID); slices.Contains(got, "JP") {
		t.Errorf("the landing is among its own entries: %v", got)
	}
}
