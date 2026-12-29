//go:build !ios

package main

import (
	"errors"

	"github.com/oboo/moho/process"
)

// handCert is an iPhone's (app_process_ios.go): elsewhere the app has the
// system take the certificate itself (trust.Install).
func handCert(*process.CA) error { return errors.ErrUnsupported }
