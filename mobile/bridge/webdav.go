package bridge

// Backing the configuration up to a WebDAV server, and restoring it from
// there: the same file the desktop's 导出/导入 uses (internal/backup), sent
// with WebDAV (internal/webdav). The settings, the providers and the rule
// sets travel; what belongs to the phone stays.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/oboo/moho/internal/backup"
	"github.com/oboo/moho/internal/configmerge"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/provider"
	"github.com/oboo/moho/internal/ruleset"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/webdav"
)

const webdavFileName = "webdav.json"

// webdavSettings is where the configuration is backed up, as kept in
// webdav.json beside the other settings.
type webdavSettings struct {
	URL            string `json:"url"`
	User           string `json:"user"`
	Password       string `json:"password"`
	Dir            string `json:"dir"`
	BackupPassword string `json:"backupPassword"` // seals the uploaded file; "" leaves it plain
	AutoMinutes    int    `json:"autoMinutes"`    // 0: only when the user asks
	// CredPair binds Password to the URL+user it was saved for, so a saved
	// secret is never silently reused against a different server.
	CredPair string `json:"credPair"`
	// ClearBackupPassword asks saveWebdav to drop the saved backup-file
	// password; a blank one otherwise keeps what is saved.
	ClearBackupPassword bool `json:"clearBackupPassword"`
}

// webdavData is what the settings page sees: no secrets, and whether each
// one is set.
type webdavData struct {
	URL               string `json:"url"`
	User              string `json:"user"`
	Dir               string `json:"dir"`
	AutoMinutes       int    `json:"autoMinutes"`
	HasPassword       bool   `json:"hasPassword"`
	HasBackupPassword bool   `json:"hasBackupPassword"`
	CanUndo           bool   `json:"canUndo"`
}

func (x *bridge) webdavPath() string { return filepath.Join(x.dir, webdavFileName) }

// readWebdav reads the saved server, the zero value when there is none.
func (x *bridge) readWebdav() webdavSettings {
	var c webdavSettings
	b, err := os.ReadFile(x.webdavPath())
	if err != nil {
		return c
	}
	if json.Unmarshal(b, &c) != nil {
		return webdavSettings{}
	}
	return c
}

// credPair is what a password is bound to: the endpoint and account it was
// entered for.
func credPair(urlStr, user string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(urlStr) + "\x00" + user))
	return hex.EncodeToString(sum[:])
}

// saveWebdav keeps c for the next run. A blank password keeps the saved one,
// but only while the endpoint and account stay the same: a password entered
// for one server is not one to send to another. Changing either without a
// password therefore drops it, rather than refusing the change — the page
// saves one field at a time, so a refusal would leave the change unmade.
func (x *bridge) saveWebdav(c webdavSettings) error {
	if strings.TrimSpace(c.URL) != "" {
		if err := webdav.ValidateURL(c.URL); err != nil {
			return err
		}
	}
	old := x.readWebdav()
	if c.Password != "" {
		c.CredPair = credPair(c.URL, c.User)
	} else if old.Password != "" && old.CredPair != credPair(c.URL, c.User) {
		c.Password, c.CredPair = "", ""
	} else {
		c.Password = old.Password
		c.CredPair = old.CredPair
	}
	// A blank backup-file password keeps the saved one; the clear flag drops it.
	if c.ClearBackupPassword {
		c.BackupPassword = ""
	} else if c.BackupPassword == "" {
		c.BackupPassword = old.BackupPassword
	}
	c.ClearBackupPassword = false
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := x.webdavPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, x.webdavPath())
}

// webdavData is the saved server for the page to show.
func (x *bridge) webdavData() webdavData {
	c := x.readWebdav()
	_, undoErr := os.Stat(x.undoPath())
	return webdavData{URL: c.URL, User: c.User, Dir: c.Dir, AutoMinutes: c.AutoMinutes, HasPassword: c.Password != "", HasBackupPassword: c.BackupPassword != "", CanUndo: undoErr == nil}
}

// davClient is the app's transport, but never following redirects.
func (x *bridge) davClient() *http.Client {
	var tr http.RoundTripper
	if hc := x.httpClient(); hc != nil {
		tr = hc.Transport
	}
	return webdav.Client(tr)
}

func (x *bridge) davConfig(c webdavSettings) webdav.Config {
	return webdav.Config{URL: c.URL, User: c.User, Password: c.Password, Dir: c.Dir}
}

// ruleSetIDs are the rule sets s's services name.
func ruleSetIDs(s settings.Settings) map[string]bool {
	ids := map[string]bool{}
	for _, sv := range s.Routing.Services {
		if sv.Source != "" {
			ids[sv.ID] = true
		}
	}
	return ids
}

