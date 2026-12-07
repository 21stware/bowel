package main

import (
	"strings"
	"testing"
)

// A launcherAlias moves the launcher's entry to an activity-alias of that
// name, so an app replacing one whose launcher activity had it keeps its
// home-screen icons; MyGoActivity then has no entry of its own, and the
// launcher shows one icon. Without it the manifest is as before.
func TestAndroidLauncherAlias(t *testing.T) {
	plain := string(androidManifest(&Config{}, nil))
	if strings.Contains(plain, "activity-alias") {
		t.Errorf("manifest without launcherAlias has an alias:\n%s", plain)
	}
	if !strings.Contains(plain, `<category android:name="android.intent.category.LAUNCHER" />`) {
		t.Errorf("manifest without launcherAlias has no launcher entry:\n%s", plain)
	}

	c := &Config{URLSchemes: []string{"bowel"}}
	c.Android.TVBanner = "tv.xml"
	c.Android.LauncherAlias = "com.example.old.MainActivity"
	m := string(androidManifest(c, nil))
	if n := strings.Count(m, "android.intent.category.LAUNCHER"); n != 1 {
		t.Errorf("%d LAUNCHER entries, want 1:\n%s", n, m)
	}
	act := strings.Index(m, `android:name="dev.mygo.MyGoActivity"`)
	end := strings.Index(m, "</activity>")
	alias := strings.Index(m, `<activity-alias
            android:name="com.example.old.MainActivity"
            android:targetActivity="dev.mygo.MyGoActivity"
            android:exported="true">`)
	aliasEnd := strings.Index(m, "</activity-alias>")
	if act < 0 || end < act || alias < end || aliasEnd < alias {
		// The target must come before its alias.
		t.Fatalf("want MyGoActivity, then the alias:\n%s", m)
	}
	body := m[alias:aliasEnd]
	for _, s := range []string{"android.intent.action.MAIN", "android.intent.category.LAUNCHER", "android.intent.category.LEANBACK_LAUNCHER"} {
		if !strings.Contains(body, s) {
			t.Errorf("alias lacks %s:\n%s", s, body)
		}
	}
	// The links still reach the activity itself.
	if !strings.Contains(m[act:end], `<data android:scheme="bowel" />`) {
		t.Errorf("URL scheme left MyGoActivity:\n%s", m)
	}
}

// An app link with a path opens only that path in the app; the host's
// other pages stay in the browser.
func TestAndroidAppLinkPath(t *testing.T) {
	c := &Config{}
	c.Android.AppLinks = []string{"example.com/s", "example.org"}
	m := string(androidManifest(c, nil))
	for _, s := range []string{
		`<data android:scheme="https" android:host="example.com" android:path="/s" />`,
		`<data android:scheme="https" android:host="example.org" />`,
	} {
		if !strings.Contains(m, s) {
			t.Errorf("manifest lacks %s:\n%s", s, m)
		}
	}
}

func TestAndroidLauncherConfigChecked(t *testing.T) {
	for _, tc := range []struct {
		a    Android
		want string // "" for valid
	}{
		{Android{LauncherAlias: "com.example.app.MainActivity"}, ""},
		{Android{LauncherAlias: ".MainActivity"}, "launcherAlias"},
		{Android{LauncherAlias: "MainActivity"}, "launcherAlias"},
		{Android{LauncherAlias: "com.example.Main-Activity"}, "launcherAlias"},
		{Android{AppLinks: []string{"example.com/s"}}, ""},
		{Android{AppLinks: []string{"example.com/open/app"}}, ""},
		{Android{AppLinks: []string{"example.com/"}}, "appLinks"},
		{Android{AppLinks: []string{"example.com/s?x"}}, "appLinks"},
		{Android{AppLinks: []string{"example.com//s"}}, "appLinks"},
		{Android{AppLinks: []string{"https://example.com/s"}}, "appLinks"},
	} {
		c := &Config{Android: tc.a}
		err := c.validateMobile()
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%+v: %v", tc.a, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%+v: err %v, want one about %s", tc.a, err, tc.want)
		}
	}
}
