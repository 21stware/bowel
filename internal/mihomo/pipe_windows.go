//go:build windows

package mihomo

import (
	"context"
	"net"

	"github.com/tailscale/go-winio"
)

func dialPipe(ctx context.Context, pipe string) (net.Conn, error) {
	return winio.DialPipeContext(ctx, pipe)
}
