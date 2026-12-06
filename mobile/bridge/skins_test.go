package bridge

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/oboo/moho/internal/skingallery"
	"github.com/oboo/moho/skins"
)

// TestSkinCalls: the phone's gallery calls fetch a signed index, install a
// pack from it, list it and remove it, before the core is started.
func TestSkinCalls(t *testing.T) {
	schema, err := skingallery.CompileSchema(skins.Schema)
	if err != nil {
		t.Fatal(err)
	}
	built, err := skingallery.BuildIndex("../../skins", "", schema, nil, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	pub, priv, _ := ed25519.GenerateKey(nil)
	files := map[string][]byte{"index.json": built.JSON, "index.json.sig": []byte(skingallery.Sign(priv, built.JSON))}
	for k, v := range built.Zips {
		files[k] = v
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, ok := files[strings.TrimPrefix(r.URL.Path, "/skins/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(b)
	}))
	defer srv.Close()
	skinIndexOverride = true
	defer func() { skinIndexOverride = false }()

	dir := t.TempDir()
	args := func(id string) string {
		b, _ := json.Marshal(skinArgs{Dir: dir, AppVersion: "9.0.0", Builtin: map[string]string{"paper": "1.0.0"}, ID: id,
			IndexURL: srv.URL + "/skins/index.json", Key: base64.StdEncoding.EncodeToString(pub)})
		return string(b)
	}
	index := func() map[string]string {
		r, err := Call("skins.index", args(""))
		if err != nil {
			t.Fatal(err)
		}
		var v struct{ Packs []galleryPack }
		json.Unmarshal([]byte(r), &v)
		states := map[string]string{}
		for _, p := range v.Packs {
			states[p.ID] = p.State
		}
		return states
	}
	if s := index(); s["christmas"] != "install" || s["paper"] != "builtin" {
		t.Fatalf("states before install: %v", s)
	}
	r, err := Call("skins.install", args("christmas"))
	if err != nil {
		t.Fatal(err)
	}
	var got struct{ ID, Version, Dir string }
	json.Unmarshal([]byte(r), &got)
	if got.Dir != filepath.Join(dir, "christmas") {
		t.Fatalf("install returned %s", r)
	}
	if _, err := os.Stat(filepath.Join(got.Dir, "skin.json")); err != nil {
		t.Fatal(err)
	}
	if s := index(); s["christmas"] != "installed" {
		t.Fatalf("states after install: %v", s)
	}
	r, _ = Call("skins.installed", args(""))
	if !strings.Contains(r, `"id":"christmas"`) {
		t.Fatalf("installed: %s", r)
	}
	if _, err := Call("skins.install", args("nope")); err == nil {
		t.Fatal("installed a pack that is not in the index")
	}
	if _, err := Call("skins.remove", args("paper")); err == nil {
		t.Fatal("removed a built-in pack")
	}
	if _, err := Call("skins.remove", args("christmas")); err != nil {
		t.Fatal(err)
	}
	if r, _ := Call("skins.installed", args("")); r != "[]" {
		t.Fatalf("installed after remove: %s", r)
	}

	// A forged index is refused.
	files["index.json.sig"] = []byte(skingallery.Sign(ed25519.NewKeyFromSeed(make([]byte, 32)), built.JSON))
	if _, err := Call("skins.index", args("")); err == nil {
		t.Fatal("accepted an index signed with another key")
	}
	// A relative folder is refused.
	if _, err := Call("skins.installed", `{"dir":"skins"}`); err == nil {
		t.Fatal("accepted a relative dir")
	}
}
