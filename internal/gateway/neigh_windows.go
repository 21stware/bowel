package gateway

import (
	"context"
	"net/netip"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"

	"github.com/oboo/moho/internal/nowindow"
)

func neighbours() map[netip.Addr]string {
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := nowindow.CommandContext(ctx, filepath.Join(sys, "arp.exe"), "-a").Output()
	if err != nil {
		return nil
	}
	return parseWinARP(string(out))
}