// configBundle is the configuration as it is now, the same file the desktop
// writes, so either end can restore the other.
func (x *bridge) configBundle() (backup.Bundle, error) {
	s := x.set.Get()
	b := backup.Bundle{Manifest: backup.Manifest{Version: x.version, OS: runtime.GOOS, CreatedAt: time.Now().UTC().Truncate(time.Second)}}
	var err error
	if b.Settings, err = json.MarshalIndent(settings.Portable(s), "", "  "); err != nil {
		return b, err
	}
	items, files := x.store.Snapshot()
	if b.Providers, err = json.MarshalIndent(items, "", "  "); err != nil {
		return b, err
	}
	b.ProviderFiles = files
	meta, sets := x.ruleSets.Snapshot(ruleSetIDs(s))
	if b.RuleSets, err = json.MarshalIndent(meta, "", "  "); err != nil {
		return b, err
	}
	b.RuleSetFiles = sets
	return b, nil
}

// webdavBackup uploads the configuration now and says what it did: the name
// of the copy and its size, or "" when the server already held it.
func (x *bridge) webdavBackup(ctx context.Context) (string, int, error) {
	c := x.readWebdav()
	if strings.TrimSpace(c.URL) == "" {
		return "", 0, errors.New(i18n.T("还没有设置 WebDAV", "WebDAV is not set up yet"))
	}
	if err := webdav.ValidateURL(c.URL); err != nil {
		return "", 0, err
	}
	// Held while uploading: a restore in the middle of it would change the
	// configuration this one is snapshotting.
	x.webdavOp.Lock()
	defer x.webdavOp.Unlock()
	b, err := x.configBundle()
	if err != nil {
		return "", 0, err
	}
	data, err := backup.Encode(b, c.BackupPassword)
	if err != nil {
		return "", 0, err
	}
	if len(data) > webdav.MaxBody {
		return "", 0, errors.New(i18n.T("配置太大，无法上传 WebDAV", "The configuration is too big to upload"))
	}
	cl := x.davClient()
	wc := x.davConfig(c)
	// Nothing changed: uploading again would only add another copy of the
	// same configuration. The files themselves always differ — each carries
	// the time it was written, and a sealed one a fresh salt and nonce — so
	// what is compared is what they hold. No name says nothing was uploaded.
	if old, err := webdav.Get(cl, wc, "latest."+backup.Ext); err == nil && backup.Holds(old, c.BackupPassword, b) {
		return "", 0, nil
	}
	name := "bowel-" + time.Now().Format("20060102-150405.000000000") + "." + backup.Ext
	if err := webdav.Put(cl, wc, name, data); err != nil {
		return "", 0, err
	}
	// latest last: only once the timestamped copy is safely up.
	if err := webdav.Put(cl, wc, "latest."+backup.Ext, data); err != nil {
		return "", 0, err
	}
	pruneRemote(cl, wc)
	return name, len(data), nil
}

// keepBackups is how many timestamped copies stay in the folder.
const keepBackups = 20

// pruneRemote drops the oldest timestamped copies beyond keepBackups. A
// server that will not list or delete is not a failed backup: the copy just
// uploaded is up, and the folder can be tidied by hand.
func pruneRemote(cl *http.Client, c webdav.Config) {
	names, err := webdav.List(cl, c)
	if err != nil {
		return
	}
	var stamps []string
	for _, n := range names {
		if strings.HasPrefix(n, "bowel-") && strings.HasSuffix(n, "."+backup.Ext) {
			stamps = append(stamps, n)
		}
	}
	if len(stamps) <= keepBackups {
		return
	}
	// The names carry the time, so sorting them by name is sorting by age.
	sort.Strings(stamps)
	for _, n := range stamps[:len(stamps)-keepBackups] {
		_ = webdav.Delete(cl, c, n)
	}
}

// undoPath is where the configuration as it was before the last import is
// kept, for undoing it. It is not sealed: it never leaves the device.
func (x *bridge) undoPath() string { return filepath.Join(x.dir, "undo."+backup.Ext) }

// undoImport puts the configuration back as it was before the last import.
// Undoing twice is the import again, as on the desktop.
func (x *bridge) undoImport(ctx context.Context) error {
	path := x.undoPath()
	data, err := os.ReadFile(path)
	if err != nil {
		return errors.New(i18n.T("没有可以撤销的导入", "There is no import to undo"))
	}
	return x.importBundle(ctx, data, "", string(configmerge.Overwrite))
}

// keepRuleSets clears out the files of sets no service names any more.
func (x *bridge) keepRuleSets() {
	ids := map[string]bool{}
	for _, sv := range x.set.Get().Routing.Services {
		if sv.Source != "" {
			ids[sv.ID] = true
		}
	}
	x.ruleSets.Keep(ids)
}

