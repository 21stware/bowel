package main

// The LAN's setup page: while 允许局域网连接 is on, a small page a phone
// opens by scanning the QR code on the home board's 谁在用. It says what to
// fill in on the device (the proxy's address and port, by hand or as a PAC
// address), and nothing else: no password, no link to anything off the LAN,
// so it works without the internet.
//
// The core's mixed port only proxies, and its controller is this
// computer's alone (it changes everything, behind a secret), so the page
// has a listener of its own: on the LAN address alone, on a port the
// system picks, open only while LAN sharing is on, and answering only the
// devices LAN sharing lets in (lan-allowed-ips).

import (
	"context"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"github.com/oboo/moho/internal/i18n"
)

// lanSetupInfo is what the page tells a device.
type lanSetupInfo struct {
	IP      string   // this computer on the LAN
	Port    int      // the mixed port: HTTP and SOCKS5
	Auth    bool     // the port asks for a user and password (never shown)
	Allowed []string // the networks LAN sharing lets in; empty: all
}

// lanSetup serves the page while it is on.
type lanSetup struct {
	mu   sync.Mutex
	srv  *http.Server
	addr string // where it listens, host:port
	last int    // the port it had, tried first when it opens again
	info lanSetupInfo
}

// sync opens, moves or closes the page: open on ip while on, closed
// otherwise. It answers the page's address, "" while closed.
func (l *lanSetup) sync(on bool, info lanSetupInfo) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !on || info.IP == "" {
		l.closeLocked()
		return ""
	}
	l.info = info
	if l.srv != nil {
		if host, _, _ := net.SplitHostPort(l.addr); host == info.IP {
			return l.urlLocked()
		}
		l.closeLocked() // the LAN address changed
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(info.IP, strconv.Itoa(l.last)))
	if err != nil && l.last != 0 {
		ln, err = net.Listen("tcp", net.JoinHostPort(info.IP, "0"))
	}
	if err != nil {
		log.Println("lan setup page:", err)
		return ""
	}
	l.addr = ln.Addr().String()
	l.last = ln.Addr().(*net.TCPAddr).Port
	l.srv = &http.Server{Handler: l, ReadHeaderTimeout: 5 * time.Second}
	go func(s *http.Server) {
		if err := s.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Println("lan setup page:", err)
		}
	}(l.srv)
	return l.urlLocked()
}

func (l *lanSetup) closeLocked() {
	if l.srv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = l.srv.Shutdown(ctx)
	l.srv, l.addr = nil, ""
}

// close ends the page, as the app quits.
func (l *lanSetup) close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.closeLocked()
}

func (l *lanSetup) urlLocked() string { return "http://" + l.addr + "/" }

// url is the page's address, "" while closed.
func (l *lanSetup) url() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.srv == nil {
		return ""
	}
	return l.urlLocked()
}

func (l *lanSetup) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	l.mu.Lock()
	on, info, addr := l.srv != nil, l.info, l.addr
	l.mu.Unlock()
	if !on || !lanAllowed(info.Allowed, r.RemoteAddr) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	proxy := net.JoinHostPort(info.IP, strconv.Itoa(info.Port))
	switch r.URL.Path {
	case "/", "/setup":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'")
		_ = lanSetupPage.Execute(w, lanSetupText(info, "http://"+addr+"/proxy.pac"))
	case "/proxy.pac":
		w.Header().Set("Content-Type", "application/x-ns-proxy-autoconfig")
		fmt.Fprintf(w, "function FindProxyForURL(url, host) {\n  return \"PROXY %s; SOCKS5 %s; DIRECT\";\n}\n", proxy, proxy)
	default:
		http.NotFound(w, r)
	}
}

// lanAllowed is whether a device at remote may open the page: as the core
// lets it connect, by lan-allowed-ips, all when there are none.
func lanAllowed(nets []string, remote string) bool {
	if len(nets) == 0 {
		return true
	}
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		return false
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	ip = ip.Unmap()
	for _, n := range nets {
		if p, err := netip.ParsePrefix(n); err == nil && p.Contains(ip) {
			return true
		}
		if a, err := netip.ParseAddr(n); err == nil && a.Unmap() == ip {
			return true
		}
	}
	return false
}

// lanSetupView is the page's words, in the app's language.
type lanSetupView struct {
	Lang, Title, Lead                 string
	IP, Port, PAC                     string
	ServerL, PortL, PACL, Tap, Copied string
	Auth                              string
	Steps                             [][2]string // a system and what to do there
	Off                               string
}

