// Package webdav is the client bowel uses to put a configuration backup on a
// WebDAV server and take it back: MKCOL to make the folder, PUT to upload,
// GET to download. It knows the requests, not the app, so both the desktop
// window and the mobile bridge reach a server the same way.
package webdav

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/oboo/moho/internal/i18n"
)

// Timeout bounds one request. MaxBody is the most a backup file may be.
const (
	Timeout = 90 * time.Second
	MaxBody = 160 << 20
)

// Config is where a configuration is backed up.
type Config struct {
	URL      string
	User     string
	Password string
	Dir      string
}

// ValidateURL checks the endpoint: https, and a host. Plain http is allowed
// only to a loopback IP, for a local server.
func ValidateURL(raw string) error {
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

// baseURL parses the endpoint, dropping any query or fragment.
func baseURL(c Config) (*url.URL, error) {
	if err := ValidateURL(c.URL); err != nil {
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

// dir is the configured folder without surrounding slashes.
func dir(c Config) string { return strings.Trim(c.Dir, "/") }

// objectURL is the collection, with name appended when it is not "".
func objectURL(c Config, name string) (string, error) {
	base, err := baseURL(c)
	if err != nil {
		return "", err
	}
	if d := dir(c); d != "" {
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

// Do sends one request. A body is read only for a 200; anything else is
// rejected without buffering it.
func Do(cl *http.Client, c Config, method, urlStr string, body []byte, wantBody bool) (int, []byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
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
	out, err := io.ReadAll(io.LimitReader(resp.Body, MaxBody+1))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	if len(out) > MaxBody {
		return resp.StatusCode, nil, errors.New(i18n.T("备份文件太大了", "That backup file is too big"))
	}
	return resp.StatusCode, out, nil
}

// EnsureDir makes each folder of the configured path. A collection that is
// already there answers 405; any other non-2xx answer is an error.
func EnsureDir(cl *http.Client, c Config) error {
	d := dir(c)
	if d == "" {
		return nil
	}
	base, err := baseURL(c)
	if err != nil {
		return err
	}
	segs := make([]string, 0, 4)
	for _, s := range strings.Split(d, "/") {
		if s == "" || s == "." || s == ".." {
			continue
		}
		segs = append(segs, s)
	}
	for i := range segs {
		sub := urlFor(base, strings.Join(segs[:i+1], "/"))
		code, _, err := Do(cl, c, "MKCOL", sub+"/", nil, false)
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

// Put uploads data as name in the configured folder.
func Put(cl *http.Client, c Config, name string, data []byte) error {
	if err := EnsureDir(cl, c); err != nil {
		return err
	}
	u, err := objectURL(c, name)
	if err != nil {
		return err
	}
	code, _, err := Do(cl, c, http.MethodPut, u, data, false)
	if err != nil {
		return err
	}
	switch code {
	case http.StatusOK, http.StatusCreated, http.StatusNoContent:
		return nil
	}
	return fmt.Errorf(i18n.T("上传失败（HTTP %d）", "Upload failed (HTTP %d)"), code)
}

// Get downloads name from the configured folder.
func Get(cl *http.Client, c Config, name string) ([]byte, error) {
	u, err := objectURL(c, name)
	if err != nil {
		return nil, err
	}
	code, data, err := Do(cl, c, http.MethodGet, u, nil, true)
	if err != nil {
		return nil, err
	}
	if code != http.StatusOK {
		return nil, fmt.Errorf(i18n.T("下载失败（HTTP %d）", "Download failed (HTTP %d)"), code)
	}
	return data, nil
}

// NoRedirect is a CheckRedirect that never follows a 3xx, so a PUT is never
// turned into a GET and a backup is never re-sent to another origin.
func NoRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// List returns the names of the objects in the configured folder. Folders
// among them, and the collection itself, are left out.
func List(cl *http.Client, c Config) ([]string, error) {
	u, err := objectURL(c, "")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	const body = `<?xml version="1.0" encoding="utf-8"?><propfind xmlns="DAV:"><prop><resourcetype/></prop></propfind>`
	req, err := http.NewRequestWithContext(ctx, "PROPFIND", strings.TrimRight(u, "/")+"/", strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Depth", "1")
	req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	if c.User != "" || c.Password != "" {
		req.SetBasicAuth(c.User, c.Password)
	}
	resp, err := cl.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMultiStatus && resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		return nil, fmt.Errorf(i18n.T("列不出 WebDAV 目录（HTTP %d）", "Can't list the WebDAV folder (HTTP %d)"), resp.StatusCode)
	}
	var ms struct {
		Responses []struct {
			Href  string `xml:"href"`
			Props []struct {
				Prop struct {
					Kind struct {
						Collection *struct{} `xml:"collection"`
					} `xml:"resourcetype"`
				} `xml:"prop"`
			} `xml:"propstat"`
		} `xml:"response"`
	}
	if err := xml.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&ms); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(ms.Responses))
	for _, r := range ms.Responses {
		href := strings.TrimRight(r.Href, "/")
		if href == "" {
			continue
		}
		folder := false
		for _, ps := range r.Props {
			if ps.Prop.Kind.Collection != nil {
				folder = true
			}
		}
		if folder {
			continue
		}
		if i := strings.LastIndex(href, "/"); i >= 0 {
			href = href[i+1:]
		}
		name, err := url.PathUnescape(href)
		if err != nil || name == "" {
			continue
		}
		out = append(out, name)
	}
	return out, nil
}

// Delete removes one object from the configured folder. A file that is not
// there any more is gone, which is what was asked for.
func Delete(cl *http.Client, c Config, name string) error {
	u, err := objectURL(c, name)
	if err != nil {
		return err
	}
	code, _, err := Do(cl, c, http.MethodDelete, u, nil, false)
	if err != nil {
		return err
	}
	switch code {
	case http.StatusOK, http.StatusNoContent, http.StatusNotFound:
		return nil
	}
	return fmt.Errorf(i18n.T("删不掉旧备份（HTTP %d）", "Can't delete the old backup (HTTP %d)"), code)
}

// Client is an HTTP client with the app's transport but no redirects.
func Client(tr http.RoundTripper) *http.Client {
	if tr == nil {
		tr = http.DefaultTransport
	}
	return &http.Client{Transport: tr, CheckRedirect: NoRedirect}
}
