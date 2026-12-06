package main

import (
	"slices"
	"strings"
	"testing"
)

// Pasted text gives its package names whatever separates them: the
// Flutter app's lines, commas, another client's JSON.
func TestParsePackages(t *testing.T) {
	for text, want := range map[string][]string{
		"com.tencent.mm\ncom.eg.android.AlipayGphone\n":      {"com.tencent.mm", "com.eg.android.AlipayGphone"},
		"com.tencent.mm, com.tencent.mm,org.example_x.app2":  {"com.tencent.mm", "org.example_x.app2"},
		`{"mode":"bypass","packages":["com.a.b","com.c.d"]}`: {"com.a.b", "com.c.d"},
		"  \n\t":               nil,
		"hello world 42 1.2.3": nil,
		"com.android.chrome\r\ncom.google.android.youtube\r\n": {"com.android.chrome", "com.google.android.youtube"},
		"tv.danmaku.bili jp.naver.line.android":                {"tv.danmaku.bili", "jp.naver.line.android"},
	} {
		if got := parsePackages(text); !slices.Equal(got, want) {
			t.Errorf("parsePackages(%q) = %q, want %q", text, got, want)
		}
	}
}

// The copied text is the Flutter app's: sorted, one a line, and it pastes
// back as the same list.
func TestPackagesTextRoundTrip(t *testing.T) {
	ids := []string{"com.tencent.mm", "", "com.android.chrome", "com.tencent.mm"}
	text := packagesText(ids)
	if text != "com.android.chrome\ncom.tencent.mm" {
		t.Fatalf("packagesText = %q", text)
	}
	if got := parsePackages(text); !slices.Equal(got, []string{"com.android.chrome", "com.tencent.mm"}) {
		t.Errorf("pasted back: %q", got)
	}
	if packagesText(nil) != "" {
		t.Error("an empty list copies text")
	}
}

// Import adds or replaces as the Flutter app did: it asks only when the
// list has something and the paste brings something new.
func TestImportExcluded(t *testing.T) {
	had := []string{"com.a.x", "com.b.y"}
	got := []string{"com.b.y", "com.c.z"}
	if importAsks(nil, got) || importAsks(had, []string{"com.a.x"}) || !importAsks(had, got) {
		t.Error("importAsks: want a question only for something new on a list that has some")
	}
	if add := importExcluded(had, got, false); !slices.Equal(add, []string{"com.a.x", "com.b.y", "com.c.z"}) {
		t.Errorf("add: %q", add)
	}
	if rep := importExcluded(had, got, true); !slices.Equal(rep, got) {
		t.Errorf("replace: %q", rep)
	}
	if len(had) != 2 || had[0] != "com.a.x" {
		t.Errorf("had changed: %q", had)
	}
}

func TestImportedText(t *testing.T) {
	got := []string{"com.a.x", "com.not.here"}
	if s := importedText(got, nil); !strings.Contains(s, "2") || strings.Contains(s, "本机没有") {
		t.Errorf("apps unread: %q", s)
	}
	if s := importedText(got, []string{"com.a.x"}); !strings.Contains(s, "1 个本机没有") {
		t.Errorf("one missing: %q", s)
	}
}
