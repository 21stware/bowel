package main

import (
	"math"
	"os"
	"regexp"
	"strconv"
	"testing"
)

// TestFlutterHash: the skin packs' hash is the same on the phone. The
// Flutter engine's test (mobile/flutter/test/skin_hash_test.dart) holds a
// table of hash(i) as float32 bits; it must be skins.go's hash.
func TestFlutterHash(t *testing.T) {
	src, err := os.ReadFile("mobile/flutter/test/skin_hash_test.dart")
	if err != nil {
		t.Fatal(err)
	}
	rows := regexp.MustCompile(`\((-?\d+), 0x([0-9a-f]{8})\)`).FindAllStringSubmatch(string(src), -1)
	if len(rows) < 10 {
		t.Fatalf("found %d rows in the Dart table", len(rows))
	}
	for _, r := range rows {
		i, _ := strconv.Atoi(r[1])
		want, _ := strconv.ParseUint(r[2], 16, 32)
		if got := math.Float32bits(hash(i)); uint64(got) != want {
			t.Errorf("hash(%d) = %#08x in Go, %#08x in the Dart table", i, got, want)
		}
	}
	m := regexp.MustCompile(`goChecksum = 0x([0-9a-f]+);`).FindStringSubmatch(string(src))
	if m == nil {
		t.Fatal("no goChecksum in the Dart test")
	}
	var sum uint64
	for i := -5000; i < 200000; i++ {
		sum = sum*1000003 + uint64(math.Float32bits(hash(i)))
	}
	if want := strconv.FormatUint(sum, 16); m[1] != want {
		t.Errorf("goChecksum is 0x%s in the Dart test, 0x%s in Go", m[1], want)
	}
}
