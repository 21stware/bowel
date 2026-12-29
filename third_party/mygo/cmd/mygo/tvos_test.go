package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func tvosConfig(t *testing.T, js string) (*Config, error) {
	t.Helper()
	dir := t.TempDir()
	writeBytes(t, filepath.Join(dir, jsonConfig), []byte(js))
	return loadConfig(dir)
}

// The Apple TV app is the iOS app's other half: what tvos leaves out comes
// from ios, but not what only iOS has a use for.
func TestTVOSConfig(t *testing.T) {
	c, err := tvosConfig(t, `{"name":"Todo","identifier":"com.example.todo","version":"1.2.3",
		"ios":{"identifier":"com.example.phone","team":"ABCDE12345","buildNumber":"7","provisioningProfile":"Phone",
			"infoPlist":{"NSCameraUsageDescription":"Scan"},"minimumSystemVersion":"18.0","entitlements":"phone.plist"},
		"tvos":{"infoPlist":{"NSLocalNetworkUsageDescription":"Phones"}}}`)
	if err != nil {
		t.Fatal(err)
	}
	tv := c.forTVOS()
	if tv.Identifier != "com.example.phone" || tv.IOS.Team != "ABCDE12345" || tv.IOS.BuildNumber != "7" || tv.IOS.Distribution != "app-store" {
		t.Errorf("not the iOS app's: %+v", tv.IOS)
	}
	if tv.IOS.MinimumSystemVersion != "17.0" || tv.IOS.ProvisioningProfile != "" || tv.IOS.Entitlements != "" {
		t.Errorf("iOS's own taken over: %+v", tv.IOS)
	}
	if want := map[string]any{"NSLocalNetworkUsageDescription": "Phones"}; !reflect.DeepEqual(tv.IOS.InfoPlist, want) {
		t.Errorf("infoPlist: %v", tv.IOS.InfoPlist)
	}
	if !tv.tv || c.tv || c.IOS.ProvisioningProfile != "Phone" {
		t.Error("the configuration itself changed")
	}

	c, err = tvosConfig(t, `{"identifier":"com.example.todo","ios":{"distribution":"ad-hoc","buildNumber":"7"},
		"tvos":{"identifier":"com.example.tv","minimumSystemVersion":"18.0","distribution":"development","buildNumber":"9","provisioningProfile":"TV"}}`)
	if err != nil {
		t.Fatal(err)
	}
	if i := c.forTVOS().IOS; i.Identifier != "com.example.tv" || i.MinimumSystemVersion != "18.0" || i.Distribution != "development" || i.BuildNumber != "9" || i.ProvisioningProfile != "TV" {
		t.Errorf("tvos's own: %+v", i)
	}

	for js, want := range map[string]string{
		`{"tvos":{"identifier":"todo"}}`:                                                                             "tvos.identifier",
		`{"tvos":{"icon":{"background":"#fff000"}}}`:                                                                 "needs a front",
		`{"tvos":{"icon":{"background":"red","front":"a.png"}}}`:                                                     "tvos.icon.background",
		`{"tvos":{"icon":{"background":"#fff000","front":"a.png","scale":2}}}`:                                       "tvos.icon.scale",
		`{"tvos":{"topShelf":{"background":"#fff000","front":"a.png"}}}`:                                             "tvos.topShelf needs tvos.icon",
		`{"tvos":{"icon":{"background":"#fff000","front":"a.png"},"topShelf":{"background":"red","front":"a.png"}}}`: "tvos.topShelf.background",
		`{"tvos":{"extensions":[{"path":"build/Tunnel.app"}]}}`:                                                      "tvos.extensions[0].path",
	} {
		if _, err := tvosConfig(t, js); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want one about %s", js, err, want)
		}
	}
}

func TestTVOSPlatforms(t *testing.T) {
	for _, p := range []string{"tvos", "tvos/arm64", "tvos/simulator"} {
		if _, ok := mobilePlatform(p); !ok {
			t.Errorf("%s is no platform", p)
		}
		if got, err := buildPlatforms(p); err != nil || !slices.Equal(got, []string{p}) {
			t.Errorf("-platform %s: %v, %v", p, got, err)
		}
	}
	if _, ok := mobilePlatform("tvos/amd64"); ok {
		t.Error("tvos/amd64 is a platform")
	}
	for _, c := range []struct {
		simulator, tv bool
		want          string
	}{
		{false, false, "arm64-apple-ios17.0"},
		{true, false, "arm64-apple-ios17.0-simulator"},
		{false, true, "arm64-apple-tvos17.0"},
		{true, true, "arm64-apple-tvos17.0-simulator"},
	} {
		tc := &iosToolchain{simulator: c.simulator, tv: c.tv, goarch: "arm64", minimumVersion: "17.0"}
		if got := tc.clangTarget(); got != c.want {
			t.Errorf("%+v: %s, want %s", c, got, c.want)
		}
	}
}

