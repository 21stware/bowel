package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/oboo/moho/internal/i18n"
)

// The App Store's screens (scripts/store-shots.sh photographs them in the
// simulator) open on an iPhone and on an iPad, in each language, on the page
// each is of.
func TestStoreScreens(t *testing.T) {
	asIOS(t)
	defer func(on bool) { tabletTest = on }(tabletTest)
	tabletTest = true
	defer i18n.Set(i18n.Lang())
	page := map[string]string{"3-activity": "activity", "4-providers": "providers"}
	for _, size := range [][2]float32{{402, 874}, {1032, 1376}} {
		for i, sc := range storeScenes {
			i18n.Set(i18n.Languages[i%len(i18n.Languages)])
			clear(phoneSheets)
			u := storeUI(sc.skin)
			tt := ui.NewTesterWith(u.view, size[0], size[1], ui.TesterOptions{Dark: sc.dark, ReduceMotion: true})
			phoneSettle(tt)
			if sc.open != nil {
				sc.open(u)
				phoneSettle(tt)
			}
			want := "home"
			if p := page[sc.name]; p != "" {
				want = p
			} else if sc.name == "2-groups" && size[0] > phoneWidth {
				want = "routes"
			}
			if got := u.page.Peek(); got != want {
				t.Errorf("%s, %g wide: at %q, want %q", sc.name, size[0], got, want)
			}
			noUntracked(t, tt)
			tt.Close()
		}
	}
}

// TestStoreListing holds the App Store's texts (mobile/ios/store) to what
// App Store Connect takes, and to what App Review refuses: a price, another
// system's name, another app's.
func TestStoreListing(t *testing.T) {
	files, _ := filepath.Glob("mobile/ios/store/listing.*.md")
	if len(files) != len(i18n.Languages) {
		t.Fatalf("%d listings, want one for each of the interface's %d languages", len(files), len(i18n.Languages))
	}
	limits := map[string]int{
		"Name": 30, "Subtitle": 30, "Promotional text": 170, "Keywords": 100, "Description": 4000,
		"Description, added for Apple TV": 4000, "Description, on Apple TV": 4000, "In-app purchases": 4000,
	}
	refused := regexp.MustCompile(`(?i)[$¥€£]\s?\d|\bfree\b|免费|免費|無料|android|windows|macos|shadowrocket|surge|quantumult|stash|loon`)
	iap := regexp.MustCompile(`(?m)^\| (com\.\S+) \| (.+?) \| (.+?) \|$`)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		got, whole := map[string]bool{}, 0
		for _, part := range strings.Split(string(b), "\n## ")[1:] {
			head, text, _ := strings.Cut(part, "\n")
			text = strings.TrimSpace(text)
			n := utf8.RuneCountInString(text)
			if head == "Keywords" {
				n = len(text) // counted in bytes
			}
			if limit, ok := limits[head]; !ok || n == 0 || n > limit {
				t.Errorf("%s: %s is %d long, of %d", f, head, n, limit)
			}
			if bad := refused.FindString(text); bad != "" {
				t.Errorf("%s: %s says %q", f, head, bad)
			}
			got[head] = true
			switch head {
			case "Description", "Description, added for Apple TV":
				whole += n + 2 // with an empty line between them
			case "In-app purchases":
				sold := map[string]bool{}
				for _, m := range iap.FindAllStringSubmatch(text, -1) {
					sold[m[1]] = true
					if name, about := utf8.RuneCountInString(m[2]), utf8.RuneCountInString(m[3]); name > 30 || about > 45 {
						t.Errorf("%s: %s has a name %d long, of 30, and a description %d, of 45", f, m[1], name, about)
					}
				}
				if len(sold) != 2 || !sold[managerProduct] || !sold[tvProduct] {
					t.Errorf("%s sells %v", f, sold)
				}
			}
		}
		if whole > limits["Description"] {
			t.Errorf("%s: the description is %d long with Apple TV's part, of %d", f, whole, limits["Description"])
		}
		if len(got) != len(limits) {
			t.Errorf("%s has %v", f, got)
		}
	}
}

// TestIOSPermissionTexts holds what iOS says when it asks for the camera or
// the local network to the interface's languages: a text in resources/ios for
// each, the English one also mygo.json's, for a system in any other language.
func TestIOSPermissionTexts(t *testing.T) {
	b, err := os.ReadFile("mygo.json")
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		IOS struct {
			InfoPlist map[string]any `json:"infoPlist"`
		} `json:"ios"`
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		t.Fatal(err)
	}
	asked := map[string]string{}
	for k, v := range cfg.IOS.InfoPlist {
		if text, ok := v.(string); ok && strings.HasSuffix(k, "UsageDescription") {
			asked[k] = text
		}
	}
	if len(asked) == 0 {
		t.Fatal("mygo.json asks for nothing on iOS")
	}
	folders := map[string]string{"zh": "zh-Hans", "zh-Hant": "zh-Hant", "en": "en", "ja": "ja"}
	line := regexp.MustCompile(`(?m)^"(\w+)" = "([^"]+)";$`)
	for _, lang := range i18n.Languages {
		f := filepath.Join("resources/ios", folders[lang]+".lproj", "InfoPlist.strings")
		b, err := os.ReadFile(f)
		if err != nil {
			t.Errorf("%s: %v", lang, err)
			continue
		}
		got := map[string]string{}
		for _, m := range line.FindAllStringSubmatch(string(b), -1) {
			got[m[1]] = m[2]
		}
		for k, text := range asked {
			if got[k] == "" || lang == "en" && got[k] != text {
				t.Errorf("%s says %q for %s, mygo.json %q", f, got[k], k, text)
			}
		}
		if len(got) != len(asked) {
			t.Errorf("%s has %d texts, mygo.json asks for %d", f, len(got), len(asked))
		}
	}
}
