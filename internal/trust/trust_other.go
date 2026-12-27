//go:build ios || android || (!darwin && !windows && !linux)

package trust

import "crypto/x509"

// Trusted says whether programs of this user take the certificates root
// signs. leaf is one of them, for name.
func Trusted(root, leaf *x509.Certificate, name string) bool { return verified(leaf, root, name) }

// Install can't be done by an app here: the user installs the certificate
// in the system's settings.
func Install(*x509.Certificate) error { return errPhone() }

// Remove is the user's too.
func Remove(*x509.Certificate) error { return errPhone() }
