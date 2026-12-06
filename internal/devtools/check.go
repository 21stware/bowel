package devtools

// Testing a tool: run what the tool itself runs, the way a terminal
// would, and see from its own account of the connection whether that went
// to bowel's port. A request that merely works proves nothing (it may have
// gone out directly), so each check reads where the tool connected:
//
//   - the terminal: curl, run by an interactive shell so it has the
//     shell's environment, reports the address it connected to, which with
//     a proxy is the proxy's;
//   - Git HTTPS: git ls-remote in that shell, with libcurl's trace, which
//     names the address it connected to;
//   - Git SSH: ssh -v names the ProxyCommand it runs, and the server's
//     banner can only arrive through it;
//   - docker pull: Colima's daemon reports its proxy, and asks the
//     registry for an image's manifest through it, storing nothing.
//
// Containers and Go · pip · Homebrew have no check: a container would
// have to be pulled and started, and the language tools take the
// terminal's environment, which the terminal's check covers.

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// What a check found.
const (
	CheckOK        = "ok"        // through bowel, and the request worked
	CheckDirect    = "direct"    // it went out without a proxy
	CheckElsewhere = "elsewhere" // through a proxy that isn't bowel's port: Via
	CheckFailed    = "failed"    // to bowel, but the request failed: Detail
	CheckCannot    = "cannot"    // the check couldn't run: Detail
)

// Check is the result of testing one tool.
type Check struct {
	Result string        `json:"result"`
	What   string        `json:"what"` // what was run, as a person would type it
	Via    string        `json:"via,omitempty"`
	Detail string        `json:"detail,omitempty"`
	Took   time.Duration `json:"took"`
}

func (c Check) OK() bool { return c.Result == CheckOK }

// Testable says whether a tool has a check.
func Testable(id string) bool {
	switch id {
	case Dockerd, Shell, GitHTTPS, GitSSH:
		return true
	}
	return false
}

// The addresses asked for: small answers, from hosts any proxy reaches.
const (
	checkURL   = "https://cp.cloudflare.com/generate_204"
	checkRepo  = "https://github.com/octocat/Hello-World"
	checkImage = "docker.io/library/hello-world:latest"
)

// Test runs a tool's check.
func Test(ctx context.Context, o Options, id string) Check {
	start := time.Now()
	var c Check
	switch id {
	case Shell:
		c = o.testShell(ctx)
	case GitHTTPS:
		c = o.testGitHTTPS(ctx)
	case GitSSH:
		c = o.testGitSSH(ctx)
	case Dockerd:
		c = o.testDockerd(ctx)
	default:
		c = Check{Result: CheckCannot, Detail: fmt.Sprintf("%s has no check", id)}
	}
	c.Took = time.Since(start)
	return c
}

func cannot(what string, err error) Check {
	return Check{Result: CheckCannot, What: what, Detail: err.Error()}
}