func TestTVOSInfoPlist(t *testing.T) {
	c, err := tvosConfig(t, `{"name":"Todo","identifier":"com.example.todo","tvos":{}}`)
	if err != nil {
		t.Fatal(err)
	}
	m, err := (&iosToolchain{tv: true, simulator: true, sdkName: "appletvsimulator", goarch: "arm64", minimumVersion: "17.0"}).infoPlist(c.forTVOS(), "todo")
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"UISupportedInterfaceOrientations", "UISupportedInterfaceOrientations~ipad", "UIApplicationSupportsIndirectInputEvents"} {
		if _, ok := m[k]; ok {
			t.Errorf("an Apple TV app has %s", k)
		}
	}
	if !reflect.DeepEqual(m["UIDeviceFamily"], []any{3.0}) || !reflect.DeepEqual(m["CFBundleSupportedPlatforms"], []any{"AppleTVSimulator"}) {
		t.Errorf("device family %v, platforms %v", m["UIDeviceFamily"], m["CFBundleSupportedPlatforms"])
	}
	if m["DTPlatformName"] != "appletvsimulator" || m["MinimumOSVersion"] != "17.0" {
		t.Errorf("platform %v, from %v on", m["DTPlatformName"], m["MinimumOSVersion"])
	}
}

// The icon has two layers, the last one opaque, as actool asks for.
func TestTVOSIcon(t *testing.T) {
	c, err := tvosConfig(t, `{"tvos":{"icon":{"background":"#102030","front":"art/front.png","scale":0.5},"topShelf":{"background":"#010203","front":"art/shelf.png"}}}`)
	if err != nil {
		t.Fatal(err)
	}
	ink := color.NRGBA{200, 40, 40, 255}
	// A front in the middle of what is clear is as large as one without.
	clear := image.NewNRGBA(image.Rect(0, 0, 120, 120))
	draw.Draw(clear, image.Rect(40, 40, 80, 80), image.NewUniform(ink), image.Point{}, draw.Src)
	var wide bytes.Buffer
	if err := png.Encode(&wide, clear); err != nil {
		t.Fatal(err)
	}
	writeBytes(t, c.path("art/front.png"), wide.Bytes())
	light := color.NRGBA{220, 250, 80, 255}
	writeBytes(t, c.path("art/shelf.png"), solidPNG(t, 40, light))
	catalog := filepath.Join(t.TempDir(), "Assets.xcassets")
	if err := writeTVAssets(catalog, c); err != nil {
		t.Fatal(err)
	}
	brand := filepath.Join(catalog, tvBrandAsset+".brandassets")
	var contents struct {
		Assets []struct{ Filename, Role, Size string }
	}
	if err := json.Unmarshal(mustRead(t, filepath.Join(brand, "Contents.json")), &contents); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, a := range contents.Assets {
		got = append(got, a.Role+" "+a.Size)
		if _, err := os.Stat(filepath.Join(brand, a.Filename, "Contents.json")); err != nil {
			t.Error(err)
		}
	}
	if want := []string{"primary-app-icon 400x240", "primary-app-icon 1280x768", "top-shelf-image 1920x720", "top-shelf-image-wide 2320x720"}; !slices.Equal(got, want) {
		t.Errorf("assets %q", got)
	}
	pixel := func(path string, x, y int) (color.NRGBA, int) {
		f, err := os.Open(filepath.Join(brand, filepath.FromSlash(path)))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		m, err := png.Decode(f)
		if err != nil {
			t.Fatal(err)
		}
		return color.NRGBAModel.Convert(m.At(x, y)).(color.NRGBA), m.Bounds().Dx()
	}
	at := func(layer, name string, x, y int) (color.NRGBA, int) {
		return pixel("App Icon.imagestack/"+layer+".imagestacklayer/Content.imageset/"+name, x, y)
	}
	if p, w := at("Back", "image@2x.png", 0, 0); p != (color.NRGBA{16, 32, 48, 255}) || w != 800 {
		t.Errorf("the back is %v, %d wide", p, w)
	}
	if p, _ := at("Front", "image@1x.png", 200, 120); p != ink {
		t.Errorf("the front's middle is %v", p)
	}
	if p, _ := at("Front", "image@1x.png", 200, 50); p.A != 0 {
		t.Errorf("the front is higher than half the icon: %v", p)
	}
	if p, _ := at("Front", "image@1x.png", 200, 65); p != ink {
		t.Errorf("the front is lower than half the icon, by what is clear around it: %v", p)
	}
	// The top shelf has its own color and front.
	if p, w := pixel(tvShelfAsset+".imageset/image@1x.png", 10, 10); p != (color.NRGBA{1, 2, 3, 255}) || w != 1920 {
		t.Errorf("the top shelf is %v, %d wide", p, w)
	}
	if p, _ := pixel(tvShelfAsset+" Wide.imageset/image@2x.png", 2320, 720); p != light {
		t.Errorf("the top shelf's middle is %v", p)
	}
}

