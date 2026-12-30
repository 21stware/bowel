//go:build !linux && (!darwin || ios)

package tun

import (
	"errors"

	"github.com/oboo/moho/internal/i18n"
)

// AtTerminal is for systems with sudo. Windows asks at each start of TUN
// (AsksEachStart), and has nothing to authorize ahead.
func AtTerminal(...Step) error {
	return errors.New(i18n.T("这个系统不能在终端里授权 TUN", "TUN can't be authorized at a terminal on this system"))
}
