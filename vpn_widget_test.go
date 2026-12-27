package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

func widgetSnap() Snapshot {
	s := Snapshot{Mode: "rule", Settings: settings.Defaults.Clone()}
	s.Nodes = []NodeView{{Name: "p/hk", Display: "香港 01"}, {Name: "p/us", Display: "美国 02"}}
	s.Nodes[1].Where.Place = &Place{Flag: "🇺🇸"}
	for _, r := range []RouteView{
		{ID: "ai", Name: "AI 服务", Node: "p/us", Policy: routes.Policy{Mode: routes.ModeFixed, Fixed: "p/us"}},
		{ID: "media", Name: "流媒体", Node: "p/hk", Policy: routes.Policy{Mode: routes.ModeAuto}},
		{ID: "dev", Name: "开发", Node: "p/hk", Policy: routes.Policy{Follow: true}},
		{ID: routes.Reject, Name: "拦截", Direct: true, Reject: true},
		{ID: routes.Default, Name: "其他流量", Node: "p/hk", Policy: routes.Policy{Mode: routes.ModeOrder, Order: []string{"p/hk", "p/us"}}},
	} {
		s.Routes = append(s.Routes, r)
	}
	return s
}

// The widgets show the exits the user chose, which stay true with the app
// gone: a node only where it is the choice, for the core changes the others.
func TestWidgetShowsWhatWasChosen(t *testing.T) {
	i18n.Set("zh")
	t.Cleanup(func() { i18n.Set("zh") })
	s := widgetSnap()
	w := widgetOf(s)
	if w.Title != "其他流量" || w.Exit != (widgetExit{Name: "顺序备用"}) || w.Mode != "规则" || w.Lang != "zh-Hans" {
		t.Errorf("the default route: %+v", w)
	}
	exits := map[string]widgetExit{}
	for _, g := range w.Groups {
		exits[g.Name] = g.Exit
	}
	if exits["AI 服务"] != (widgetExit{"美国 02", "US"}) || exits["流媒体"].Name != "自动最快" || exits["开发"].Name != "顺序备用" {
		t.Errorf("the groups: %v", exits)
	}
	if _, ok := exits["拦截"]; ok {
		t.Error("拦截 has no exit to show")
	}

	// The core moves 自动最快 to another node: nothing to tell the widgets.
	s.Routes[1].Node = "p/us"
	if !slices.Equal(widgetOf(s).Groups, w.Groups) {
		t.Error("a node the core picked by itself is in the widgets' state")
	}

	// The group the home shows is the widgets' too.
	s.Settings.HeroRoute = "ai"
	if w := widgetOf(s); w.Title != "AI 服务" || w.Exit.Name != "美国 02" || slices.ContainsFunc(w.Groups, func(g widgetGroup) bool { return g.Name == "AI 服务" }) {
		t.Errorf("AI on the home: %+v", w)
	}

	s.Mode = "global"
	if w := widgetOf(s); w.Title != "其他流量" || len(w.Groups) > 0 {
		t.Errorf("global: %+v", w)
	}
	s.Mode = "direct"
	if w := widgetOf(s); w.Exit.Name != "直接连接" || w.Mode != "直连" {
		t.Errorf("direct: %+v", w)
	}
	s.Mode, s.Nodes = "rule", nil
	if w := widgetOf(s); w.Exit.Name != "还没有节点" || len(w.Groups) > 0 {
		t.Errorf("no nodes: %+v", w)
	}
}

// The widgets draw in the skin and the theme color the user has: what they
// are given changes with either, and reads on the skin's own paper.
func TestWidgetWearsTheSkin(t *testing.T) {
	s := widgetSnap()
	was := widgetOf(s)
	if was.Light.Accent != "#7a9e00" || was.Dark.Accent != "#ddfb4c" || was.Light.Paper == was.Dark.Paper {
		t.Errorf("纸墨: %+v, %+v", was.Light, was.Dark)
	}
	if g := was.Groups[0]; g.Light != "#7a4de0" || g.Dark != "#9a74ff" {
		t.Errorf("the color of %s: %s, %s", g.Name, g.Light, g.Dark)
	}
	s.Settings.Accent = "#FF5FA2"
	if w := widgetOf(s); w.Light.Accent != "#e54888" || w.Light.Paper != was.Light.Paper {
		t.Errorf("another theme color: %+v", w.Light)
	}

	for _, id := range formerSkins {
		skinPick(&s.Settings, id)
		w := widgetOf(s)
		if w.Dark == was.Dark || w.Light == was.Light {
			t.Errorf("%s: the widgets did not change", id)
		}
		if one := skinByID(id).fixed() != ""; one != (w.Light == w.Dark) {
			t.Errorf("%s: one look %v, but %+v and %+v", id, one, w.Light, w.Dark)
		}
		for _, l := range []widgetLook{w.Light, w.Dark} {
			on := func(a, b string) float64 { return contrast(style.Hex(a), style.Hex(b)) }
			if on(l.Ink, l.Paper) < 4.5 || on(l.Mute, l.Paper) < 4.5 || on(l.Knob, l.Accent) < 1.3 || on("#ffffff", l.Off) < 1.6 {
				t.Errorf("%s does not read: %+v", id, l)
			}
		}
	}
}

