package main

// Taking back the last change an agent made, from the list of them in
// Settings > MCP: the user's alone, agents have no tool for it. It is kept in
// memory, with the settings as they were, secrets too, and goes nowhere else.

import (
	"errors"
	"reflect"
	"slices"
	"strings"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// undoable are the settings that putting the old value back undoes whole.
// One that isn't here has no undo: takeover, TUN, the gateway, ports and who
// may connect act on the system or on other devices, and are better changed
// where the user sees what they do. So has a setting yet to come, until
// someone has thought about it.
var undoable = strings.Fields(`
	rules bypass processing processingOn
	language accent appearance borders largeText skinStill heroRoute traySpeed traySpeedTwoLines
	logLevel testUrl downloadUrl commonRegions
	ipv6 unifiedDelay tcpConcurrent findProcess keepAliveInterval disableKeepAlive fingerprint
	urlTestInterval urlTestTolerance healthInterval
	dns dnsMode nameservers defaultNameservers fallback proxyNameservers proxyNameserverPolicy directNameservers
	nameserverPolicy fakeIpRange fakeIpRangeV6 fakeIpFilter hosts respectRules useHosts useSystemHosts preferH3
	sniff sniffHttp sniffTls sniffQuic sniffOverride sniffForceDnsMapping sniffParsePureIp sniffSkip blockStun
	devNetOff devNetOffScenarios devNetExtra
	geoAutoUpdate geoUpdateInterval geoipUrl geositeUrl mmdbUrl`)

// agentUndo takes one change of the settings back.
type agentUndo struct {
	before, after settings.Settings
	keys          []string // what changed
	busy          bool     // under way; agentLog.mu guards it
}

// newAgentUndo is the undo of a change from before to after, nil when there
// is nothing to undo or undoing takes more than the settings.
func newAgentUndo(before, after settings.Settings) *agentUndo {
	u := &agentUndo{before: before, after: after}
	for _, f := range settingFields {
		if !sameSetting(before, after, f) {
			if !slices.Contains(undoable, f.key) {
				return nil
			}
			u.keys = append(u.keys, f.key)
		}
	}
	if len(u.keys) == 0 {
		return nil
	}
	return u
}

// settingField is a setting by its JSON key and its place in the struct.
type settingField struct {
	key string
	at  []int
}

var settingFields = func() []settingField {
	var out []settingField
	for _, f := range reflect.VisibleFields(reflect.TypeFor[settings.Settings]()) {
		if f.Anonymous || !f.IsExported() {
			continue // what an embedded struct has comes by itself
		}
		key, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if key == "" || key == "-" {
			key = f.Name // none of undoable
		}
		out = append(out, settingField{key, f.Index})
	}
	return out
}()

// sameSetting says whether f is the same in a and b; an empty list is as
// good as none.
func sameSetting(a, b settings.Settings, f settingField) bool {
	x, y := reflect.ValueOf(a).FieldByIndex(f.at), reflect.ValueOf(b).FieldByIndex(f.at)
	if k := x.Kind(); (k == reflect.Slice || k == reflect.Map) && x.Len() == 0 && y.Len() == 0 {
		return true
	}
	return reflect.DeepEqual(x.Interface(), y.Interface())
}

// put sets what the change changed back in st, all of it or, when any was
// changed again since, nothing.
func (u *agentUndo) put(st *settings.Settings) error {
	before := u.before.Clone() // st goes on to be changed
	to, from := reflect.ValueOf(st).Elem(), reflect.ValueOf(before)
	var mine []settingField
	for _, f := range settingFields {
		if !slices.Contains(u.keys, f.key) {
			continue
		}
		if !sameSetting(*st, u.after, f) {
			return errors.New(i18n.T("这部分设置后来又改过，没有撤销", "These settings were changed again since, so nothing was undone"))
		}
		mine = append(mine, f)
	}
	for _, f := range mine {
		to.FieldByIndex(f.at).Set(from.FieldByIndex(f.at))
	}
	return nil
}

// lastUndo is the undo of the newest change in list that is still in force,
// nil when that one has none. The one before it waits for its turn.
func lastUndo(list []agentChange) *agentUndo {
	for _, ch := range list {
		if ch.Outcome == "applied" {
			return ch.undo
		}
	}
	return nil
}

// undoAgentChange takes u back, if it is still the last change. A second
// click while it does, or after, does nothing. When it fails the settings
// stay as they were, and it can be tried again.
func (a *App) undoAgentChange(u *agentUndo) error {
	agentLog.mu.Lock()
	if u == nil || u.busy || lastUndo(agentLog.list) != u {
		agentLog.mu.Unlock()
		return nil
	}
	u.busy = true
	agentLog.mu.Unlock()

	var putErr error
	err := a.updateSettings(func(st *settings.Settings) { putErr = u.put(st) })
	err = errors.Join(putErr, err)

	agentLog.mu.Lock()
	u.busy = false
	if err == nil {
		for i := range agentLog.list {
			if agentLog.list[i].undo == u {
				agentLog.list[i].Outcome, agentLog.list[i].undo = "undone", nil
			}
		}
	}
	agentLog.mu.Unlock()
	if ui := a.uiRef(); ui != nil {
		ui.settingsRedraw()
	}
	if err != nil {
		return err
	}
	// As when a rule is added or removed by hand: what is open moves over.
	for _, r := range u.after.Rules {
		if !hasRule(u.before.Rules, r) {
			a.reroute(r, "")
		}
	}
	for _, r := range u.before.Rules {
		if !hasRule(u.after.Rules, r) {
			a.reroute(r, r.Route)
		}
	}
	go a.relocateAfterChange()
	return nil
}

func hasRule(list []routes.UserRule, r routes.UserRule) bool {
	return slices.ContainsFunc(list, func(x routes.UserRule) bool { return reflect.DeepEqual(x, r) })
}
