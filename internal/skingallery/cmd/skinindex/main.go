// Command skinindex checks the packs in skins/ and builds the gallery that
// CI publishes under bowel.dev/skins/ (docs/skin-format.md, "The gallery").
//
//	go run ./internal/skingallery/cmd/skinindex -check            # PRs: schema and files of every pack
//	go run ./internal/skingallery/cmd/skinindex -out build/skins  # main: index.json, .sig, zips
//
// The index is signed with MYGO_UPDATER_PRIVATE_KEY, the release key that
// signs app updates; without it the build is refused unless -unsigned.
// -previews names a folder of previews/<id>/<surface>-<appearance>.png,
// copied into the output and listed in the index.
package main

import (
	"crypto/ed25519"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/oboo/moho/internal/skingallery"
)

func main() {
	skins := flag.String("skins", "skins", "the folder of packs, each skins/<id>/skin.json")
	out := flag.String("out", "", "where to write index.json, index.json.sig and packs/")
	previews := flag.String("previews", "", "a folder holding previews/<id>/<name>.png")
	check := flag.Bool("check", false, "only check every pack against the schema and the budgets")
	unsigned := flag.Bool("unsigned", false, "build without signing (local tries, never published)")
	flag.Parse()

	src, err := os.ReadFile(filepath.Join(*skins, "schema.json"))
	if err != nil {
		fail(err)
	}
	schema, err := skingallery.CompileSchema(src)
	if err != nil {
		fail(fmt.Errorf("skins/schema.json: %w", err))
	}
	b, err := skingallery.BuildIndex(*skins, *previews, schema, nil, time.Now())
	if err != nil {
		fail(err)
	}
	if *check {
		for _, e := range b.Index.Packs {
			fmt.Printf("ok %s %s (%d files, zip %d KB)\n", e.ID, e.Version, len(e.Files), e.ZipSize>>10)
		}
		return
	}
	if *out == "" {
		fail(fmt.Errorf("-out is required to build"))
	}
	var sig string
	if text := os.Getenv("MYGO_UPDATER_PRIVATE_KEY"); text != "" {
		k, err := skingallery.ParseKey(text)
		if err != nil || len(k) != ed25519.PrivateKeySize {
			fail(fmt.Errorf("MYGO_UPDATER_PRIVATE_KEY is not an Ed25519 private key in base64"))
		}
		key := ed25519.PrivateKey(k)
		sig = skingallery.Sign(key, b.JSON)
		// The app only trusts ReleaseKey: a build signed with any other key
		// would be published and then refused by every copy.
		pub, _ := skingallery.ParseKey(skingallery.ReleaseKey)
		if err := skingallery.Verify(pub, b.JSON, sig); err != nil {
			fail(fmt.Errorf("MYGO_UPDATER_PRIVATE_KEY is not the release key the app trusts (skingallery.ReleaseKey)"))
		}
	} else if !*unsigned {
		fail(fmt.Errorf("MYGO_UPDATER_PRIVATE_KEY is not set; pass -unsigned for a local build"))
	}
	if err := b.Write(*out, sig); err != nil {
		fail(err)
	}
	if *previews != "" {
		for _, e := range b.Index.Packs {
			for _, rel := range e.Previews {
				if err := copyFile(filepath.Join(*previews, rel), filepath.Join(*out, rel)); err != nil {
					fail(err)
				}
			}
		}
	}
	fmt.Printf("built %d packs into %s (signed: %v)\n", len(b.Index.Packs), *out, sig != "")
}

func copyFile(from, to string) error {
	if filepath.Clean(from) == filepath.Clean(to) {
		return nil
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	o, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(o, in); err != nil {
		o.Close()
		return err
	}
	return o.Close()
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "skinindex:", err)
	os.Exit(1)
}
