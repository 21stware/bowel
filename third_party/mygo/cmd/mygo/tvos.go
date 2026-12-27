package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	xdraw "golang.org/x/image/draw"
)

// The Apple TV app is the iOS app's host and Go code built for tvOS: Go has
// no tvOS of its own, so it is GOOS=ios compiled and linked by clang for
// Apple TV's SDK, with the build tag tvos, which tells the two apart in Go
// (os(tvOS) does in Swift). It has no web views, as tvOS has none.

// tvosTag is the build tag of the Go code of an Apple TV app.
const tvosTag = "tvos"

// TVOS configures the Apple TV app (mygo build -platform tvos,
// tvos/simulator). What it leaves out is ios's: the identifier (the App
// Store sells the two as one app), the team, the distribution and the build
// number.
type TVOS struct {
	// Identifier is the Apple TV app's bundle identifier (default: the iOS
	// app's).
	Identifier string `json:"identifier"`
	// MinimumSystemVersion is the oldest tvOS version supported (default
	// "17.0").
	MinimumSystemVersion string `json:"minimumSystemVersion"`
	// ProvisioningProfile is the profile to sign with, as
	// ios.provisioningProfile: tvOS has profiles of its own.
	ProvisioningProfile string `json:"provisioningProfile"`
	// Distribution is what the build is for, as ios.distribution.
	Distribution string `json:"distribution"`
	// BuildNumber is CFBundleVersion, as ios.buildNumber.
	BuildNumber string `json:"buildNumber"`
	// InfoPlist holds extra keys for the app's Info.plist, which replace
	// MyGo's own. None are taken from ios.infoPlist.
	InfoPlist map[string]any `json:"infoPlist"`
	// Icon is the app's icon on the Home Screen, whose layers move apart as
	// the focus is on it, and the picture over the apps of the top row.
	Icon *TVOSIcon `json:"icon"`
	// TopShelf is that picture, which fills the screen while the focus is on
	// the app: a quiet color, where the icon's may be a bright one. The
	// icon's by default.
	TopShelf *TVOSIcon `json:"topShelf"`
	// Entitlements is a property list of what the released app claims, as
	// ios.entitlements.
	Entitlements string `json:"entitlements"`
	// Extensions are app extensions built apart for tvOS, as ios.extensions.
	Extensions []IOSExtension `json:"extensions"`
}

// TVOSIcon is what the Apple TV app's icon or its top shelf picture is
// drawn from: the front over the background, in the middle.
type TVOSIcon struct {
	// Background is the color under the front, as "#102030".
	Background string `json:"background"`
	// Front is a PNG with transparency, as large as there is. What is clear
	// around it does not count for its size.
	Front string `json:"front"`
	// Scale is how much of the height the front takes (default 0.7, on the
	// top shelf 0.42).
	Scale float64 `json:"scale"`
}

// forTVOS is the configuration of the Apple TV app, its settings in IOS,
// where the build of the two reads them.
func (c *Config) forTVOS() *Config {
	d := *c
	d.tv, d.deps = true, nil // the packages are not iOS's: the tag tells
	tv, ios := c.TVOS, c.IOS
	or := func(v, other string) string {
		if v != "" {
			return v
		}
		return other
	}
	d.Identifier = or(tv.Identifier, or(ios.Identifier, c.Identifier))
	d.IOS = IOS{
		Identifier:           d.Identifier,
		MinimumSystemVersion: or(tv.MinimumSystemVersion, "17.0"),
		Team:                 ios.Team,
		ProvisioningProfile:  tv.ProvisioningProfile,
		Distribution:         or(tv.Distribution, or(ios.Distribution, "app-store")),
		BuildNumber:          or(tv.BuildNumber, ios.BuildNumber),
		InfoPlist:            tv.InfoPlist,
		Entitlements:         tv.Entitlements,
		Extensions:           tv.Extensions,
	}
	return &d
}