// inShell runs script in an interactive shell, as a terminal would. The
// script prints the mark before its answer: what comes before it is the
// rest of the output (a .zshrc may print too), after it the answer.
func (o Options) inShell(ctx context.Context, script string) (before, after string, err error) {
	name := o.shell()
	sh := ""
	if name != "" {
		sh = find(name)
	}
	if sh == "" {
		return "", "", fmt.Errorf("no zsh or bash")
	}
	out, err := o.cmd(ctx, sh, "-ic", script).CombinedOutput()
	if i := strings.LastIndex(string(out), "__BOWEL__"); i >= 0 {
		return string(out)[:i], string(out)[i+len("__BOWEL__"):], nil
	}
	if err == nil {
		err = fmt.Errorf("no answer")
	}
	return string(out), "", fmt.Errorf("%w: %s", err, lastLine(string(out)))
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func isLoopback(ip string) bool {
	p := net.ParseIP(ip)
	return p != nil && p.IsLoopback()
}

// judgeConn is a check from where a tool connected (ip, port) and whether
// what it asked for then worked.
func (o Options) judgeConn(what, ip string, port int, worked bool, detail string) Check {
	c := Check{What: what, Via: net.JoinHostPort(ip, strconv.Itoa(port))}
	switch {
	case port == o.Port && isLoopback(ip) && worked:
		c.Result = CheckOK
	case port == o.Port && isLoopback(ip):
		c.Result, c.Detail = CheckFailed, detail
	case port == 443 || port == 80 || port == 22:
		c.Result, c.Via = CheckDirect, ""
	default:
		c.Result = CheckElsewhere
	}
	return c
}

// ---- The terminal ----

func (o Options) testShell(ctx context.Context) Check {
	what := "curl " + checkURL
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	before, out, err := o.inShell(ctx, `curl -sS -o /dev/null --max-time 10 -w '__BOWEL__%{remote_ip} %{remote_port} %{http_code}\n' `+checkURL)
	if err != nil {
		return cannot(what, err)
	}
	ip, port, code, ok := parseCurl(out)
	if !ok {
		return cannot(what, fmt.Errorf("%s", lastLine(out)))
	}
	if port == 0 {
		// It never connected: curl's own words say to what it tried.
		return Check{Result: CheckCannot, What: what, Detail: lastLine(before)}
	}
	return o.judgeConn(what, ip, port, code >= 200 && code < 400, fmt.Sprintf("HTTP %d", code))
}

// parseCurl reads "ip port code" as -w printed it; with no connection
// the address is empty and the port 0.
func parseCurl(out string) (ip string, port, code int, ok bool) {
	line, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	f := strings.Fields(line)
	if len(f) == 2 {
		f = append([]string{""}, f...)
	}
	if len(f) != 3 {
		return "", 0, 0, false
	}
	port, err1 := strconv.Atoi(f[1])
	code, err2 := strconv.Atoi(f[2])
	if err1 != nil || err2 != nil {
		return "", 0, 0, false
	}
	return f[0], port, code, true
}

// ---- Git HTTPS ----

func (o Options) testGitHTTPS(ctx context.Context) Check {
	what := "git ls-remote " + checkRepo
	g := git()
	if g == "" {
		return cannot(what, fmt.Errorf("no git"))
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	trace, status, err := o.inShell(ctx, fmt.Sprintf(`GIT_TRACE_CURL=1 GIT_TRACE_CURL_NO_DATA=1 GIT_TERMINAL_PROMPT=0 %s ls-remote %s HEAD 2>&1; echo "__BOWEL__$?"`, quote(g), checkRepo))
	if err != nil {
		return cannot(what, err)
	}
	ip, port, ok := parseConnected(trace)
	if !ok {
		return Check{Result: CheckCannot, What: what, Detail: lastLine(trace)}
	}
	return o.judgeConn(what, ip, port, strings.TrimSpace(status) == "0", lastLine(trace))
}

var (
	curlConnected = regexp.MustCompile(`Connected to \S+ \(([^)]+)\) port (\d+)|Established connection to \S+ \((\S+) port (\d+)`)
	curlTrying    = regexp.MustCompile(`Trying \[?([0-9A-Fa-f:.]+?)\]?:(\d+)`)
	// What libcurl says once a connection is up, whichever version.
	curlUp = regexp.MustCompile(`CONNECT tunnel established|Establishing HTTP proxy tunnel|SSL connection using|ALPN: server`)
)

// parseConnected is the address a libcurl trace says it connected to:
// named outright, or else the last one it tried before the connection
// was up (it tries the next only when one fails).
func parseConnected(trace string) (ip string, port int, ok bool) {
	tried, triedPort := "", ""
	for _, l := range strings.Split(trace, "\n") {
		if m := curlConnected.FindStringSubmatch(l); m != nil {
			ip, p := m[1], m[2]
			if ip == "" {
				ip, p = m[3], m[4]
			}
			port, err := strconv.Atoi(p)
			return ip, port, err == nil
		}
		if m := curlTrying.FindStringSubmatch(l); m != nil {
			tried, triedPort = m[1], m[2]
			continue
		}
		if tried != "" && curlUp.MatchString(l) {
			port, err := strconv.Atoi(triedPort)
			return tried, port, err == nil
		}
	}
	return "", 0, false
}

// ---- Git SSH ----

var sshProxyCmd = regexp.MustCompile(`Executing proxy command: (.*)`)

// parseSSH reads ssh -v's account: the ProxyCommand it ran, if any, and
// whether the server's banner arrived.
func parseSSH(out string) (proxy string, banner bool) {
	if m := sshProxyCmd.FindStringSubmatch(out); m != nil {
		proxy = strings.TrimSpace(m[1])
	}
	return proxy, strings.Contains(out, "Remote protocol version")
}

func (o Options) testGitSSH(ctx context.Context) Check {
	what := "ssh -T git@github.com"
	ssh := find("ssh")
	if ssh == "" {
		return cannot(what, fmt.Errorf("no ssh"))
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	args := []string{"-v", "-T", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10"}
	if text, _ := read(o.path(sshFile)); text != "" {
		args = append(args, "-F", o.path(sshFile))
	}
	// Whether it may log in does not matter: the banner came through.
	out, _ := o.cmd(ctx, ssh, append(args, "git@github.com")...).CombinedOutput()
	proxy, banner := parseSSH(string(out))
	c := Check{What: what, Via: proxy}
	switch {
	case proxy == "":
		c.Result = CheckDirect
	case !strings.Contains(proxy, fmt.Sprintf("127.0.0.1:%d", o.Port)) && !strings.Contains(proxy, fmt.Sprintf("localhost:%d", o.Port)):
		c.Result = CheckElsewhere
	case banner:
		c.Result = CheckOK
	default:
		c.Result, c.Detail = CheckFailed, lastLine(string(out))
	}
	return c
}

// ---- docker pull ----

func (o Options) testDockerd(ctx context.Context) Check {
	what := "docker pull " + strings.TrimPrefix(checkImage, "docker.io/library/")
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	proxy, ok := o.daemonProxy(ctx)
	if !ok {
		return cannot(what, fmt.Errorf("Colima isn't running"))
	}
	c := Check{What: what, Via: proxy}
	switch {
	case proxy == "":
		c.Result, c.Via = CheckDirect, ""
		return c
	case portOf(proxy) != o.Port:
		c.Result = CheckElsewhere
		return c
	}
	code, body, err := o.engineGet(ctx, "/distribution/"+checkImage+"/json")
	switch {
	case err != nil:
		c.Result, c.Detail = CheckFailed, err.Error()
	case code != http.StatusOK:
		var e struct{ Message string }
		_ = json.Unmarshal(body, &e)
		c.Result, c.Detail = CheckFailed, fmt.Sprintf("HTTP %d %s", code, e.Message)
	default:
		c.Result = CheckOK
	}
	return c
}
