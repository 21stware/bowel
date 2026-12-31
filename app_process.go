package main

// 请求处理 (docs/product-ia.md §10): the requests of the sites the user picked
// go through Bowel's own part, package process, which shows them and changes
// them. The app runs it beside the core on a computer; on an iPhone it runs in
// the VPN's tunnel, with the core (app_process_ios.go). The core's config sends
// it the sites (core.Processing).
//
// HTTPS is read only with a certificate the user has the system trust: it is
// made on this machine, its key never leaves, and it goes when they say so.
// Until then HTTPS goes through as it is.

import (
	"crypto/rand"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/trust"
	"github.com/oboo/moho/process"
)

// processHere is whether the app has 请求处理 on this system. A var, for the
// tests.
var processHere = processFor(onAndroid, onIOS, appleTV)

// processFor is whether such a system has it. Not Android yet, where the core
// outlives the app's process, which the sites would then be sent to in vain;
// not an Apple TV, which has no Safari to take the certificate from; and an
// iPhone and an iPad not before what unlocks it is sold (proForSale).
func processFor(android, ios, tv bool) bool {
	return !android && !tv && (!ios || proForSale)
}

// osTrust is what the system's trust in a certificate is asked and changed
// by: vars, so that no test touches the machine's.
var osTrust = struct {
	trusted         func(root, leaf *x509.Certificate, name string) bool
	install, remove func(root *x509.Certificate) error
}{trust.Trusted, trust.Install, trust.Remove}

// trustEvery is how often the system is asked again while someone looks: the
// user may take the certificate out by themselves.
const trustEvery = 15 * time.Second

// processing is the app's side of 请求处理.
type processing struct {
	dir string // holds the certificate
	// host runs the engine here; nil where the tunnel does.
	host *process.Host
	ctl  process.Control
	// limits are how much of the requests is kept.
	limits process.Limits

	mu    sync.Mutex
	setup process.Setup // its address, ports and passwords, once chosen
	fault string        // why it does not run, or can't read HTTPS
	ca    *process.CA   // nil without a certificate
	// trusted is whether the system takes the certificate, as of asked.
	trusted bool
	asked   time.Time
	asking  bool
}

// startProcessing makes the app's side ready, as the app is made.
func (a *App) startProcessing() {
	x := &a.proc
	x.dir = filepath.Join(a.dataDir, "process")
	if onIOS {
		// The tunnel's, in the folder the two share. The path is short: a
		// socket's may have no more than 103 bytes.
		x.dir = a.core.Dir
		x.ctl = process.NewClient(x.dir)
		x.limits = tunnelLimits
	} else {
		x.host = process.NewHost(x.dir)
		x.ctl = x.host
	}
	a.mon.Processed, a.mon.ProcessVia = core.ProcessedListener, core.ProcessPrefix
	ca, err := process.LoadCA(x.dir)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			log.Println("requests: certificate:", err)
		}
		return
	}
	x.ca = ca
	x.trusted, x.asked = trusts(ca), time.Now()
}

// tunnelLimits are small: a tunnel that takes more than 50 MB is ended by
// iOS, core and all.
var tunnelLimits = process.Limits{Exchanges: 300, Body: 128 << 10, Total: 4 << 20, Rewrite: 1 << 20}

// trustProbe is the name the system is asked about: any does.
const trustProbe = "bowel.invalid"

// trusts asks the system whether it takes what ca signs.
func trusts(ca *process.CA) bool {
	leaf, err := ca.Leaf(trustProbe)
	return err == nil && osTrust.trusted(ca.Cert, leaf.Leaf, trustProbe)
}

// processOn says whether settings s have the sites' requests processed.
func (a *App) processOn(s settings.Settings) bool {
	return processHere && s.ProcessingOn && len(s.Processing.Sites) > 0 && a.ownsPro()
}