// validateTVOS checks what tvos says.
func (c *Config) validateTVOS() error {
	if id := c.TVOS.Identifier; id != "" && !bundleIDRe.MatchString(id) {
		return fmt.Errorf("tvos.identifier: %q is not a bundle identifier, as com.example.app (two or more names of letters, digits and -)", id)
	}
	if c.TVOS.TopShelf != nil && c.TVOS.Icon == nil {
		return errors.New("tvos.topShelf needs tvos.icon beside it")
	}
	for _, p := range []struct {
		key string
		i   *TVOSIcon
	}{{"tvos.icon", c.TVOS.Icon}, {"tvos.topShelf", c.TVOS.TopShelf}} {
		if p.i == nil {
			continue
		}
		if p.i.Front == "" {
			return fmt.Errorf("%s needs a front, a PNG", p.key)
		}
		if _, err := parseHexColor(p.i.Background); err != nil {
			return fmt.Errorf("%s.background: %w", p.key, err)
		}
		if p.i.Scale < 0 || p.i.Scale > 1 {
			return fmt.Errorf("%s.scale: %v is not a part of the height, 0 to 1", p.key, p.i.Scale)
		}
	}
	for i, e := range c.TVOS.Extensions {
		if !strings.HasSuffix(strings.TrimRight(e.Path, `/\`), ".appex") {
			return fmt.Errorf("tvos.extensions[%d].path: %q is not an app extension, as build/PacketTunnel.appex", i, e.Path)
		}
	}
	return nil
}

// tvInfoPlist makes m, the Info.plist of an iOS app, an Apple TV app's: it
// has no orientations, no display to pace and no way to be in windows.
func tvInfoPlist(m map[string]any, simulator bool) {
	for _, k := range []string{"UISupportedInterfaceOrientations", "UISupportedInterfaceOrientations~ipad",
		"CADisableMinimumFrameDurationOnPhone", "UIApplicationSupportsIndirectInputEvents"} {
		delete(m, k)
	}
	platform := "AppleTVOS"
	if simulator {
		platform = "AppleTVSimulator"
	}
	m["CFBundleSupportedPlatforms"] = []any{platform}
	m["UIDeviceFamily"] = []any{3.0}
	m["UIUserInterfaceStyle"] = "Automatic"
}

// The names in the asset catalog of an Apple TV app's icon.
const (
	tvBrandAsset = "App Icon & Top Shelf Image"
	tvShelfAsset = "Top Shelf Image"
)

// compileTVAssets compiles the icon and the top shelf picture into an asset
// catalog in the bundle, and returns the keys of Info.plist that name them.
func (t *iosToolchain) compileTVAssets(c *Config, work, bundle string) (map[string]any, error) {
	catalog := filepath.Join(work, "Assets.xcassets")
	os.RemoveAll(catalog)
	if err := writeTVAssets(catalog, c); err != nil {
		return nil, err
	}
	partial := filepath.Join(work, "assets-info.plist")
	out, err := exec.Command("xcrun", "actool", "--compile", bundle, "--platform", t.sdkName,
		"--minimum-deployment-target", t.minimumVersion, "--target-device", "tv", "--app-icon", tvBrandAsset,
		"--output-partial-info-plist", partial, "--output-format", "human-readable-text", catalog).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("actool could not compile the app's assets: %v\n%s", err, bytes.TrimSpace(out))
	}
	js, err := exec.Command("plutil", "-convert", "json", "-o", "-", partial).Output()
	if err != nil {
		return nil, err
	}
	var keys map[string]any
	if err := json.Unmarshal(js, &keys); err != nil {
		return nil, err
	}
	return keys, nil
}

// writeTVAssets writes the asset catalog of an Apple TV app: a brand asset
// of two layered icons (the Home Screen's and the App Store's) and the top
// shelf pictures.
func writeTVAssets(catalog string, c *Config) error {
	front, back, part, err := c.tvLayers("tvos.icon", c.TVOS.Icon, .7)
	if err != nil {
		return err
	}
	shelfFront, shelfBack, shelfPart := front, back, part*.6
	if s := c.TVOS.TopShelf; s != nil {
		if shelfFront, shelfBack, shelfPart, err = c.tvLayers("tvos.topShelf", s, .42); err != nil {
			return err
		}
	}
	brand := filepath.Join(catalog, tvBrandAsset+".brandassets")
	type asset struct {
		Filename string `json:"filename"`
		Idiom    string `json:"idiom"`
		Role     string `json:"role"`
		Size     string `json:"size"`
	}
	var assets []asset
	for _, a := range []struct {
		name, role string
		w, h       int
		scales     []int
	}{
		{"App Icon", "primary-app-icon", 400, 240, []int{1, 2}},
		{"App Icon - App Store", "primary-app-icon", 1280, 768, []int{1}},
	} {
		dir := filepath.Join(brand, a.name+".imagestack")
		// The first layer is the front, the last the back, which must be
		// opaque.
		var layers []map[string]string
		for _, l := range []struct {
			name string
			draw func(w, h int) image.Image
		}{
			{"Front", func(w, h int) image.Image { return tvPicture(w, h, color.NRGBA{}, front, part) }},
			{"Back", func(w, h int) image.Image { return tvPicture(w, h, back, nil, 0) }},
		} {
			set := filepath.Join(dir, l.name+".imagestacklayer")
			layers = append(layers, map[string]string{"filename": l.name + ".imagestacklayer"})
			if err := writeAssetSet(set, assetContents, "", nil); err != nil {
				return err
			}
			if err := writeTVImages(filepath.Join(set, "Content.imageset"), a.w, a.h, a.scales, l.draw); err != nil {
				return err
			}
		}
		contents, err := json.Marshal(map[string]any{"layers": layers, "info": json.RawMessage(assetInfo)})
		if err != nil {
			return err
		}
		if err := writeAssetSet(dir, string(contents), "", nil); err != nil {
			return err
		}
		assets = append(assets, asset{a.name + ".imagestack", "tv", a.role, fmt.Sprintf("%dx%d", a.w, a.h)})
	}
	for _, s := range []struct {
		name, role string
		w          int
	}{{tvShelfAsset, "top-shelf-image", 1920}, {tvShelfAsset + " Wide", "top-shelf-image-wide", 2320}} {
		err := writeTVImages(filepath.Join(brand, s.name+".imageset"), s.w, 720, []int{1, 2}, func(w, h int) image.Image {
			return tvPicture(w, h, shelfBack, shelfFront, shelfPart)
		})
		if err != nil {
			return err
		}
		assets = append(assets, asset{s.name + ".imageset", "tv", s.role, fmt.Sprintf("%dx720", s.w)})
	}
	contents, err := json.Marshal(map[string]any{"assets": assets, "info": json.RawMessage(assetInfo)})
	if err != nil {
		return err
	}
	if err := writeAssetSet(brand, string(contents), "", nil); err != nil {
		return err
	}
	return writeAssetSet(catalog, assetContents, "", nil)
}

// tvLayers reads what the picture i, the setting key, is drawn from: its
// front without what is clear around it, its color, and how much of the
// height the front takes, part unless it says.
func (c *Config) tvLayers(key string, i *TVOSIcon, part float64) (image.Image, color.NRGBA, float64, error) {
	raw, err := os.ReadFile(c.path(i.Front))
	if err != nil {
		return nil, color.NRGBA{}, 0, fmt.Errorf("%s.front: %w", key, err)
	}
	front, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, color.NRGBA{}, 0, fmt.Errorf("%s.front %s must be a PNG: %w", key, i.Front, err)
	}
	rgb, err := parseHexColor(i.Background)
	if err != nil {
		return nil, color.NRGBA{}, 0, fmt.Errorf("%s.background: %w", key, err)
	}
	if i.Scale != 0 {
		part = i.Scale
	}
	return inkOf(front), color.NRGBA{rgb[0], rgb[1], rgb[2], 255}, part, nil
}

// inkOf is img without what is clear around it, or img, all of it clear.
func inkOf(img image.Image) image.Image {
	var ink image.Rectangle
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a != 0 {
				ink = ink.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	if s, ok := img.(interface {
		SubImage(image.Rectangle) image.Image
	}); ok && !ink.Empty() {
		return s.SubImage(ink)
	}
	return img
}

// writeTVImages writes an image set of w by h points, drawn at each scale.
func writeTVImages(dir string, w, h int, scales []int, paint func(w, h int) image.Image) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	var images []map[string]string
	for _, s := range scales {
		var b bytes.Buffer
		if err := png.Encode(&b, paint(w*s, h*s)); err != nil {
			return err
		}
		name := fmt.Sprintf("image@%dx.png", s)
		if err := os.WriteFile(filepath.Join(dir, name), b.Bytes(), 0o644); err != nil {
			return err
		}
		images = append(images, map[string]string{"filename": name, "idiom": "tv", "scale": fmt.Sprintf("%dx", s)})
	}
	contents, err := json.Marshal(map[string]any{"images": images, "info": json.RawMessage(assetInfo)})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "Contents.json"), contents, 0o644)
}

// tvPicture is w by h pixels of back, with front in the middle, part of the
// height high, unless it is nil.
func tvPicture(w, h int, back color.NRGBA, front image.Image, part float64) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(back), image.Point{}, draw.Src)
	if front == nil {
		return img
	}
	b := front.Bounds()
	fh := int(float64(h) * part)
	fw := fh * b.Dx() / max(b.Dy(), 1)
	at := image.Rect(0, 0, fw, fh).Add(image.Pt((w-fw)/2, (h-fh)/2))
	xdraw.CatmullRom.Scale(img, at, front, b, draw.Over, nil)
	return img
}

// tvHostSources are the Swift files of the Apple TV app's host, of those of
// the iOS app's: MyGoHostTV has its own of some, by the same names, and the
// web views have no place in it.
func tvHostSources(host string, ios []string) []string {
	tv, _ := filepath.Glob(filepath.Join(host, "Sources", "MyGoHostTV", "*.swift"))
	own := map[string]bool{"WebWindow.swift": true}
	for _, f := range tv {
		own[filepath.Base(f)] = true
	}
	for _, f := range ios {
		if !own[filepath.Base(f)] {
			tv = append(tv, f)
		}
	}
	return tv
}

// buildTVOS builds the Apple TV app, as buildIOS does the iOS app.
func buildTVOS(c *Config, opts buildOptions, simulator bool) ([]string, error) {
	return buildApple(c.forTVOS(), opts, simulator, true)
}

// tvPlatforms are the platforms of the Apple TV app, true for the
// simulator's.
var tvPlatforms = map[string]bool{"tvos": false, "tvos/arm64": false, "tvos/simulator": true}

// tvExtensionTargets checks that the extensions were built for Apple TV, or
// for its simulator: iOS's have the same shape, and the system refuses them
// as the app is installed, saying little of why.
func tvExtensionTargets(exts []*iosExtension, simulator bool) error {
	want := map[bool]string{false: "AppleTVOS", true: "AppleTVSimulator"}[simulator]
	for _, e := range exts {
		raw, err := os.ReadFile(filepath.Join(e.src, "Info.plist"))
		if err != nil {
			return err
		}
		js, err := plistToJSON(raw)
		if err != nil {
			return err
		}
		var info struct{ CFBundleSupportedPlatforms []string }
		if err := json.Unmarshal(js, &info); err != nil {
			return err
		}
		if !stringsContain(info.CFBundleSupportedPlatforms, want) {
			return fmt.Errorf("tvos.extensions: %s was built for %v, not %s", e.name, info.CFBundleSupportedPlatforms, want)
		}
	}
	return nil
}
