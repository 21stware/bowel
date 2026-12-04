package skingallery

import (
	"encoding/json"
	"os"
	"regexp"
	"testing"
)

// TestAgentsSnippets: every snippet in skins/AGENTS.md is right. A block
// marked "json skin" is a whole skin.json; one marked "json patch" is
// top-level keys put into paper's.
func TestAgentsSnippets(t *testing.T) {
	doc, err := os.ReadFile("../../skins/AGENTS.md")
	if err != nil {
		t.Fatal(err)
	}
	s, err := CompileSchema(repoSchema(t))
	if err != nil {
		t.Fatal(err)
	}
	paper, _ := os.ReadFile("../../skins/paper/skin.json")
	blocks := regexp.MustCompile("(?s)```json (skin|patch)\n(.*?)```").FindAllSubmatch(doc, -1)
	if len(blocks) < 5 {
		t.Fatalf("%d snippets; the five worked ones at least", len(blocks))
	}
	for i, b := range blocks {
		body := b[2]
		if string(b[1]) == "patch" {
			var base, patch map[string]json.RawMessage
			json.Unmarshal(paper, &base)
			if err := json.Unmarshal(body, &patch); err != nil {
				t.Errorf("snippet %d: %v", i+1, err)
				continue
			}
			for k, v := range patch {
				base[k] = v
			}
			body, _ = json.Marshal(base)
		}
		if fs := SchemaFindings(s, body); len(fs) > 0 {
			t.Errorf("snippet %d (%s):\n%v", i+1, b[1], fs)
		}
	}
}
