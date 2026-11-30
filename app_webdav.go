package main

// Backing the configuration up to a WebDAV server, and restoring it from
// there: the same file 导出/导入 uses (internal/backup), sent with WebDAV
// (MKCOL to make the folder, PUT to upload, GET to download).
//
// Requests go through the app's own HTTP transport (a.http's), so they
// follow the system proxy like the app's other downloads and fall back to a
// direct connection when that proxy is down — on a client of our own that
// never follows redirects, so a PUT is never turned into a GET by a 3xx and
// a backup is never re-sent to another origin.
//
// The server's address, the account and its password live in webdav.json
// in the data folder, for the user alone to read. Two operations at once
// would race on latest.bowel, so they are serialized.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/oboo/moho/internal/backup"
	"github.com/oboo/moho/internal/configmerge"
	"github.com/oboo/moho/internal/i18n"
)

// webdavConfig is where the configuration is backed up.
type webdavConfig struct {
	URL            string `json:"url"`
	User           string `json:"user"`
	Password       string `json:"password"`
	Dir            string `json:"dir"`
	BackupPassword string `json:"backupPassword"` // seals the uploaded file; "" leaves it plain
	AutoMinutes    int    `json:"autoMinutes"`    // 0: only when the user asks
	// CredPair binds Password to the URL+user it was saved for, so a saved
	// secret is never silently reused against a different server.
	CredPair string `json:"credPair"`
}

const (
	webdavFile    = "webdav.json"
	webdavLatest  = "latest.bowel"
	webdavTimeout = 90 * time.Second
	webdavMaxBody = 160 << 20 // the most a backup file may be
)

// webdavOp serializes backups and restores: two at once could overwrite
// latest.bowel in the wrong order, or snapshot while an import runs.
var webdavOp sync.Mutex

func (a *App) webdavPath() string { return filepath.Join(a.dataDir, webdavFile) }

// webdavConfig reads the saved server, the zero value when there is none. A
// file that is there but unreadable is logged and treated as unset.
func (a *App) webdavConfig() webdavConfig {
	var c webdavConfig
	b, err := os.ReadFile(a.webdavPath())
	if err != nil {
		if !os.IsNotExist(err) {
			log.Println("webdav: reading config:", err)
		}
		return c
	}
	if err := json.Unmarshal(b, &c); err != nil {
		log.Println("webdav: parsing config:", err)
		return webdavConfig{}
	}
	return c
}

// validateWebdavURL checks the endpoint: https, and a host. Plain http is
// allowed only to a loopback IP, for a local server.
func validateWebdavURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		// Not the parse error's own text: url.Parse echoes the input, which may
		// carry a password someone typed into the address.
		return errors.New(i18n.T("WebDAV 地址无效", "Invalid WebDAV URL"))
	}
	if u.Host == "" {
		return errors.New(i18n.T("WebDAV 地址缺少主机名", "The WebDAV URL has no host"))
	}
	if u.User != nil {
		return errors.New(i18n.T("WebDAV 地址里不要带账号密码，请分开填写", "Do not put credentials in the WebDAV URL; use the fields"))
	}
	if u.Scheme == "https" {
		return nil
	}
	if u.Scheme == "http" && isLoopbackHost(u.Hostname()) {
		return nil
	}
	return errors.New(i18n.T("WebDAV 地址必须是 https://", "The WebDAV URL must be https://"))
}

// isLoopbackHost is true only for an actual loopback IP or "localhost", never
// for a name that merely starts with "127." (e.g. 127.example.com).
func isLoopbackHost(h string) bool {
	if strings.EqualFold(h, "localhost") {
		return true
	}
	addr, err := netip.ParseAddr(h)
	return err == nil && addr.IsLoopback()
}

// credPair is what a password is bound to: the endpoint and account it was
// entered for.
func credPair(urlStr, user string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(urlStr) + "\x00" + user))
	return hex.EncodeToString(sum[:])
}

