package main

import (
	"fmt"
	"strings"

	"github.com/oboo/moho/internal/droidvpn"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/monitor"
)

// vpnStatus is the notification's text, as the Flutter app's: the proxy's
// and the direct speeds, the mode and LAN sharing in its header, and buttons
// to the next mode and to disconnect. Without speeds (Settings.NoNotifySpeed)
// it says only that it takes over.
func vpnStatus(mode string, lan, speeds bool, sp monitor.Split) droidvpn.Status {
	pd, pu, dd, du := sp.ProxyDown, sp.ProxyUp, sp.DirectDown, sp.DirectUp
	proxy, direct := i18n.T("代理", "Proxy"), i18n.T("直连", "Direct")
	st := droidvpn.Status{
		Text:      i18n.T("正在接管这台手机的流量", "Taking over this phone's traffic"),
		StopLabel: i18n.T("断开", "Disconnect"),
	}
	if tvMode() {
		st.Text = i18n.T("正在接管这台电视的流量", "Taking over this TV's traffic")
	}
	if speeds && pd+pu+dd+du > 0 {
		st.Text = fmt.Sprintf("%s ↓%s · %s ↓%s", proxy, speedText(pd), direct, speedText(dd))
		st.Big = fmt.Sprintf("%s  ↓%s  ↑%s\n%s  ↓%s  ↑%s", proxy, speedText(pd), speedText(pu), direct, speedText(dd), speedText(du))
	}
	var head []string
	if name := coreModeName(mode); name != "" {
		head = append(head, name)
		next := map[string]string{"rule": "global", "global": "direct", "direct": "rule"}[mode]
		st.NextMode = next
		st.NextLabel = fmt.Sprintf(i18n.T("切到%s", "Switch to %s"), coreModeName(next))
	}
	if lan {
		head = append(head, i18n.T("共享给局域网", "LAN shared"))
	}
	st.SubText = strings.Join(head, " · ")
	return st
}

func coreModeName(mode string) string {
	switch mode {
	case "rule":
		return i18n.T("规则", "Rules")
	case "global":
		return i18n.T("全局", "Global")
	case "direct":
		return i18n.T("直连", "Direct")
	}
	return ""
}

// speedText is a rate with three significant figures, as the app's own
// readouts: 512 B/s, 1.25 MB/s, 12.5 MB/s, 125 MB/s.
func speedText(b int64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	v, i := float64(b), 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	switch {
	case i == 0:
		return fmt.Sprintf("%d B/s", b)
	case v >= 100:
		return fmt.Sprintf("%.0f %s/s", v, units[i])
	case v >= 10:
		return fmt.Sprintf("%.1f %s/s", v, units[i])
	}
	return fmt.Sprintf("%.2f %s/s", v, units[i])
}