// Of a file both hosts have, the Apple TV app takes its own; it has no web
// views.
func TestTVOSHostSources(t *testing.T) {
	host := t.TempDir()
	for _, f := range []string{"MyGoHost/App.swift", "MyGoHost/Shared.swift", "MyGoHost/WebWindow.swift", "MyGoHostTV/App.swift"} {
		writeBytes(t, filepath.Join(host, "Sources", filepath.FromSlash(f)), nil)
	}
	ios, _ := filepath.Glob(filepath.Join(host, "Sources", "MyGoHost", "*.swift"))
	var got []string
	for _, f := range tvHostSources(host, ios) {
		rel, _ := filepath.Rel(filepath.Join(host, "Sources"), f)
		got = append(got, filepath.ToSlash(rel))
	}
	slices.Sort(got)
	if want := []string{"MyGoHost/Shared.swift", "MyGoHostTV/App.swift"}; !slices.Equal(got, want) {
		t.Errorf("sources %q, want %q", got, want)
	}
}

// Apple TV has profiles of its own: an iPhone's of the same identifier does
// not sign the app, nor the other way round.
func TestTVOSProfile(t *testing.T) {
	now := time.Now()
	of := func(name string, platforms ...string) *profile {
		return &profile{name: name, team: "T", appID: "T.com.example.app", kind: "app-store", certs: []string{"CERT"}, expires: now.Add(time.Hour), platforms: platforms}
	}
	phone, tv, old := of("Phone", "iOS", "xrOS", "visionOS"), of("TV", "tvOS"), of("Old")
	ids := map[string]string{"CERT": "Apple Distribution"}
	want := profileWant{identifier: "com.example.app", dist: "app-store", platform: "tvOS", now: now}
	if p, _ := chooseProfile([]*profile{phone, tv}, ids, want); p != tv {
		t.Errorf("chose %+v for tvOS", p)
	}
	if p, near := chooseProfile([]*profile{phone}, ids, want); p != nil || len(near) != 1 || !strings.Contains(near[0], "for iOS") {
		t.Errorf("with an iPhone's alone: %+v, %q", p, near)
	}
	want.platform = "iOS"
	if p, _ := chooseProfile([]*profile{tv, phone}, ids, want); p != phone {
		t.Errorf("chose %+v for iOS", p)
	}
	if p, _ := chooseProfile([]*profile{old}, ids, want); p != old {
		t.Error("a profile that names no platform is refused")
	}
}

// A module is in an Apple TV app when its Package.swift names tvOS: one for
// iPhones alone (their tab bar) would not compile there.
func TestTVOSModules(t *testing.T) {
	for platforms, want := range map[string]map[string]string{
		".iOS(.v17)":                              {"ios": "swift", "tvos": "", "darwin": ""},
		".iOS(.v17), .tvOS(.v17)":                 {"ios": "swift", "tvos": "swift", "darwin": ""},
		`.macOS(.v13), .iOS(.v16), .tvOS("17.2")`: {"ios": "swift", "tvos": "swift", "darwin": "swift"},
	} {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, "swift"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "swift", "Package.swift"), []byte("platforms: ["+platforms+"],\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		for goos, lang := range want {
			if got := moduleLang(dir, goos, ""); got != lang {
				t.Errorf("%s on %s: %q, want %q", platforms, goos, got, lang)
			}
		}
	}
}
