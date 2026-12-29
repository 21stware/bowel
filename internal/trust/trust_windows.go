package trust

import (
	"crypto/x509"
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/oboo/moho/internal/i18n"
)

// Trusted says whether programs of this user take the certificates root
// signs. leaf is one of them, for name.
func Trusted(root, leaf *x509.Certificate, name string) bool { return verified(leaf, root, name) }

// inRoots calls fn with the user's own store of trusted authorities and
// root as Windows has certificates. Changing that store has Windows ask
// the user.
func inRoots(root *x509.Certificate, fn func(store windows.Handle, cert *windows.CertContext) error) error {
	name, err := windows.UTF16PtrFromString("ROOT")
	if err != nil {
		return err
	}
	store, err := windows.CertOpenSystemStore(0, name)
	if err != nil {
		return err
	}
	defer windows.CertCloseStore(store, 0)
	cert, err := windows.CertCreateCertificateContext(windows.X509_ASN_ENCODING|windows.PKCS_7_ASN_ENCODING, &root.Raw[0], uint32(len(root.Raw)))
	if err != nil {
		return err
	}
	defer windows.CertFreeCertificateContext(cert)
	err = fn(store, cert)
	if errors.Is(err, windows.ERROR_CANCELLED) {
		return ErrCanceled
	}
	return err
}

// Install has the user's programs trust root.
func Install(root *x509.Certificate) error {
	err := inRoots(root, func(store windows.Handle, cert *windows.CertContext) error {
		return windows.CertAddCertificateContextToStore(store, cert, windows.CERT_STORE_ADD_REPLACE_EXISTING, nil)
	})
	if err != nil && !errors.Is(err, ErrCanceled) {
		return fmt.Errorf(i18n.T("系统没有接受这张证书：%s", "The system didn't take the certificate: %s"), err)
	}
	return err
}

// Remove takes it out again.
func Remove(root *x509.Certificate) error {
	return inRoots(root, func(store windows.Handle, cert *windows.CertContext) error {
		found, err := windows.CertFindCertificateInStore(store, windows.X509_ASN_ENCODING|windows.PKCS_7_ASN_ENCODING, 0, windows.CERT_FIND_EXISTING, unsafe.Pointer(cert), nil)
		if err != nil {
			return nil // it isn't there
		}
		return windows.CertDeleteCertificateFromStore(found) // which frees found, whatever comes of it
	})
}