// saveWebDAV keeps c for the next run, whole or not at all.
func (a *App) saveWebDAV(c webdavConfig) error {
	if strings.TrimSpace(c.URL) != "" {
		if err := validateWebdavURL(c.URL); err != nil {
			return err
		}
	}
	old := a.webdavConfig()
	if c.Password != "" {
		c.CredPair = credPair(c.URL, c.User)
	} else {
		// A blank password keeps the saved one — but only for the same
		// server and account; a changed endpoint must be given its own.
		c.Password = old.Password
		c.CredPair = old.CredPair
		if old.Password != "" && old.CredPair != credPair(c.URL, c.User) {
			return errors.New(i18n.T("改了服务器或用户名，请重新输入密码", "Server or user changed: enter the password again"))
		}
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(a.dataDir, "webdav-*.json.tmp") // 0600
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.Write(b); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, a.webdavPath()); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// davClient is a client for the WebDAV requests: the app's transport (system
// proxy + direct fallback) but never following redirects.
func (a *App) davClient() *http.Client {
	tr := http.DefaultTransport
	if a.http != nil && a.http.Transport != nil {
		tr = a.http.Transport
	}
	return &http.Client{
		Transport:     tr,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// webdavBackup uploads the configuration now and says what it did.
func (a *App) webdavBackup() (string, error) {
	return a.webdavBackupWith(a.webdavConfig())
}

// webdavBackupWith is webdavBackup for a configuration already read, so the
// scheduler acts on exactly the settings it checked.
func (a *App) webdavBackupWith(c webdavConfig) (string, error) {
	if strings.TrimSpace(c.URL) == "" {
		return "", errors.New(i18n.T("还没有设置 WebDAV", "WebDAV is not set up yet"))
	}
	if err := validateWebdavURL(c.URL); err != nil {
		return "", err
	}
	webdavOp.Lock()
	defer webdavOp.Unlock()
	b, err := a.configBundle()
	if err != nil {
		return "", err
	}
	data, err := backup.Encode(b, c.BackupPassword)
	if err != nil {
		return "", err
	}
	if len(data) > webdavMaxBody {
		return "", errors.New(i18n.T("配置太大，无法上传 WebDAV", "The configuration is too big to upload"))
	}
	cl := a.davClient()
	// Nanoseconds keep two runs in the same second apart.
	name := "bowel-" + time.Now().Format("20060102-150405.000000000") + "." + backup.Ext
	if err := webdavPut(cl, c, name, data); err != nil {
		return "", err
	}
	// latest.bowel last: only once the timestamped copy is safely up.
	if err := webdavPut(cl, c, webdavLatest, data); err != nil {
		return "", err
	}
	return fmt.Sprintf(i18n.T("已备份到 WebDAV（%s，%d 字节）", "Backed up to WebDAV (%s, %d bytes)"), name, len(data)), nil
}

// webdavRestore downloads the latest backup and imports it, replacing what is
// here. The lock is held through the import so no backup snapshots the
// configuration mid-import.
func (a *App) webdavRestore() (string, error) {
	return a.webdavRestoreMode(configmerge.Overwrite)
}

// webdavRestoreMode is webdavRestore in a chosen mode: overwrite, or merge in
// only what the local configuration lacks.
func (a *App) webdavRestoreMode(mode configmerge.Mode) (string, error) {
	c := a.webdavConfig()
	if strings.TrimSpace(c.URL) == "" {
		return "", errors.New(i18n.T("还没有设置 WebDAV", "WebDAV is not set up yet"))
	}
	if err := validateWebdavURL(c.URL); err != nil {
		return "", err
	}
	webdavOp.Lock()
	defer webdavOp.Unlock()
	data, err := webdavGet(a.davClient(), c, webdavLatest)
	if err != nil {
		return "", err
	}
	f, err := os.CreateTemp("", "bowel-webdav-*."+backup.Ext) // 0600
	if err != nil {
		return "", err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err := f.Write(data); err != nil {
		f.Close()
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	if err := a.importConfigMode(tmp, c.BackupPassword, mode); err != nil {
		return "", err
	}
	if mode == configmerge.Compatible {
		return i18n.T("已从 WebDAV 恢复配置（兼容：只补了本机没有的）", "Configuration restored from WebDAV (merge: only what this machine lacked was added)"), nil
	}
	return i18n.T("已从 WebDAV 恢复配置（可在「关于」撤销上次导入）", "Configuration restored from WebDAV (undo the import under About)"), nil
}

// webdavLoop backs up on the interval the user chose. The first run is one
// interval after start; a failed run waits the interval again.
func (a *App) webdavLoop() {
	last := time.Now()
	for {
		time.Sleep(time.Minute)
		c := a.webdavConfig()
		if strings.TrimSpace(c.URL) == "" || c.AutoMinutes <= 0 {
			continue
		}
		if time.Since(last) < time.Duration(c.AutoMinutes)*time.Minute {
			continue
		}
		_, err := a.webdavBackupWith(c)
		last = time.Now()
		if err != nil {
			log.Println("webdav:", err)
		}
	}
}

// --- URLs ---

func baseURL(c webdavConfig) (*url.URL, error) {
	if err := validateWebdavURL(c.URL); err != nil {
		return nil, err
	}
	u, err := url.Parse(strings.TrimSpace(c.URL))
	if err != nil {
		return nil, err
	}
	u.RawQuery, u.Fragment, u.ForceQuery = "", "", false
	return u, nil
}

// urlFor appends clean path segments to the base. It keeps the base's
// already-escaped path (so an encoded slash in it is not turned into a
// separator), drops "." and ".." from our own segments, and escapes each one.
// The result is serialized by URL.String(), so an IPv6 zone and the host are
// encoded correctly.
func urlFor(base *url.URL, elems ...string) string {
	var segs []string
	for _, e := range elems {
		for _, s := range strings.Split(e, "/") {
			if s == "" || s == "." || s == ".." {
				continue
			}
			segs = append(segs, s)
		}
	}
	esc := strings.TrimRight(base.EscapedPath(), "/")
	for _, s := range segs {
		esc += "/" + url.PathEscape(s)
	}
	if esc == "" {
		esc = "/"
	}
	u := *base
	if p, err := url.PathUnescape(esc); err == nil {
		u.Path, u.RawPath = p, esc
	} else {
		u.Path, u.RawPath = esc, ""
	}
	return u.String()
}

func webdavDir(c webdavConfig) string { return strings.Trim(c.Dir, "/") }

// webdavURL is the collection, with name appended when it is not "".
func webdavURL(c webdavConfig, name string) (string, error) {
	base, err := baseURL(c)
	if err != nil {
		return "", err
	}
	if d := webdavDir(c); d != "" {
		if name != "" {
			return urlFor(base, d, name), nil
		}
		return urlFor(base, d), nil
	}
	if name != "" {
		return urlFor(base, name), nil
	}
	return urlFor(base), nil
}

// --- the requests ---

// webdavDo sends one request. A body is read only for a 200; anything else
// is rejected without buffering it.
func webdavDo(cl *http.Client, c webdavConfig, method, urlStr string, body []byte, wantBody bool) (int, []byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), webdavTimeout)
	defer cancel()
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, urlStr, r)
	if err != nil {
		return 0, nil, err
	}
	if c.User != "" || c.Password != "" {
		req.SetBasicAuth(c.User, c.Password)
	}
	if body != nil {
		req.ContentLength = int64(len(body))
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	resp, err := cl.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	if !wantBody || resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		return resp.StatusCode, nil, nil
	}
	out, err := io.ReadAll(io.LimitReader(resp.Body, webdavMaxBody+1))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	if len(out) > webdavMaxBody {
		return resp.StatusCode, nil, errors.New(i18n.T("备份文件太大了", "That backup file is too big"))
	}
	return resp.StatusCode, out, nil
}

// webdavEnsureDir makes each folder of the configured path. A collection
// that is already there answers 405; any other non-2xx answer is an error.
func webdavEnsureDir(cl *http.Client, c webdavConfig) error {
	dir := webdavDir(c)
	if dir == "" {
		return nil
	}
	base, err := baseURL(c)
	if err != nil {
		return err
	}
	segs := make([]string, 0, 4)
	for _, s := range strings.Split(dir, "/") {
		if s == "" || s == "." || s == ".." {
			continue
		}
		segs = append(segs, s)
	}
	for i := range segs {
		sub := urlFor(base, strings.Join(segs[:i+1], "/"))
		code, _, err := webdavDo(cl, c, "MKCOL", sub+"/", nil, false)
		if err != nil {
			return err
		}
		if code == http.StatusCreated || code == http.StatusMethodNotAllowed {
			continue
		}
		return fmt.Errorf(i18n.T("建不了 WebDAV 目录（HTTP %d）", "Can't create the WebDAV folder (HTTP %d)"), code)
	}
	return nil
}

// webdavPut uploads data as name in the configured folder.
func webdavPut(cl *http.Client, c webdavConfig, name string, data []byte) error {
	if err := webdavEnsureDir(cl, c); err != nil {
		return err
	}
	u, err := webdavURL(c, name)
	if err != nil {
		return err
	}
	code, _, err := webdavDo(cl, c, http.MethodPut, u, data, false)
	if err != nil {
		return err
	}
	switch code {
	case http.StatusOK, http.StatusCreated, http.StatusNoContent:
		return nil
	}
	return fmt.Errorf(i18n.T("上传失败（HTTP %d）", "Upload failed (HTTP %d)"), code)
}

// webdavGet downloads name from the configured folder.
func webdavGet(cl *http.Client, c webdavConfig, name string) ([]byte, error) {
	u, err := webdavURL(c, name)
	if err != nil {
		return nil, err
	}
	code, data, err := webdavDo(cl, c, http.MethodGet, u, nil, true)
	if err != nil {
		return nil, err
	}
	if code != http.StatusOK {
		return nil, fmt.Errorf(i18n.T("下载失败（HTTP %d）", "Download failed (HTTP %d)"), code)
	}
	return data, nil
}
