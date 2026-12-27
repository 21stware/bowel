//go:build linux && !android

package trust

import (
	"bytes"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/tun"
)

// anchors are the folders the distributions keep an administrator's own
// authorities in, and what makes the system's bundle of them anew: Debian's
// and Alpine's, Fedora's, Arch's.
var anchors = []struct{ dir, update string }{
	{"/usr/local/share/ca-certificates", "update-ca-certificates"},
	{"/etc/pki/ca-trust/source/anchors", "update-ca-trust"},
	{"/etc/ca-certificates/trust-source/anchors", "update-ca-trust"},
}

const fileName = "bowel-requests.crt"

// anchor is this system's folder, ok false for a system known to have none.
func anchor() (file, update string, ok bool) {
	for _, a := range anchors {
		if st, err := os.Stat(a.dir); err != nil || !st.IsDir() {
			continue
		}
		if p, err := exec.LookPath(a.update); err == nil {
			return filepath.Join(a.dir, fileName), p, true
		}
	}
	return "", "", false
}

func inPEM(root *x509.Certificate) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: root.Raw})
}

// Trusted says whether the system's bundle has root. Go reads that once in
// a run, so the file it is made of is asked instead.
func Trusted(root, _ *x509.Certificate, _ string) bool {
	file, _, ok := anchor()
	if !ok {
		return false
	}
	b, err := os.ReadFile(file)
	return err == nil && bytes.Equal(b, inPEM(root))
}

func errNoAnchor() error {
	return errors.New(i18n.T("不知道这个系统把信任的证书放在哪里：先导出证书，再自己加到系统里", "This system's folder for trusted certificates isn't known: export the certificate and add it to the system yourself"))
}

// Install has the system trust root, which takes an administrator.
func Install(root *x509.Certificate) error {
	file, update, ok := anchor()
	if !ok {
		return errNoAnchor()
	}
	return asRoot(tun.WriteStep(file, string(inPEM(root)), "root:root", "0644"), tun.Step{"", update, ""})
}

// Remove takes it out again.
func Remove(root *x509.Certificate) error {
	file, update, ok := anchor()
	if !ok {
		return nil
	}
	if _, err := os.Stat(file); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return asRoot(tun.Step{"rm -f ", file}, tun.Step{"", update, ""})
}

func asRoot(steps ...tun.Step) error {
	err := tun.Admin("", steps...)
	if errors.Is(err, tun.ErrCanceled) {
		return ErrCanceled
	}
	return err
}
