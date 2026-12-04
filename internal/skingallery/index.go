// Package skingallery is the gallery of skin packs (docs/skin-format.md,
// "The gallery"): the signed index CI publishes under bowel.dev/skins/, and
// the packs an app downloads from it, checks, unpacks into
// <config>/skins/<id>/, lists, updates and removes.
//
// The packs are data only. Drawing them is the skin engine's work
// (internal/skinpack); this package reaches it through the Registry and
// Checker it is given, so that it neither knows nor needs the engine.
package skingallery

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
)

// IndexFormat is the version of index.json this package reads and writes.
const IndexFormat = 1

// ReleaseKey is the public half of the release key (updates.publicKey in
// mygo.json, MYGO_UPDATER_PRIVATE_KEY in CI) that signs the index. A test
// in the main package keeps the two equal.
const ReleaseKey = "swwtdEhMxc+h4Tt910EY87sEMQu3Oe3I+ZFScLiu4dE="

// DefaultIndexURL is where CI publishes the index.
const DefaultIndexURL = "https://bowel.dev/skins/index.json"

// Index is index.json: every pack the gallery offers.
type Index struct {
	Format    int     `json:"format"`
	Generated string  `json:"generated,omitempty"` // RFC 3339
	Packs     []Entry `json:"packs"`
}

// Entry is one pack in the index. URLs are relative to the index's own.
type Entry struct {
	ID       string            `json:"id"`
	Version  string            `json:"version"`
	MinApp   string            `json:"minApp"`
	Author   string            `json:"author,omitempty"`
	License  string            `json:"license,omitempty"`
	Names    map[string]string `json:"names"`
	Notes    map[string]string `json:"notes,omitempty"`
	Tags     []string          `json:"tags,omitempty"`
	Accent   string            `json:"accent,omitempty"`
	Dark     bool              `json:"dark,omitempty"`  // has a dark palette
	Light    bool              `json:"light,omitempty"` // has a light palette
	Zip      string            `json:"zip"`
	ZipSHA   string            `json:"zipSha256"`
	ZipSize  int64             `json:"zipSize"`
	Files    map[string]string `json:"files"` // path in the pack → sha256, hex
	Previews map[string]string `json:"previews,omitempty"`
}

// Name is the entry's name in lang, falling back to English.
func (e Entry) Name(lang string) string { return pick(e.Names, lang) }

// Note is the entry's note in lang, falling back to English.
func (e Entry) Note(lang string) string { return pick(e.Notes, lang) }

func pick(m map[string]string, lang string) string {
	if s := m[lang]; s != "" {
		return s
	}
	if s := m["en"]; s != "" {
		return s
	}
	return m["zh"]
}

// Sign signs index.json the way mygo signs an update: Ed25519 over the
// SHA-256 digest of the bytes, in base64. It is what index.json.sig holds.
func Sign(key ed25519.PrivateKey, index []byte) string {
	d := sha256.Sum256(index)
	return base64.StdEncoding.EncodeToString(ed25519.Sign(key, d[:]))
}

// ErrSignature is a signature that is not the release key's.
var ErrSignature = errors.New("the skin index is not signed with the release key")

// Verify checks sig, the text of index.json.sig, against index.
func Verify(pub ed25519.PublicKey, index []byte, sig string) error {
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(sig))
	d := sha256.Sum256(index)
	if err != nil || len(pub) != ed25519.PublicKeySize || !ed25519.Verify(pub, d[:], b) {
		return ErrSignature
	}
	return nil
}

// ParseKey decodes a base64 key: 32 bytes public, or 64 bytes private.
func ParseKey(s string) ([]byte, error) {
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil || (len(b) != ed25519.PublicKeySize && len(b) != ed25519.PrivateKeySize) {
		return nil, errors.New("not an Ed25519 key in base64")
	}
	return b, nil
}

func sha(b []byte) string {
	d := sha256.Sum256(b)
	return hex.EncodeToString(d[:])
}
