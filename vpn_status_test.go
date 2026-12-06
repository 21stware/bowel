package main

import (
	"strings"
	"testing"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/monitor"
)

// The notification has the rates unless they are turned off; off, it is
// still the VPN's, with its mode and buttons, saying it takes over.
func TestVPNStatusSpeeds(t *testing.T) {
	i18n.Set("zh")
	t.Cleanup(func() { i18n.Set("zh") })
	sp := monitor.Split{ProxyDown: 2048, ProxyUp: 512, DirectDown: 1024}
	on := vpnStatus("rule", true, true, sp)
	if !strings.Contains(on.Text, "↓2.00 KB/s") || !strings.Contains(on.Big, "↑512 B/s") {
		t.Errorf("with speeds: %+v", on)
	}
	off := vpnStatus("rule", true, false, sp)
	if off.Text != "正在接管这台手机的流量" || off.Big != "" {
		t.Errorf("without speeds: text %q, big %q", off.Text, off.Big)
	}
	if off.SubText != on.SubText || off.NextMode != "global" || off.StopLabel == "" || off.NextLabel == "" {
		t.Errorf("without speeds the header or buttons changed: %+v", off)
	}
	if idle := vpnStatus("rule", false, true, monitor.Split{}); idle.Text != off.Text || idle.Big != "" {
		t.Errorf("no traffic: %+v", idle)
	}
}
