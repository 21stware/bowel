package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A TV banner puts the app on Android TV's launcher; without one the
// manifest is a phone's, as before.
func TestAndroidTVManifest(t *testing.T) {
	plain := string(androidManifest(&Config{}, nil))
	for _, s := range []string{"leanback", "LEANBACK_LAUNCHER", "android:banner", "touchscreen"} {
		if strings.Contains(plain, s) {
			t.Errorf("manifest without a banner has %q", s)
		}
	}
	c := &Config{}
	c.Android.TVBanner = "tv.xml"
	m := string(androidManifest(c, nil))
	for _, s := range []string{
		`<uses-feature android:name="android.software.leanback" android:required="false" />`,
		`<uses-feature android:name="android.hardware.touchscreen" android:required="false" />`,
		`android:banner="@drawable/mygo_tv_banner"`,
		`<category android:name="android.intent.category.LEANBACK_LAUNCHER" />`,
		`<category android:name="android.intent.category.LAUNCHER" />`,
	} {
		if !strings.Contains(m, s) {
			t.Errorf("manifest lacks %s:\n%s", s, m)
		}
	}
	if strings.Index(m, "uses-feature") > strings.Index(m, "<application") {
		t.Error("uses-feature must come before <application>")
	}
}

func TestWriteTVBanner(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "Banner.XML")
	os.WriteFile(src, []byte("<vector/>"), 0o644)
	if err := writeTVBanner(src, filepath.Join(dir, "res")); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "res", "drawable", "mygo_tv_banner.xml")); err != nil || string(b) != "<vector/>" {
		t.Fatalf("%q %v", b, err)
	}
}
