package droidvpn

import (
	"encoding/xml"
	"os"
	"regexp"
	"slices"
	"testing"
)

// The VPN leaves out the system's Wi-Fi sign-in app by the intent the
// system opens it with (captivePortalApps in Droidvpn.kt, #529). From
// Android 11 the lookup finds it only when <queries> names that intent:
// without it the lookup is empty and only the fallback names are left out.
func TestManifestQueriesCaptivePortal(t *testing.T) {
	b, err := os.ReadFile("kotlin/src/main/AndroidManifest.xml")
	if err != nil {
		t.Fatal(err)
	}
	type intent struct {
		Actions []struct {
			Name string `xml:"http://schemas.android.com/apk/res/android name,attr"`
		} `xml:"action"`
	}
	var m struct {
		Intents []intent `xml:"queries>intent"`
	}
	if err := xml.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile("kotlin/src/main/kotlin/com/github/oboo/moho/internal/droidvpn/Droidvpn.kt")
	if err != nil {
		t.Fatal(err)
	}
	got := regexp.MustCompile(`ACTION_CAPTIVE_PORTAL_SIGN_IN = "([^"]+)"`).FindSubmatch(src)
	if got == nil {
		t.Fatal("Droidvpn.kt has no ACTION_CAPTIVE_PORTAL_SIGN_IN")
	}
	action := string(got[1])
	if action != "android.net.conn.CAPTIVE_PORTAL" { // ConnectivityManager.ACTION_CAPTIVE_PORTAL_SIGN_IN
		t.Errorf("Droidvpn.kt looks up %q, not the system's sign-in intent", action)
	}
	if !slices.ContainsFunc(m.Intents, func(i intent) bool {
		return len(i.Actions) == 1 && i.Actions[0].Name == action
	}) {
		t.Errorf("the manifest's <queries> doesn't name %s, so the sign-in app can't be seen", action)
	}
}

// A tap on the tile runs in the VPN's process, and in a task of its own: in
// the app's, it would bring the app's window to the front.
func TestManifestTileActionRunsWithVPN(t *testing.T) {
	b, err := os.ReadFile("kotlin/src/main/AndroidManifest.xml")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Activities []struct {
			Name     string  `xml:"http://schemas.android.com/apk/res/android name,attr"`
			Process  string  `xml:"http://schemas.android.com/apk/res/android process,attr"`
			Exported string  `xml:"http://schemas.android.com/apk/res/android exported,attr"`
			Theme    string  `xml:"http://schemas.android.com/apk/res/android theme,attr"`
			Affinity *string `xml:"http://schemas.android.com/apk/res/android taskAffinity,attr"`
		} `xml:"application>activity"`
	}
	if err := xml.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	for _, activity := range m.Activities {
		if activity.Name == "com.github.oboo.moho.internal.droidvpn.TileAction" {
			if activity.Process != ":vpn" || activity.Exported != "false" {
				t.Errorf("TileAction must be private and run with the VPN process, got process=%q exported=%q", activity.Process, activity.Exported)
			}
			if activity.Theme != "@android:style/Theme.Translucent.NoTitleBar" {
				t.Errorf("TileAction must use a translucent no-title theme, got %q", activity.Theme)
			}
			if activity.Affinity == nil || *activity.Affinity != "" {
				t.Error("TileAction must have an empty taskAffinity, or a tap brings the app to the front")
			}
			return
		}
	}
	t.Fatal("the manifest doesn't declare TileAction")
}
