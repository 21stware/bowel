// Package trust puts a certificate authority among the ones this computer
// trusts, and takes it out again. Every system asks the user before either.
//
// It is for 请求处理 (docs/product-ia.md §10): the authority is made on
// this machine, and only the user decides that programs believe it.
package trust

import (
	"crypto/x509"
	"errors"
	"time"

	"github.com/oboo/moho/internal/i18n"
)

// ErrCanceled is the user saying no to the system's question.
var ErrCanceled = errors.New("canceled")

// errPhone is a phone's: an app there can't add one by itself.
func errPhone() error {
	return errors.New(i18n.T("这个系统上，证书要在系统设置里安装", "On this system the certificate is installed in its own settings"))
}

// verified asks the system about leaf, a certificate of the authority's for
// name: whether a program that opened name would take it. It is what
// counts, whoever put the authority there or took it out.
func verified(leaf, root *x509.Certificate, name string) bool {
	between := x509.NewCertPool()
	between.AddCert(root)
	_, err := leaf.Verify(x509.VerifyOptions{DNSName: name, Intermediates: between, CurrentTime: time.Now()})
	return err == nil
}
