//go:build darwin && !ios

package trust

import (
	"crypto/sha1"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/nowindow"
)

// Trusted says whether programs of this user take the certificates root
// signs. leaf is one of them, for name.
func Trusted(root, leaf *x509.Certificate, name string) bool { return verified(leaf, root, name) }

// Install has the user's programs trust root, for websites alone. macOS
// asks for the user's password, in a dialog of its own.
func Install(root *x509.Certificate) error {
	f, err := os.CreateTemp("", "bowel-*.pem")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = pem.Encode(f, &pem.Block{Type: "CERTIFICATE", Bytes: root.Raw})
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return security("add-trusted-cert", "-r", "trustRoot", "-p", "ssl", f.Name())
}

// Remove takes the trust back, and the certificate out of the keychain.
func Remove(root *x509.Certificate) error {
	f, err := os.CreateTemp("", "bowel-*.pem")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = pem.Encode(f, &pem.Block{Type: "CERTIFICATE", Bytes: root.Raw})
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	// Where it was never trusted there is nothing to take back, which
	// security calls an error: what is left in the end is what counts.
	err = security("remove-trusted-cert", f.Name())
	if errors.Is(err, ErrCanceled) {
		return err
	}
	sum := sha1.Sum(root.Raw)
	_ = security("delete-certificate", "-Z", strings.ToUpper(hex.EncodeToString(sum[:])))
	return nil
}

func security(args ...string) error {
	out, err := nowindow.Command("/usr/bin/security", args...).CombinedOutput()
	if err == nil {
		return nil
	}
	msg := strings.TrimSpace(string(out))
	// errAuthorizationCanceled and errSecUserCanceled, by their words or
	// their numbers.
	if low := strings.ToLower(msg); strings.Contains(low, "cancel") || strings.Contains(low, "-60006") || strings.Contains(low, "-128") {
		return ErrCanceled
	}
	if msg == "" {
		msg = err.Error()
	}
	return fmt.Errorf(i18n.T("系统没有接受这张证书：%s", "The system didn't take the certificate: %s"), msg)
}
