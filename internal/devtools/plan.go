package devtools

// A change worked out before it is written: Plan reads the files and says
// what each will become, and Commit writes exactly that. Apply, Direct and
// Undo are Plan then Commit, so what a preview shows is what is written.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/oboo/moho/internal/i18n"
)

// FileChange is one file a change rewrites, as it is and as it will be.
type FileChange struct {
	File   string `json:"file"` // as a person reads it: ~/.zshenv
	Before string `json:"before"`
	After  string `json:"after"`
	path   string
	mode   os.FileMode
}

// Change is what one kind does to one tool. No files: nothing to write.
type Change struct {
	ID    string       `json:"id"`
	Kind  string       `json:"kind"`
	Files []FileChange `json:"files"`
	// What written.json will say afterwards.
	remember, forget bool
}

// ErrChanged: a file was changed after the plan read it.
var ErrChanged = errors.New(i18n.T("文件在预览之后被改过，请重新查看", "The file changed after the preview; look again"))

// Plan works out what a kind (KindApply, KindUpdate, KindDirect,
// KindUndo) does to a tool, writing nothing.
func Plan(o Options, id, kind string) (Change, error) {
	switch kind {
	case KindApply, KindUpdate:
		return o.planApply(id)
	case KindDirect:
		return o.planDirect(id)
	case KindUndo:
		return o.planUndo(id)
	}
	return Change{}, fmt.Errorf("devtools: unknown change %q", kind)
}

// Commit writes a change, refusing if a file is no longer what the plan
// read: the preview would not be what is written.
func Commit(o Options, c Change) error {
	for _, f := range c.Files {
		now, err := read(f.path)
		if err != nil {
			return err
		}
		if now != f.Before {
			return fmt.Errorf("%s: %w", f.File, ErrChanged)
		}
	}
	return o.commit(c)
}

func (o Options) commit(c Change) error {
	for _, f := range c.Files {
		if err := write(f.path, f.After, f.mode); err != nil {
			return err
		}
	}
	switch {
	case c.remember:
		return o.remember(c.ID)
	case c.forget:
		return o.forget(c.ID)
	}
	return nil
}

// file adds rel's change to c, unless it changes nothing.
func (o Options) file(c *Change, rel, before, after string, mode os.FileMode) {
	if before == after {
		return
	}
	c.Files = append(c.Files, FileChange{File: "~/" + rel, Before: before, After: after, path: o.path(rel), mode: mode})
}

func (o Options) planBlock(c *Change, rel string, place func(string, []string) string, lines []string, mode os.FileMode) error {
	text, err := read(o.path(rel))
	if err != nil {
		return err
	}
	o.file(c, rel, text, place(strip(text), lines), mode)
	return nil
}

func (o Options) planApply(id string) (Change, error) {
	c := Change{ID: id, Kind: KindApply}
	if !Supported() {
		return c, errUnsupported
	}
	switch id {
	case Dockerd:
		text, err := read(o.path(colimaConfig))
		if err != nil {
			return c, err
		}
		out, err := setColimaProxies(text, o.colimaBlock())
		if err != nil {
			return c, err
		}
		var f colimaFile
		if err := yaml.Unmarshal([]byte(out), &f); err != nil {
			return c, fmt.Errorf("colima.yaml: %w", err)
		}
		o.file(&c, colimaConfig, text, out, 0o644)
		c.remember = true
		return c, nil
	case Containers:
		text, err := read(o.path(dockerConfig))
		if err != nil {
			return c, err
		}
		m, err := o.readDockerConfig()
		if err != nil {
			return c, err
		}
		if _, ours := o.loadWritten()[id]; !ours && containerValue(m) != "" {
			return c, fmt.Errorf("~/%s already has its own proxies", dockerConfig)
		}
		raw, err := json.Marshal(map[string]containerProxy{"default": o.containerProxies()})
		if err != nil {
			return c, err
		}
		m["proxies"] = raw
		out, err := dockerConfigText(m)
		if err != nil {
			return c, err
		}
		o.file(&c, dockerConfig, text, out, 0o600)
		c.remember = true
		return c, nil
	case Shell:
		rel := o.shellRel()
		if rel == "" {
			return c, errors.New(i18n.T("Bowel 只会接入 zsh 和 bash 的终端环境", "Bowel only connects the terminals of zsh and bash"))
		}
		if o.netcat() == "" && o.shell() != "bash" {
			return c, errNoNetcat()
		}
		return c, o.planBlock(&c, rel, appended, o.shellBlock(), 0o644)
	case GitSSH:
		if o.netcat() == "" {
			return c, errNoNetcat()
		}
		// At the top: ssh takes the first value it meets.
		return c, o.planBlock(&c, sshFile, prepended, o.sshBlock(), 0o600)
	}
	return c, fmt.Errorf("devtools: %s has no proxy setting of its own", id)
}

func (o Options) planDirect(id string) (Change, error) {
	c := Change{ID: id, Kind: KindDirect}
	if id != GitHTTPS {
		return c, fmt.Errorf("devtools: %s cannot be made direct", id)
	}
	return c, o.planBlock(&c, gitFile, appended, directBlock(), 0o644)
}