// coreProcessing is the detour for the core's config, with the engine running
// for it: nil while there is none. When the engine can't start the sites go
// as without it, and the state says why.
func (a *App) coreProcessing(s settings.Settings) *core.Processing {
	if !a.processOn(s) {
		return nil
	}
	x := &a.proc
	x.mu.Lock()
	defer x.mu.Unlock()
	if err := x.run(s); err != nil {
		log.Println("requests:", err)
		x.fault = err.Error()
		return nil
	}
	_, port, err := net.SplitHostPort(x.setup.Back)
	if err != nil {
		return nil
	}
	back, _ := strconv.Atoi(port)
	return &core.Processing{Addr: x.setup.Listen, Pass: x.setup.Pass, BackPort: back, BackPass: x.setup.BackPass, Sites: s.Processing.Sites}
}

// run has the engine do what s says. x.mu is held.
func (x *processing) run(s settings.Settings) error {
	if x.setup.Pass == "" {
		if err := x.choose(); err != nil {
			return err
		}
	}
	x.setup.Rules = s.Processing.Rules
	x.setup.Decrypt = x.ca != nil && x.trusted
	x.setup.Limits = x.limits
	if x.host == nil {
		if err := process.WriteSetup(x.dir, &x.setup); err != nil {
			return err
		}
		x.fault = ""
		// With the VPN off no one is there to hear it: the tunnel reads the
		// setup as it starts. What the tunnel itself answers counts.
		var away *url.Error
		if err := x.ctl.(*process.Client).Load(); err != nil && !errors.As(err, &away) {
			x.fault = err.Error()
		}
		return nil
	}
	addr, err := x.host.Apply(&x.setup)
	if addr == "" {
		// Another program has taken the port since: any other does.
		x.setup.Listen = "127.0.0.1:0"
		addr, err = x.host.Apply(&x.setup)
	}
	if addr == "" {
		return err
	}
	x.setup.Listen, x.fault = addr, ""
	if err != nil { // it runs, without the certificate
		x.fault = err.Error()
	}
	return nil
}

// choose makes the ways in and out, with passwords of their own: any program
// may connect to a port of this machine. A tunnel that runs already keeps the
// ones it has.
func (x *processing) choose() error {
	if x.host == nil {
		if old, err := process.ReadSetup(x.dir); err == nil && old.Pass != "" && old.BackPass != "" {
			x.setup = old
			return nil
		}
	}
	back, err := core.FreePort()
	if err != nil {
		return err
	}
	listen := 0
	if x.host == nil { // the tunnel is told a port, for it can't say which it got
		for listen == 0 || listen == back {
			if listen, err = core.FreePort(); err != nil {
				return err
			}
		}
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return err
	}
	x.setup = process.Setup{Config: process.Config{
		Listen: net.JoinHostPort("127.0.0.1", strconv.Itoa(listen)), Pass: hex.EncodeToString(b[:16]),
		Back: net.JoinHostPort("127.0.0.1", strconv.Itoa(back)), BackPass: hex.EncodeToString(b[16:]),
	}}
	return nil
}

// settleProcessing follows a change of the settings, or of the certificate,
// that the core has taken or need not know of: the engine gets the rules as
// they are now, and ends once nothing is sent to it.
func (a *App) settleProcessing() {
	s := a.settings.Get()
	x := &a.proc
	x.mu.Lock()
	defer x.mu.Unlock()
	if a.processOn(s) {
		if x.setup.Pass == "" {
			return // the core's config has no detour: nothing is sent
		}
		if err := x.run(s); err != nil {
			log.Println("requests:", err)
			x.fault = err.Error()
		}
		return
	}
	x.fault = ""
	if x.host != nil {
		_, _ = x.host.Apply(nil)
		return
	}
	if err := process.WriteSetup(x.dir, nil); err != nil {
		log.Println("requests:", err)
	}
	_ = x.ctl.(*process.Client).Load()
}

// quitProcessing ends the engine: what was recorded goes with it.
func (a *App) quitProcessing() {
	if h := a.proc.host; h != nil {
		h.Close()
	}
}

// ---- The certificate ----