// What Swift decodes is what Go writes, in the languages the widgets have.
func TestWidgetStateIsWhatSwiftReads(t *testing.T) {
	src, err := os.ReadFile("mobile/ios/Widget/Takeover.swift")
	if err != nil {
		t.Fatal(err)
	}
	shown, _, _ := strings.Cut(string(src), "static func saved()")
	has := func(v any) {
		b, _ := json.Marshal(v)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		for k := range m {
			if !regexp.MustCompile(`let [^:]*\b` + k + `\b[^:]*:`).MatchString(shown) {
				t.Errorf("Shown in Takeover.swift has no %s", k)
			}
		}
	}
	has(widgetState{Groups: []widgetGroup{{}}})
	has(widgetGroup{})
	has(widgetExit{Flag: "HK"})
	has(widgetLook{})
	var keys []string
	for _, l := range []string{"en", "zh", "zh-Hant", "ja"} {
		b, err := os.ReadFile(filepath.Join("mobile/ios/Widget", widgetLang(l)+".lproj", "Localizable.strings"))
		if err != nil {
			t.Fatal(err)
		}
		var ks []string
		for _, x := range regexp.MustCompile(`(?m)^"(.+?)" = ".+";$`).FindAllStringSubmatch(string(b), -1) {
			ks = append(ks, x[1])
		}
		if keys == nil {
			keys = ks
		}
		if len(ks) == 0 || !slices.Equal(ks, keys) {
			t.Errorf("%s: has not the words the English has", l)
		}
	}
}

// The config left for a start from outside has the VPN in it, which the one
// made with takeover off has not, and its name is the tunnel's word for it.
func TestReadyConfig(t *testing.T) {
	s := settings.Defaults.Clone()
	s.Paused, s.SystemProxy = true, true
	if on := readySettings(s); on.Paused || !on.Tun || on.SystemProxy {
		t.Errorf("ready: paused %v, tun %v, system proxy %v", on.Paused, on.Tun, on.SystemProxy)
	}
	if !s.Paused || s.Tun {
		t.Error("the settings themselves changed")
	}
	if core.TunKey(vpnConfig(t, true, nil)) == "" || core.TunKey(vpnConfig(t, false, nil)) != "" {
		t.Error("only a config made with takeover on has a TUN")
	}
	for file, names := range map[string][]string{
		"mobile/bridge/tunnel/tunnel.go":                          {`"` + readyConfig + `"`},
		"mobile/ios/PacketTunnel/PacketTunnelProvider.swift":      {`"` + stoppedFile + `"`, `"` + failedFile + `"`},
		"internal/iosvpn/swift/Sources/Iosvpn/TunnelSwitch.swift": {`"core/` + failedFile + `"`},
	} {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			if !strings.Contains(string(b), name) {
				t.Errorf("%s does not name %s", file, name)
			}
		}
	}
}

// A tunnel started from outside is on a descriptor of its own, which the
// config that takes it over must name: with another the core closes its
// device.
func TestWithTunFD(t *testing.T) {
	cfg := vpnConfig(t, true, nil)
	moved, changed := withTunFD(cfg, 41)
	if !changed || !strings.Contains(string(moved), "file-descriptor: 41") {
		t.Fatalf("changed %v:\n%s", changed, moved)
	}
	if tunKeyAnyFD(moved) != tunKeyAnyFD(cfg) {
		t.Error("more of the TUN changed than its descriptor")
	}
	if again, changed := withTunFD(moved, 41); changed || !bytes.Equal(again, moved) {
		t.Error("changed a config on the right descriptor")
	}
	if _, changed := withTunFD(vpnConfig(t, false, nil), 41); changed {
		t.Error("gave a config without a TUN a descriptor")
	}
}

func TestVPNWhileGone(t *testing.T) {
	for _, c := range []struct {
		name, status      string
		stopped, takeover bool
		want              string
	}{
		{"turned on in Control Center", "on", false, false, "on"},
		{"turned on just now", "connecting", false, false, "on"},
		{"on all along", "on", false, true, ""},
		{"turned off in Control Center", "off", true, true, "off"},
		{"off all along", "off", true, false, ""},
		{"the device restarted", "off", false, true, ""},
	} {
		if got := vpnWhileGone(c.status, c.stopped, c.takeover); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
