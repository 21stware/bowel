package skingallery

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func repoSchema(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("../../skins/schema.json")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestEverySkinMatchesSchema: every skins/*/skin.json in the repository
// validates against skins/schema.json and passes the gallery's checks.
func TestEverySkinMatchesSchema(t *testing.T) {
	s, err := CompileSchema(repoSchema(t))
	if err != nil {
		t.Fatal(err)
	}
	dirs, _ := filepath.Glob("../../skins/*/skin.json")
	if len(dirs) < 2 {
		t.Fatalf("found %d packs; christmas and paper at least", len(dirs))
	}
	for _, p := range dirs {
		dir := filepath.Dir(p)
		t.Run(filepath.Base(dir), func(t *testing.T) {
			if _, fs := Check(dir, "", s, nil); len(fs) > 0 {
				t.Errorf("%s:\n%v", dir, fs)
			}
		})
	}
}

// TestSchemaRejects: the schema catches the mistakes AGENTS.md warns of.
func TestSchemaRejects(t *testing.T) {
	s, err := CompileSchema(repoSchema(t))
	if err != nil {
		t.Fatal(err)
	}
	base, _ := os.ReadFile("../../skins/paper/skin.json")
	cases := map[string]func(m map[string]any){
		"format 2":       func(m map[string]any) { m["format"] = 2 },
		"bad id":         func(m map[string]any) { m["id"] = "Paper Skin" },
		"no en name":     func(m map[string]any) { delete(m["names"].(map[string]any), "en") },
		"unknown key":    func(m map[string]any) { m["colour"] = "#fff" },
		"short hex":      func(m map[string]any) { m["accent"] = "#fff" },
		"missing token":  func(m map[string]any) { delete(m["light"].(map[string]any), "mute") },
		"no palette":     func(m map[string]any) { delete(m, "light"); delete(m, "dark") },
		"clashing color": func(m map[string]any) { m["colors"] = map[string]any{"ink": "#000000"} },
		"css expression": func(m map[string]any) {
			m["surfaces"] = surf(map[string]any{"kind": "circle", "at": []any{"calc(50%)", 0}, "r": 3})
		},
		"unknown kind":    func(m map[string]any) { m["surfaces"] = surf(map[string]any{"kind": "blur", "r": 3}) },
		"field of a kind": func(m map[string]any) { m["surfaces"] = surf(map[string]any{"kind": "circle", "r": 3, "d": "M0 0"}) },
		"dense particles": func(m map[string]any) {
			m["surfaces"] = surf(map[string]any{"kind": "particles", "density": 200, "shapes": []any{"dot"}})
		},
		"remote image": func(m map[string]any) {
			m["surfaces"] = surf(map[string]any{"kind": "image", "src": "https://x.test/a.png"})
		},
		"parent image": func(m map[string]any) { m["surfaces"] = surf(map[string]any{"kind": "image", "src": "../a.png"}) },
		"own particle": func(m map[string]any) {
			m["surfaces"] = surf(map[string]any{"kind": "particles", "density": 4000, "shapes": []any{"heart"}})
		},
	}
	for name, edit := range cases {
		var m map[string]any
		json.Unmarshal(base, &m)
		edit(m)
		b, _ := json.Marshal(m)
		if fs := SchemaFindings(s, b); len(fs) == 0 {
			t.Errorf("%s: passes", name)
		}
	}
	var m map[string]any
	json.Unmarshal(base, &m)
	m["surfaces"] = surf(map[string]any{"kind": "grid", "step": 24, "width": 1, "color": "$hair", "major": map[string]any{"every": 4, "color": "$hair@1.5"}})
	b, _ := json.Marshal(m)
	if fs := SchemaFindings(s, b); len(fs) == 0 || !strings.Contains(fs.Error(), "surfaces") {
		t.Errorf("alpha above 1 passes, or is reported away from its field: %v", fs)
	}
}

func surf(item map[string]any) map[string]any {
	return map[string]any{"window": map[string]any{"layers": []any{map[string]any{"motion": "static", "items": []any{item}}}}}
}

// TestSchemaDescribesEveryField: agents read the descriptions, so every
// property the schema declares says what it is.
func TestSchemaDescribesEveryField(t *testing.T) {
	var doc any
	if err := json.Unmarshal(repoSchema(t), &doc); err != nil {
		t.Fatal(err)
	}
	var walk func(v any, where string)
	walk = func(v any, where string) {
		switch v := v.(type) {
		case map[string]any:
			if props, ok := v["properties"].(map[string]any); ok {
				for k, p := range props {
					pm, _ := p.(map[string]any)
					_, hasDesc := pm["description"]
					_, isConst := pm["const"]
					if !hasDesc && !(k == "kind" && isConst) {
						t.Errorf("%s.%s has no description", where, k)
					}
				}
			}
			for k, c := range v {
				walk(c, where+"/"+k)
			}
		case []any:
			for _, c := range v {
				walk(c, where)
			}
		}
	}
	walk(doc, "#")
}

// TestSchemaAcceptsEngineChanges: what the engines settled while porting
// the built-in skins (docs/skin-format.md, "Changes") validates.
func TestSchemaAcceptsEngineChanges(t *testing.T) {
	s, err := CompileSchema(repoSchema(t))
	if err != nil {
		t.Fatal(err)
	}
	base, _ := os.ReadFile("../../skins/paper/skin.json")
	items := []map[string]any{
		{"kind": "scatter", "id": "patches", "seed": 100, "density": 45000, "item": map[string]any{"kind": "glow", "r": map[string]any{"rand": []any{30, 100}}, "color": "#ffffff@0.1"}},
		{"kind": "scatter", "density": 77000, "count": 0, "region": map[string]any{"rect": []any{0, "25%", "50%", "100%"}}, "item": map[string]any{"kind": "circle", "r": 2, "fill": "$ink"}},
		{"kind": "path", "d": "M0 0L1 1", "stroke": "$hair", "width": 0, "scale": []any{"100%", "100%"}},
		{"kind": "glow", "at": []any{"50%", "50%"}, "r": "%min 40", "color": "$accent@0.1", "when": map[string]any{"maxWidth": 700, "minHeight": 300}},
		{"kind": "dots", "step": 6, "r": 1.5, "color": "$hair", "center": []any{"100%", "100%"}, "reach": "%max 60"},
		{"kind": "grain", "amount": 520, "color": "$mute@0.1"},
		{"kind": "rect", "at": []any{0, 0}, "size": []any{8, 14}, "fill": "$ink", "alpha": map[string]any{"blink": []any{1, 0}}},
		{"kind": "ridge", "edge": "bottom", "points": []any{[]any{0, "10%"}, []any{1, 20}}, "fill": "$paper2"},
	}
	for _, it := range items {
		var m map[string]any
		json.Unmarshal(base, &m)
		m["surfaces"] = surf(it)
		b, _ := json.Marshal(m)
		if fs := SchemaFindings(s, b); len(fs) > 0 {
			t.Errorf("%v:\n%v", it["kind"], fs)
		}
	}
}