// certName is what the systems' lists of certificates call Bowel's: the day
// tells one from another.
func certName() string { return "Bowel HTTPS " + time.Now().Format("2006-01-02") }

// probeTrust asks the system again whether it takes the certificate, every
// trustEvery, and follows what it says.
func (a *App) probeTrust() {
	x := &a.proc
	x.mu.Lock()
	if x.ca == nil || x.asking || time.Since(x.asked) < trustEvery {
		x.mu.Unlock()
		return
	}
	x.asking = true
	x.mu.Unlock()
	go a.askTrust()
}

// trustMayHaveChanged has the next look ask at once.
func (a *App) trustMayHaveChanged() {
	a.proc.mu.Lock()
	a.proc.asked = time.Time{}
	a.proc.mu.Unlock()
}

// askTrust asks the system now.
func (a *App) askTrust() {
	x := &a.proc
	x.mu.Lock()
	ca := x.ca
	x.mu.Unlock()
	now := ca != nil && trusts(ca)
	x.mu.Lock()
	x.asking, x.asked = false, time.Now()
	changed := x.ca == ca && x.trusted != now
	if changed {
		x.trusted = now
	}
	x.mu.Unlock()
	if changed {
		a.settleProcessing()
		a.emit()
	}
}

// makeCert is this machine's certificate, made if there is none.
func (a *App) makeCert() (*process.CA, error) {
	x := &a.proc
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.ca != nil {
		return x.ca, nil
	}
	ca, err := process.NewCA(certName())
	if err != nil {
		return nil, err
	}
	if err := ca.Save(x.dir); err != nil {
		return nil, err
	}
	x.ca, x.trusted = ca, false
	return ca, nil
}

// installCert has the system trust the certificate, which asks the user. On
// an iPhone they do it by themselves, in the system's settings: it is handed
// to Safari, which has it installed.
func (a *App) installCert() error {
	if !processHere {
		return errors.ErrUnsupported
	}
	if !a.ownsPro() {
		return errNotOwned()
	}
	defer a.begin("cert")()
	ca, err := a.makeCert()
	if err != nil {
		return err
	}
	if onIOS {
		return handCert(ca)
	}
	if err := osTrust.install(ca.Cert); err != nil {
		if errors.Is(err, trust.ErrCanceled) {
			return nil
		}
		return err
	}
	a.askTrust()
	return nil
}

// removeCert takes the certificate out of the system and forgets it: HTTPS is
// unread from then on. On an iPhone the profile stays in the system's
// settings until the user takes it out, worth nothing without its key.
func (a *App) removeCert() error {
	defer a.begin("cert")()
	x := &a.proc
	x.mu.Lock()
	ca := x.ca
	x.mu.Unlock()
	if ca == nil {
		return nil
	}
	if !onIOS {
		if err := osTrust.remove(ca.Cert); err != nil {
			if errors.Is(err, trust.ErrCanceled) {
				return nil
			}
			return err
		}
	}
	if err := process.RemoveCA(x.dir); err != nil {
		return err
	}
	x.mu.Lock()
	x.ca, x.trusted = nil, false
	x.mu.Unlock()
	a.settleProcessing()
	return nil
}

// exportCert saves the certificate, without its key, for another device or a
// program with a list of its own.
func (a *App) exportCert() (string, error) {
	if !a.ownsPro() {
		return "", errNotOwned()
	}
	ca, err := a.makeCert()
	if err != nil {
		return "", err
	}
	a.emit()
	return a.exportFile(mygo.SaveDialogOptions{Title: i18n.T("导出证书", "Export the certificate"), DefaultPath: "Bowel HTTPS.crt"}, func(path string) error {
		return os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca.Cert.Raw}), 0o644)
	})
}

// ---- What it says of itself ----

// The states of 请求处理, as Snapshot has them.
const (
	processOff     = "off"
	processLocked  = "locked"  // on an iPhone without the tier it comes with
	processIdle    = "idle"    // on, with no site picked
	processNoCert  = "noCert"  // on; HTTPS is unread for want of the certificate
	processWaiting = "waiting" // on, and no traffic comes: the takeover is off
	processRuns    = "on"
	processFault   = "error"
)