func lanSetupText(info lanSetupInfo, pac string) lanSetupView {
	ip, port := info.IP, strconv.Itoa(info.Port)
	v := lanSetupView{
		Lang:    i18n.T("zh", "en"),
		Title:   i18n.T("通过 Bowel 上网", "Go online through Bowel"),
		Lead:    i18n.T("在这台设备上把代理设成下面的地址，它的流量就会按 Bowel 的规则走。", "Set this device's proxy to the address below and its traffic follows Bowel's rules."),
		IP:      ip,
		Port:    port,
		PAC:     pac,
		ServerL: i18n.T("服务器", "Server"),
		PortL:   i18n.T("端口", "Port"),
		PACL:    i18n.T("自动配置（PAC）网址", "Automatic configuration (PAC) URL"),
		Tap:     i18n.T("点一下复制", "Tap to copy"),
		Copied:  i18n.T("已复制", "Copied"),
		Steps: [][2]string{
			{"iPhone / iPad", fmt.Sprintf(i18n.T("设置 → 无线局域网 → 点当前网络旁的 ⓘ → 配置代理 → 手动：服务器填 %s，端口填 %s。也可以选「自动」，填上面的 PAC 网址。",
				"Settings → Wi‑Fi → tap ⓘ next to the network → Configure Proxy → Manual: Server %s, Port %s. Or choose Automatic and enter the PAC URL above."), ip, port)},
			{"Android", fmt.Sprintf(i18n.T("设置 → WLAN → 点当前网络（或长按后选修改）→ 高级选项 → 代理 → 手动：主机名填 %s，端口填 %s。也可以选「代理自动配置」，填上面的 PAC 网址。",
				"Settings → Wi‑Fi → tap the network (or long-press, Modify) → Advanced → Proxy → Manual: hostname %s, port %s. Or choose Proxy Auto-Config and enter the PAC URL above."), ip, port)},
			{i18n.T("电脑、电视和其他设备", "Computers, TVs and others"), fmt.Sprintf(i18n.T("在网络或代理设置里填 HTTP 代理或 SOCKS5 代理 %s，端口 %s：两种用同一个端口。",
				"In the network or proxy settings enter an HTTP or SOCKS5 proxy %s, port %s: both use the same port."), ip, port)},
		},
		Off: i18n.T("这台电脑关掉「允许局域网连接」后，这个页面和代理都会停止：到时把设备的代理改回「关闭」。",
			"Once this computer turns Allow LAN connections off, this page and the proxy stop: set the device's proxy back to Off then."),
	}
	if info.Auth {
		v.Auth = i18n.T("这个代理需要用户名和密码：向设置这台电脑的人要。", "This proxy asks for a user name and password: ask whoever set up this computer.")
	}
	return v
}

var lanSetupPage = template.Must(template.New("setup").Parse(`<!doctype html>
<html lang="{{.Lang}}"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
<style>
:root { color-scheme: light dark; --ink: #1d1d1f; --mute: #6e6e73; --hair: #d2d2d7; --card: #fff; --bg: #f5f5f7; --good: #1f8a4c; }
@media (prefers-color-scheme: dark) { :root { --ink: #f5f5f7; --mute: #a1a1a6; --hair: #3a3a3c; --card: #1c1c1e; --bg: #000; --good: #4cd17e; } }
body { margin: 0; padding: 24px 16px 40px; background: var(--bg); color: var(--ink); font: 15px/1.5 -apple-system, system-ui, "PingFang SC", "Hiragino Sans", sans-serif; }
main { max-width: 520px; margin: 0 auto; }
h1 { font-size: 22px; margin: 0 0 6px; }
p { margin: 0 0 14px; color: var(--mute); }
.card { background: var(--card); border: 1px solid var(--hair); border-radius: 12px; padding: 14px 16px; margin-bottom: 14px; }
.kv { display: flex; align-items: baseline; gap: 12px; padding: 6px 0; }
.kv + .kv { border-top: 1px solid var(--hair); }
.kv span { color: var(--mute); font-size: 13px; width: 64px; flex: none; }
button.v { all: unset; cursor: pointer; font: 600 20px/1.3 ui-monospace, Menlo, monospace; word-break: break-all; }
button.v.small { font-size: 14px; }
.tap { font-size: 12px; color: var(--mute); margin-top: 4px; }
.tap.ok { color: var(--good); }
h2 { font-size: 15px; margin: 0 0 4px; }
.step + .step { margin-top: 12px; padding-top: 12px; border-top: 1px solid var(--hair); }
.step p { margin: 0; color: var(--ink); font-size: 14px; }
.note { font-size: 13px; }
</style></head><body><main>
<h1>{{.Title}}</h1>
<p>{{.Lead}}</p>
<div class="card">
<div class="kv"><span>{{.ServerL}}</span><button class="v" data-copy="{{.IP}}">{{.IP}}</button></div>
<div class="kv"><span>{{.PortL}}</span><button class="v" data-copy="{{.Port}}">{{.Port}}</button></div>
<div class="kv"><span>PAC</span><button class="v small" data-copy="{{.PAC}}" aria-label="{{.PACL}}">{{.PAC}}</button></div>
<div class="tap" id="tap">{{.Tap}}</div>
</div>
{{if .Auth}}<p class="note">{{.Auth}}</p>{{end}}
<div class="card">{{range .Steps}}<div class="step"><h2>{{index . 0}}</h2><p>{{index . 1}}</p></div>{{end}}</div>
<p class="note">{{.Off}}</p>
</main>
<script>
document.querySelectorAll("[data-copy]").forEach(function (b) {
  b.addEventListener("click", function () {
    var t = document.createElement("textarea");
    t.value = b.getAttribute("data-copy"); t.setAttribute("readonly", ""); t.style.position = "fixed"; t.style.opacity = "0";
    document.body.appendChild(t); t.select(); t.setSelectionRange(0, t.value.length);
    var ok = false; try { ok = document.execCommand("copy"); } catch (e) {}
    document.body.removeChild(t);
    var tap = document.getElementById("tap");
    if (ok) { tap.textContent = "{{.Copied}} " + t.value; tap.className = "tap ok"; }
  });
});
</script>
</body></html>
`))
