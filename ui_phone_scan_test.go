package main

import (
	"errors"
	"testing"

	"github.com/oboo/moho/internal/droidscan"
)

type fakeScanner struct{}

func (fakeScanner) Scan(droidscan.Look) (string, error) { return "", nil }

// A scanner that could not be made is tried again on the next tap, and
// one that was made is kept.
func TestScannerRetriesAfterAFailure(t *testing.T) {
	needsPorted(t, "ui_phone_scan.go")
	saved := newScanner
	t.Cleanup(func() { newScanner, scanner = saved, nil })
	scanner = nil
	made := 0
	newScanner = func() (droidscan.Scanner, error) {
		made++
		if made == 1 {
			return nil, errors.New("not yet")
		}
		return fakeScanner{}, nil
	}
	if _, err := theScanner(); err == nil {
		t.Fatal("the first scanner did not fail")
	}
	if s, err := theScanner(); err != nil || s == nil {
		t.Fatalf("the second tap: %v, %v", s, err)
	}
	if _, err := theScanner(); err != nil || made != 2 {
		t.Errorf("a third tap made another scanner: %d made, %v", made, err)
	}
}