// ProcessingView is 请求处理 as it is now. The sites and the rules are the
// settings'.
type ProcessingView struct {
	Here   bool     `json:"here"` // this system has it
	State  string   `json:"state"`
	Detail string   `json:"detail,omitempty"`
	Cert   CertView `json:"cert"`
}

// CertView is the certificate HTTPS is read with.
type CertView struct {
	Made        bool      `json:"made"`
	Trusted     bool      `json:"trusted"` // by the system
	Name        string    `json:"name,omitempty"`
	Fingerprint string    `json:"fingerprint,omitempty"` // SHA-256
	Until       time.Time `json:"until,omitzero"`
}

func (a *App) processingView(s settings.Settings, takeover bool) ProcessingView {
	if !processHere {
		return ProcessingView{State: processOff}
	}
	x := &a.proc
	x.mu.Lock()
	fault, ca, trusted := x.fault, x.ca, x.trusted
	x.mu.Unlock()
	v := ProcessingView{Here: true}
	if ca != nil {
		v.Cert = CertView{Made: true, Trusted: trusted, Name: ca.Cert.Subject.CommonName, Fingerprint: ca.Fingerprint(), Until: ca.Cert.NotAfter}
	}
	switch {
	case !a.ownsPro():
		v.State = processLocked
	case !s.ProcessingOn:
		v.State = processOff
	case len(s.Processing.Sites) == 0:
		v.State, v.Detail = processIdle, i18n.T("还没有选网站", "No sites picked yet")
	case fault != "":
		v.State, v.Detail = processFault, fault
	case !takeover:
		v.State, v.Detail = processWaiting, i18n.T("接管已关闭，没有请求经过", "Takeover is off, so no requests come through")
	case !trusted:
		v.State, v.Detail = processNoCert, i18n.T("证书还没有被系统信任，HTTPS 只原样通过", "The system doesn't trust the certificate yet, so HTTPS passes through unread")
	default:
		v.State = processRuns
	}
	return v
}

// processedPage is the newest n requests; with the gen of the page before, a
// page where nothing changed has no list. No engine has none.
func (a *App) processedPage(gen int64, n int) (process.Page, error) {
	if !processHere || a.proc.ctl == nil {
		return process.Page{}, nil
	}
	p, err := a.proc.ctl.Page(gen, n)
	if err != nil && onIOS {
		return process.Page{}, nil // the VPN is off, and its records with it
	}
	return p, err
}

// processed is one request, whole.
func (a *App) processed(id int64) (process.Detail, error) {
	if !processHere || a.proc.ctl == nil {
		return process.Detail{}, errors.ErrUnsupported
	}
	d, err := a.proc.ctl.Exchange(id)
	if errors.Is(err, process.ErrGone) {
		return d, errors.New(i18n.T("这条请求的记录已经清掉了", "This request is no longer kept"))
	}
	return d, err
}

// clearProcessed forgets the requests.
func (a *App) clearProcessed() error {
	if !processHere || a.proc.ctl == nil {
		return nil
	}
	return a.proc.ctl.Clear()
}

// failSay is what a failed request says went wrong.
func failSay(kind, detail string) string {
	switch kind {
	case process.FailCert:
		return i18n.T("应用不接受 Bowel 的证书：没有信任它，或者只认自己内置的证书。把这个网站从列表里拿掉，应用就能恢复。",
			"The app refuses Bowel's certificate: it isn't trusted, or the app only takes one of its own. Take the site off the list and the app works again.")
	case process.FailSiteCert:
		return fmt.Sprintf(i18n.T("网站自己的证书不可信：%s", "The site's own certificate can't be trusted: %s"), detail)
	case process.FailUpstream:
		return fmt.Sprintf(i18n.T("连不上网站：%s", "Couldn't reach the site: %s"), detail)
	case process.FailClient:
		return i18n.T("应用先断开了", "The app hung up first")
	}
	return detail
}
