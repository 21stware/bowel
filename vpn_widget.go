package main

import (
	"fmt"

	"github.com/egoist/mygo/style"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
)

// widgetState is what iOS's widgets and Control Center's switch
// (mobile/ios/Widget) know of the app, which writes it for them as JSON
// (iosvpn.VPN.SetWidget) and need not run when they show it. Whether the VPN
// is on is not in it: they ask the system. Nor is anything the core changes
// by itself, as the node 自动最快 is on now, for it would be wrong as soon as
// the app is gone.
type widgetState struct {
	// Lang is the interface's language, as the widgets' folders of strings
	// name it.
	Lang string `json:"lang"`
	// OnDemand is Settings.VPNOnDemand, which starting the VPN takes.
	OnDemand bool `json:"onDemand"`
	// Mode is the mode's word, and Title whose exit Exit is: the group's the
	// home shows.
	Mode  string     `json:"mode"`
	Title string     `json:"title"`
	Exit  widgetExit `json:"exit"`
	// Groups are the other groups whose exit can be chosen, in the mode that
	// goes by them, as many as a widget has room for; none without nodes.
	Groups []widgetGroup `json:"groups,omitempty"`
	// Light and Dark are the colors of the user's skin.
	Light widgetLook `json:"light"`
	Dark  widgetLook `json:"dark"`
}

// widgetExit is where traffic leaves: a node, with the country of its flag
// ("HK", "" where that is not known), or a word for how one is picked.
type widgetExit struct {
	Name string `json:"name"`
	Flag string `json:"flag,omitempty"`
}

// widgetGroup is a route group, with the color that marks it.
type widgetGroup struct {
	Name  string     `json:"name"`
	Exit  widgetExit `json:"exit"`
	Light string     `json:"light"`
	Dark  string     `json:"dark"`
}

// widgetLook is what a widget draws with, as "#rrggbb": the switch is Accent
// when on, the one place it is, with Knob on it, and Off when off, with a
// white knob.
type widgetLook struct {
	Paper  string `json:"paper"`
	Ink    string `json:"ink"`
	Mute   string `json:"mute"`
	Accent string `json:"accent"`
	Off    string `json:"off"`
	Knob   string `json:"knob"`
}

// widgetGroups is how many groups the medium widget has lines for.
const widgetGroups = 3

func widgetOf(s Snapshot) widgetState {
	light, dark := widgetPal(s, false), widgetPal(s, true)
	w := widgetState{
		Lang: widgetLang(i18n.Lang()), OnDemand: s.Settings.VPNOnDemand, Mode: modeWord(s.Mode),
		Light: widgetLookOf(light), Dark: widgetLookOf(dark),
	}
	all := heroRoutes(s, s.Settings.Routing.GroupOrder())
	var ids []string
	for _, r := range all {
		ids = append(ids, r.ID)
	}
	hero := s.Settings.Hero(ids)
	if s.Mode != "rule" {
		hero = routes.Default // all traffic is its
	}
	for _, r := range all {
		switch {
		case r.ID == hero:
			w.Title, w.Exit = r.Name, widgetExitOf(s, r)
		case s.Mode == "rule" && len(s.Nodes) > 0 && len(w.Groups) < widgetGroups:
			w.Groups = append(w.Groups, widgetGroup{r.Name, widgetExitOf(s, r), hexOf(light.routeColor(r.ID)), hexOf(dark.routeColor(r.ID))})
		}
	}
	return w
}

// widgetExitOf is where a group's traffic leaves by what the user chose: the
// node, when the choice is a node, or how one is picked.
func widgetExitOf(s Snapshot, r RouteView) widgetExit {
	word := func(w string) widgetExit { return widgetExit{Name: w} }
	switch {
	case r.Direct, r.Ends != "":
		return word(noNodeWord(r))
	case s.Mode == "direct" && !r.Locked:
		return word(i18n.T("直接连接", "Direct"))
	case len(s.Nodes) == 0:
		return word(i18n.T("还没有节点", "No nodes yet"))
	case r.Policy.Follow && !r.Locked && routes.CanFollow(r.ID):
		for _, d := range s.Routes {
			if d.ID == routes.Default {
				return widgetExitOf(s, d)
			}
		}
	case r.Group == "" && r.Policy.ByDownload():
		return word(i18n.T("下载最快", "Fastest download"))
	case r.Group == "" && r.Policy.Mode != routes.ModeFixed:
		return word(modeName(r.Policy.Mode))
	}
	name := r.Node
	if r.Group == "" && r.Policy.Fixed != "" {
		name = r.Policy.Fixed
	}
	if n, ok := nodeIn(s.Nodes, name); ok {
		return widgetExit{Name: n.Display, Flag: countryCode(nodeFlag(n))}
	}
	return word("—")
}

// widgetPal is s's skin's palette in the light or the dark, with s's theme
// color, made anew: the skin's own is the windows', which set its theme color
// as they draw, on another goroutine.
func widgetPal(s Snapshot, dark bool) *pal {
	k := skinByID(s.Settings.Skin).pal(dark)
	p := &pal{paper: k.paper, card: k.card, ink: k.ink, mute: k.mute, signal: k.signal, route: k.route, dark: k.dark}
	p.setAccent(s.Settings.Accent)
	return p
}

// widgetLookOf is p on its card. The knob is white when on too, as the app's
// switches have it, but on an accent as pale as 青柠 in the dark, where it
// would not show: there it is the paper or the ink, whichever does.
func widgetLookOf(p *pal) widgetLook {
	paper := p.card.Over(p.paper)
	knob := style.Hex("#ffffff")
	if contrast(knob, p.accent) < 1.3 {
		if knob = paper; contrast(p.ink, p.accent) > contrast(paper, p.accent) {
			knob = p.ink
		}
	}
	// The app's muted text, but as clear as text this small needs, which is
	// read at a glance; more so in the dark, where iOS lights the paper up.
	mute, want := p.mute.Over(paper), 5.
	if p.dark {
		want = 6.5
	}
	for t := float32(.1); contrast(mute, paper) < want && t < 1; t += .1 {
		mute = p.mute.Mix(p.ink, t).Over(paper)
	}
	return widgetLook{
		Paper: hexOf(paper), Ink: hexOf(p.ink), Mute: hexOf(mute),
		Accent: hexOf(p.accent), Off: hexOf(toContrast(p.ink, paper, 2).Over(paper)), Knob: hexOf(knob),
	}
}

func hexOf(c style.Color) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

// widgetLang is language l as the widgets' .lproj folders are named.
func widgetLang(l string) string {
	if l == "zh" {
		return "zh-Hans"
	}
	return l
}