// webdavRestore downloads the latest backup and imports it. mode is
// configmerge.Overwrite or configmerge.Compatible.
func (x *bridge) webdavRestore(ctx context.Context, mode string) error {
	c := x.readWebdav()
	if strings.TrimSpace(c.URL) == "" {
		return errors.New(i18n.T("还没有设置 WebDAV", "WebDAV is not set up yet"))
	}
	if err := webdav.ValidateURL(c.URL); err != nil {
		return err
	}
	// Held through the import: a backup taken meanwhile would snapshot a
	// configuration that is halfway replaced.
	x.webdavOp.Lock()
	defer x.webdavOp.Unlock()
	data, err := webdav.Get(x.davClient(), x.davConfig(c), "latest."+backup.Ext)
	if err != nil {
		return err
	}
	return x.importBundle(ctx, data, c.BackupPassword, mode)
}

// previewBundle counts what data would bring, without applying anything: the
// providers, rule sets and rules it holds, and how many providers it would add
// (and, overwriting, remove). The UI shows it before the user confirms.
func (x *bridge) previewBundle(data []byte, password, mode string) (map[string]any, error) {
	b, err := backup.Decode(data, password)
	if err != nil {
		return nil, fmt.Errorf(i18n.T("配置文件读不了：%v", "The configuration can't be read: %v"), err)
	}
	s, err := settings.Decode(b.Settings)
	if err != nil {
		return nil, err
	}
	var provs []provider.Provider
	if len(b.Providers) > 0 {
		if err := json.Unmarshal(b.Providers, &provs); err != nil {
			return nil, err
		}
	}
	var sets map[string]ruleset.Meta
	if len(b.RuleSets) > 0 {
		if err := json.Unmarshal(b.RuleSets, &sets); err != nil {
			return nil, err
		}
	}
	local := map[string]bool{}
	for _, p := range x.store.List() {
		local[p.ID] = true
	}
	file := map[string]bool{}
	for _, p := range provs {
		file[p.ID] = true
	}
	added, removed := 0, 0
	for id := range file {
		if !local[id] {
			added++
		}
	}
	if configmerge.Mode(mode) != configmerge.Compatible {
		for id := range local {
			if !file[id] {
				removed++
			}
		}
	}
	return map[string]any{"mode": mode, "providers": len(provs), "added": added, "removed": removed, "ruleSets": len(sets), "rules": len(s.Rules)}, nil
}

// downloadLatest is the latest.bowel on the WebDAV server, with its password.
func (x *bridge) downloadLatest(ctx context.Context) ([]byte, string, error) {
	c := x.readWebdav()
	if strings.TrimSpace(c.URL) == "" {
		return nil, "", errors.New(i18n.T("还没有设置 WebDAV", "WebDAV is not set up yet"))
	}
	if err := webdav.ValidateURL(c.URL); err != nil {
		return nil, "", err
	}
	data, err := webdav.Get(x.davClient(), x.davConfig(c), "latest."+backup.Ext)
	if err != nil {
		return nil, "", err
	}
	return data, c.BackupPassword, nil
}

func (x *bridge) webdavPreview(ctx context.Context, mode string) (map[string]any, error) {
	data, pw, err := x.downloadLatest(ctx)
	if err != nil {
		return nil, err
	}
	return x.previewBundle(data, pw, mode)
}

func (x *bridge) bundlePreview(_ context.Context, path, password, mode string) (map[string]any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return x.previewBundle(data, password, mode)
}