func (o Options) planUndo(id string) (Change, error) {
	c := Change{ID: id, Kind: KindUndo}
	switch id {
	case Dockerd:
		text, err := read(o.path(colimaConfig))
		if err != nil {
			return c, err
		}
		if _, ours := o.loadWritten()[id]; !ours && block(text) == nil {
			return c, nil
		}
		o.file(&c, colimaConfig, text, dropColimaProxies(text), 0o644)
		c.forget = true
		return c, nil
	case Containers:
		if _, ours := o.loadWritten()[id]; !ours {
			return c, nil
		}
		text, err := read(o.path(dockerConfig))
		if err != nil {
			return c, err
		}
		m, err := o.readDockerConfig()
		if err != nil {
			return c, err
		}
		if _, ok := m["proxies"]; ok {
			delete(m, "proxies")
			out, err := dockerConfigText(m)
			if err != nil {
				return c, err
			}
			o.file(&c, dockerConfig, text, out, 0o600)
		}
		c.forget = true
		return c, nil
	}
	// Whatever shell is the user's now, a block in the other's file is
	// bowel's too.
	rels := map[string][]string{Shell: {shellFile, bashFile}, GitHTTPS: {gitFile}, GitSSH: {sshFile}}[id]
	if rels == nil {
		return c, fmt.Errorf("devtools: unknown tool %s", id)
	}
	for _, rel := range rels {
		text, err := read(o.path(rel))
		if err != nil {
			return c, err
		}
		o.file(&c, rel, text, strip(text), 0o644)
	}
	return c, nil
}

func dockerConfigText(m map[string]json.RawMessage) (string, error) {
	b, err := json.MarshalIndent(m, "", "\t")
	if err != nil {
		return "", err
	}
	return string(b) + "\n", nil
}

// ---- The difference, line by line ----

// DiffLine is a line of a diff: Op is ' ' (kept), '-', '+', or '…' for
// kept lines left out between two changes.
type DiffLine struct {
	Op   rune   `json:"op"`
	Text string `json:"text"`
}

// Diff is what the change does to the file, with ctx unchanged lines
// around each change.
func (f FileChange) Diff(ctx int) []DiffLine {
	return diffLines(splitLines(f.Before), splitLines(f.After), ctx)
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// maxCells bounds the table of the middle part's longest common
// subsequence; past it the middle is shown as all removed, then all added.
const maxCells = 4 << 20

func diffLines(a, b []string, ctx int) []DiffLine {
	// What is the same at either end is kept as it is; the middle is
	// matched by the longest common subsequence.
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	var all []DiffLine
	for _, l := range a[:pre] {
		all = append(all, DiffLine{' ', l})
	}
	all = append(all, middle(a[pre:len(a)-suf], b[pre:len(b)-suf])...)
	for _, l := range a[len(a)-suf:] {
		all = append(all, DiffLine{' ', l})
	}
	return hunks(all, ctx)
}

func middle(a, b []string) []DiffLine {
	var out []DiffLine
	if len(a)*len(b) > maxCells {
		for _, l := range a {
			out = append(out, DiffLine{'-', l})
		}
		for _, l := range b {
			out = append(out, DiffLine{'+', l})
		}
		return out
	}
	// lcs[i][j] is the longest common subsequence of a[i:] and b[j:].
	w := len(b) + 1
	lcs := make([]int, (len(a)+1)*w)
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i*w+j] = lcs[(i+1)*w+j+1] + 1
			} else {
				lcs[i*w+j] = max(lcs[(i+1)*w+j], lcs[i*w+j+1])
			}
		}
	}
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		switch {
		case a[i] == b[j]:
			out = append(out, DiffLine{' ', a[i]})
			i, j = i+1, j+1
		case lcs[(i+1)*w+j] >= lcs[i*w+j+1]:
			out = append(out, DiffLine{'-', a[i]})
			i++
		default:
			out = append(out, DiffLine{'+', b[j]})
			j++
		}
	}
	for ; i < len(a); i++ {
		out = append(out, DiffLine{'-', a[i]})
	}
	for ; j < len(b); j++ {
		out = append(out, DiffLine{'+', b[j]})
	}
	return out
}

// hunks keeps the changed lines and ctx kept lines around each, with one
// '…' where kept lines are left out.
func hunks(all []DiffLine, ctx int) []DiffLine {
	keep := make([]bool, len(all))
	for i, l := range all {
		if l.Op == ' ' {
			continue
		}
		for k := max(0, i-ctx); k <= min(len(all)-1, i+ctx); k++ {
			keep[k] = true
		}
	}
	if !slices.Contains(keep, true) {
		return nil
	}
	var out []DiffLine
	gap := false
	for i, l := range all {
		if !keep[i] {
			gap = true
			continue
		}
		if gap {
			out = append(out, DiffLine{Op: '…'})
		}
		gap = false
		out = append(out, l)
	}
	if gap {
		out = append(out, DiffLine{Op: '…'})
	}
	return out
}
