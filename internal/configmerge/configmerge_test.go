package configmerge

import (
	"testing"

	"github.com/oboo/moho/internal/provider"
	"github.com/oboo/moho/internal/ruleset"
)

func ids(ps []provider.Provider) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.ID
	}
	return out
}

func TestProviders(t *testing.T) {
	local := []provider.Provider{{ID: "a", Name: "local-a"}, {ID: "b", Name: "local-b"}}
	localFiles := map[string][]byte{"a": []byte("A"), "b": []byte("B")}
	incoming := []provider.Provider{{ID: "b", Name: "file-b"}, {ID: "c", Name: "file-c"}}
	inFiles := map[string][]byte{"b": []byte("B2"), "c": []byte("C")}

	got, files := Providers(local, localFiles, incoming, inFiles, Compatible)
	if len(got) != 3 {
		t.Fatalf("compatible providers = %v", ids(got))
	}
	// Local b stays, the file's b does not overwrite it.
	for _, p := range got {
		if p.ID == "b" && p.Name != "local-b" {
			t.Fatalf("b was overwritten: %+v", p)
		}
	}
	if string(files["b"]) != "B" {
		t.Fatalf("b file overwritten: %q", files["b"])
	}
	if string(files["c"]) != "C" {
		t.Fatalf("c file missing: %q", files["c"])
	}

	got, files = Providers(local, localFiles, incoming, inFiles, Overwrite)
	if len(got) != 2 || string(files["b"]) != "B2" {
		t.Fatalf("overwrite providers = %v files=%v", ids(got), files)
	}
}

func TestRuleSets(t *testing.T) {
	local := map[string]ruleset.Meta{"x": {Count: 1}}
	localFiles := map[string][]byte{"x": []byte("X")}
	incoming := map[string]ruleset.Meta{"x": {Count: 2}, "y": {Count: 3}}
	inFiles := map[string][]byte{"x": []byte("X2"), "y": []byte("Y")}

	m, files := RuleSets(local, localFiles, incoming, inFiles, Compatible)
	if len(m) != 2 || m["x"].Count != 1 || string(files["x"]) != "X" || string(files["y"]) != "Y" {
		t.Fatalf("compatible rulesets = %v files=%v", m, files)
	}
	m, files = RuleSets(local, localFiles, incoming, inFiles, Overwrite)
	if len(m) != 2 || m["x"].Count != 2 || string(files["y"]) != "Y" {
		t.Fatalf("overwrite rulesets = %v files=%v", m, files)
	}
}
