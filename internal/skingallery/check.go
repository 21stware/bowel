package skingallery

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/png" // DecodeConfig of a pack's images
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
	_ "golang.org/x/image/webp" // the same, for WebP
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

// Budgets from docs/skin-format.md, "Budgets (checked)".
const (
	MaxSkinJSON = 256 << 10
	MaxPack     = 2 << 20
	MaxImage    = 1 << 20
	MaxImagePx  = 2048
	MaxFiles    = 256
)

// Format is the highest skin.json format the app reads.
const Format = 1

var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,30}[a-z0-9]$`)

// ValidID says whether id can name a pack.
func ValidID(id string) bool { return idPattern.MatchString(id) }

// Meta is what this package reads of a skin.json: enough to list, index
// and install it. The engine reads the rest.
type Meta struct {
	Format  int               `json:"format"`
	ID      string            `json:"id"`
	Version string            `json:"version"`
	MinApp  string            `json:"minApp"`
	Author  string            `json:"author"`
	License string            `json:"license"`
	Names   map[string]string `json:"names"`
	Notes   map[string]string `json:"notes"`
	Tags    []string          `json:"tags"`
	Accent  string            `json:"accent"`
	Light   json.RawMessage   `json:"light"`
	Dark    json.RawMessage   `json:"dark"`
}

// Finding is one problem with a pack, as `bowel skin check` writes it:
// path.to.field: message.
type Finding struct {
	Path, Message string
}

func (f Finding) String() string {
	if f.Path == "" {
		return f.Message
	}
	return f.Path + ": " + f.Message
}

// Findings is every problem found; as an error it is them, one a line.
type Findings []Finding

func (fs Findings) Error() string {
	s := make([]string, len(fs))
	for i, f := range fs {
		s[i] = f.String()
	}
	return strings.Join(s, "\n")
}

// Checker is the skin engine's own check (skinpack.Check): contrast,
// references, budgets after expansion. It answers the findings, none when
// the pack is good.
type Checker func(dir string) []string

var english = message.NewPrinter(language.English)

var (
	schemaMu  sync.Mutex
	schemaSrc []byte
	schemaFor *jsonschema.Schema
)

// CompileSchema compiles skins/schema.json, once per distinct source.
func CompileSchema(src []byte) (*jsonschema.Schema, error) {
	schemaMu.Lock()
	defer schemaMu.Unlock()
	if schemaFor != nil && bytes.Equal(src, schemaSrc) {
		return schemaFor, nil
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(src))
	if err != nil {
		return nil, err
	}
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	if err := c.AddResource("schema.json", doc); err != nil {
		return nil, err
	}
	s, err := c.Compile("schema.json")
	if err != nil {
		return nil, err
	}
	schemaSrc, schemaFor = slices.Clone(src), s
	return s, nil
}

// SchemaFindings validates a skin.json against the schema, one finding per
// failing leaf.
func SchemaFindings(schema *jsonschema.Schema, skin []byte) Findings {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(skin))
	if err != nil {
		return Findings{{"skin.json", "not JSON: " + err.Error()}}
	}
	err = schema.Validate(doc)
	if err == nil {
		return nil
	}
	var ve *jsonschema.ValidationError
	if !errors.As(err, &ve) {
		return Findings{{"skin.json", err.Error()}}
	}
	var out Findings
	seen := map[string]bool{}
	var walk func(e *jsonschema.ValidationError)
	walk = func(e *jsonschema.ValidationError) {
		if len(e.Causes) == 0 {
			p := strings.Join(e.InstanceLocation, ".")
			msg := e.ErrorKind.LocalizedString(english)
			if !seen[p+msg] {
				seen[p+msg] = true
				out = append(out, Finding{p, msg})
			}
			return
		}
		for _, c := range e.Causes {
			walk(c)
		}
	}
	walk(ve)
	// A value that matches none of a field's forms reports every form's
	// complaint. Keep the deepest paths, which say what is wrong, and join
	// what each says: "got object, want number; or …".
	byPath := map[string][]string{}
	var paths []string
	for _, f := range out {
		if byPath[f.Path] == nil {
			paths = append(paths, f.Path)
		}
		byPath[f.Path] = append(byPath[f.Path], f.Message)
	}
	out = out[:0]
	for _, p := range paths {
		deeper := slices.ContainsFunc(paths, func(q string) bool { return q != p && (p == "" || strings.HasPrefix(q, p+".")) })
		if deeper {
			continue
		}
		msgs := byPath[p]
		if len(msgs) > 3 {
			msgs = append(msgs[:3], "…")
		}
		out = append(out, Finding{p, strings.Join(msgs, "; or ")})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	if len(out) > 20 {
		out = append(out[:20], Finding{"", fmt.Sprintf("… and %d more", len(out)-20)})
	}
	return out
}

// Check checks the pack in dir: the files a pack may hold and their
// budgets, skin.json's own fields, the schema when given, and the engine's
// check when given. want, when not empty, is the id the pack must have.
func Check(dir, want string, schema *jsonschema.Schema, engine Checker) (Meta, Findings) {
	var out Findings
	add := func(p, f string, a ...any) { out = append(out, Finding{p, fmt.Sprintf(f, a...)}) }

	var total int64
	var images []string
	files := 0
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil // .DS_Store and the like are not shipped
		}
		if d.Type()&fs.ModeSymlink != 0 {
			add(rel, "a link; a pack holds plain files")
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		files++
		total += info.Size()
		switch ext := strings.ToLower(path.Ext(rel)); {
		case rel == "skin.json":
			if info.Size() > MaxSkinJSON {
				add(rel, "%d KB; at most %d KB", info.Size()>>10, MaxSkinJSON>>10)
			}
		case ext == ".png" || ext == ".webp" || ext == ".svg":
			images = append(images, rel)
			if info.Size() > MaxImage {
				add(rel, "%d KB; an image is at most %d KB", info.Size()>>10, MaxImage>>10)
			}
		case rel == "README.md" || rel == "LICENSE" || rel == "LICENSE.md":
		default:
			add(rel, "not a file a pack may hold (skin.json, and PNG, WebP or SVG images)")
		}
		return nil
	})
	if err != nil {
		return Meta{}, append(out, Finding{"", err.Error()})
	}
	if files > MaxFiles {
		add("", "%d files; at most %d", files, MaxFiles)
	}
	if total > MaxPack {
		add("", "the pack is %d KB; at most %d KB", total>>10, MaxPack>>10)
	}
	for _, rel := range images {
		out = append(out, checkImage(filepath.Join(dir, filepath.FromSlash(rel)), rel)...)
	}

	raw, err := os.ReadFile(filepath.Join(dir, "skin.json"))
	if err != nil {
		return Meta{}, append(out, Finding{"skin.json", "missing"})
	}
	var m Meta
	if err := json.Unmarshal(raw, &m); err != nil {
		return Meta{}, append(out, Finding{"skin.json", "not JSON: " + err.Error()})
	}
	if m.Format > Format {
		add("format", "%d is newer than this app reads (%d)", m.Format, Format)
	}
	if !ValidID(m.ID) {
		add("id", "%q: [a-z0-9-], 2-32 characters", m.ID)
	}
	if base := filepath.Base(dir); want == "" && base != m.ID && ValidID(base) {
		add("id", "%q is not the folder's name, %q", m.ID, base)
	}
	if want != "" && m.ID != want {
		add("id", "%q; the gallery lists it as %q", m.ID, want)
	}
	if m.Names["zh"] == "" || m.Names["en"] == "" {
		add("names", "zh and en are required")
	}
	if schema != nil {
		out = append(out, SchemaFindings(schema, raw)...)
	}
	if engine != nil && len(out) == 0 {
		for _, l := range engine(dir) {
			p, msg, ok := strings.Cut(l, ": ")
			if !ok {
				p, msg = "", l
			}
			out = append(out, Finding{p, msg})
		}
	}
	return m, out
}

// svgDanger is what an SVG in a pack must not hold: anything that runs or
// reaches out. A pack is meant to be as safe as an image.
var svgDanger = regexp.MustCompile(`(?i)<\s*script|<\s*foreignObject|\bon[a-z]+\s*=|javascript:|(?:href|src)\s*=\s*["']\s*(?:https?:|//|data:text)|@import|url\(\s*["']?\s*(?:https?:|//)`)

func checkImage(p, rel string) Findings {
	f, err := os.Open(p)
	if err != nil {
		return Findings{{rel, err.Error()}}
	}
	defer f.Close()
	if strings.EqualFold(path.Ext(rel), ".svg") {
		b, err := os.ReadFile(p)
		if err != nil {
			return Findings{{rel, err.Error()}}
		}
		if loc := svgDanger.FindIndex(b); loc != nil {
			return Findings{{rel, fmt.Sprintf("holds %q: an SVG in a pack may not run scripts or load anything", b[loc[0]:loc[1]])}}
		}
		return nil
	}
	c, format, err := image.DecodeConfig(f)
	if err != nil {
		return Findings{{rel, "not a PNG or WebP that can be read: " + err.Error()}}
	}
	if want := strings.TrimPrefix(strings.ToLower(path.Ext(rel)), "."); format != want {
		return Findings{{rel, fmt.Sprintf("is a %s, named .%s", format, want)}}
	}
	if c.Width > MaxImagePx || c.Height > MaxImagePx {
		return Findings{{rel, fmt.Sprintf("%d×%d px; at most %d", c.Width, c.Height, MaxImagePx)}}
	}
	return nil
}