// importBundle makes the configuration that of data. In configmerge.Compatible
// mode it keeps local providers, rule sets and settings and only adds what the
// file has and the local side lacks; otherwise the file's replace them.
func (x *bridge) importBundle(ctx context.Context, data []byte, password, mode string) (err error) {
	m := configmerge.Overwrite
	if configmerge.Mode(mode) == configmerge.Compatible {
		m = configmerge.Compatible
	}
	// What is here now is written before anything changes, and takes its place
	// only once the import is through: until then the file there may be the
	// one being imported, and an import that fails leaves nothing to undo.
	if before, berr := x.configBundle(); berr == nil {
		undo := x.undoPath()
		if werr := backup.WriteFile(undo+".new", before, ""); werr == nil {
			defer os.Remove(undo + ".new")
			defer func() {
				if err == nil {
					_ = os.Rename(undo+".new", undo)
				}
			}()
		}
	}
	b, err := backup.Decode(data, password)
	if err != nil {
		return err
	}
	bad := func(err error) error {
		return fmt.Errorf(i18n.T("配置文件读不了：%v", "The configuration can't be read: %v"), err)
	}
	s, err := settings.Decode(b.Settings)
	if err != nil {
		return bad(err)
	}
	var provs []provider.Provider
	if len(b.Providers) > 0 {
		if err := json.Unmarshal(b.Providers, &provs); err != nil {
			return bad(err)
		}
	}
	var sets map[string]ruleset.Meta
	if len(b.RuleSets) > 0 {
		if err := json.Unmarshal(b.RuleSets, &sets); err != nil {
			return bad(err)
		}
	}
	known := map[string]bool{}
	for i, p := range provs {
		if p.Kind == provider.File {
			provs[i].Source = ""
		}
		if !backup.ValidID(p.ID) || known[p.ID] {
			return bad(fmt.Errorf("provider id %q", p.ID))
		}
		if _, ok := b.ProviderFiles[p.ID]; !ok {
			return bad(fmt.Errorf(i18n.T("Provider %s 的内容不完整", "Provider %s is incomplete"), p.Name))
		}
		known[p.ID] = true
	}
	for id := range sets {
		if !backup.ValidID(id) {
			return bad(fmt.Errorf("rule set id %q", id))
		}
	}
	if s.ImportedRouting != "" && !known[s.ImportedRouting] {
		s.ImportedRouting = ""
	}
	s = settings.KeepMachine(x.set.Get(), s)
	if err := s.Validate(); err != nil {
		return err
	}

	oldItems, oldFiles := x.store.Snapshot()
	oldSets, oldSetFiles := x.ruleSets.Snapshot(ruleSetIDs(x.set.Get()))
	back := func() {
		_ = x.store.Replace(oldItems, oldFiles)
		_ = x.ruleSets.Replace(oldSets, oldSetFiles)
	}
	items, files := configmerge.Providers(oldItems, oldFiles, provs, b.ProviderFiles, m)
	// A rule set merged in would not be named by the settings, which this mode
	// leaves as they are: the core would not load it, and keepRuleSets would
	// drop it at the next start. Compatible adds Providers only, and says so.
	setMeta, setFiles := oldSets, oldSetFiles
	if m != configmerge.Compatible {
		setMeta, setFiles = configmerge.RuleSets(oldSets, oldSetFiles, sets, b.RuleSetFiles, m)
	}
	if err := x.store.Replace(items, files); err != nil {
		back()
		return err
	}
	if err := x.ruleSets.Replace(setMeta, setFiles); err != nil {
		back()
		return err
	}
	if m == configmerge.Overwrite {
		if err := x.change(ctx, func(cur *settings.Settings) { *cur = settings.KeepMachine(*cur, s) }); err != nil {
			back()
			_ = x.applyConfig(ctx)
			return err
		}
		// The settings now name this file's rule sets: the ones here that no
		// longer are named go, as on the desktop.
		x.keepRuleSets()
		// The stores were replaced above. change reloads only when the settings
		// moved, so a restore whose settings came out the same would leave the
		// core on the providers and rule sets it had. Apply the config so the
		// restored files are what it loads.
		if err := x.applyConfig(ctx); err != nil {
			back()
			_ = x.applyConfig(ctx)
			return err
		}
		return nil
	}
	// Compatible: the local settings stay; only the providers/rule sets changed.
	if err := x.applyConfig(ctx); err != nil {
		back()
		_ = x.applyConfig(ctx)
		return err
	}
	return nil
}

// exportBundle writes the configuration as a .bowel file in the app's own
// folder, sealed with password unless it is "". It returns the path and size;
// the app hands that path to the system's save dialog.
func (x *bridge) exportBundle(password string) (string, int, error) {
	b, err := x.configBundle()
	if err != nil {
		return "", 0, err
	}
	data, err := backup.Encode(b, password)
	if err != nil {
		return "", 0, err
	}
	if len(data) > webdav.MaxBody {
		return "", 0, errors.New(i18n.T("配置文件太大了", "That configuration file is too big"))
	}
	p := filepath.Join(x.dir, "export."+backup.Ext)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		return "", 0, err
	}
	return p, len(data), nil
}

// importBundleFile imports the .bowel file at path in mode, a file the
// system's picker copied into this app's cache.
func (x *bridge) importBundleFile(ctx context.Context, path, password, mode string) error {
	if path == "" {
		return errors.New(i18n.T("没有选择文件", "No file was chosen"))
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(data) > webdav.MaxBody {
		return errors.New(i18n.T("配置文件太大了", "That configuration file is too big"))
	}
	return x.importBundle(ctx, data, password, mode)
}

// webdavAutoLoop backs up on the interval the user chose, counting from the
// app's start: what fell due while the app was closed is not made up for, and
// a run that failed waits the interval again.
func (x *bridge) webdavAutoLoop() {
	last := time.Now()
	for {
		time.Sleep(time.Minute)
		c := x.readWebdav()
		if strings.TrimSpace(c.URL) == "" || c.AutoMinutes <= 0 {
			continue
		}
		if time.Since(last) < time.Duration(c.AutoMinutes)*time.Minute {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		_, _, _ = x.webdavBackup(ctx)
		cancel()
		last = time.Now()
	}
}
