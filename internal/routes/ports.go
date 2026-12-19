package routes

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/oboo/moho/internal/i18n"
)

// A rule for ports (KindPort) has for its value the ports, as the core
// writes a list of them in a rule ("22", "3478-3481/5349"), held to one
// network by "tcp:" or "udp:" before them. Without one it takes both. The
// core writes the first as DST-PORT,22 and the second as
// AND,((NETWORK,UDP),(DST-PORT,3478-3481/5349)).

// maxPortRanges is as many ranges as the core takes in one rule.
const maxPortRanges = 28

// splitPorts is a port rule's value cut into its network ("" for both)
// and its ports.
func splitPorts(v string) (network, ports string) {
	if n, p, ok := strings.Cut(v, ":"); ok {
		return n, p
	}
	return "", v
}

// portRange is one item of a list of ports: a port, or the ports from lo
// to hi.
type portRange struct{ lo, hi uint16 }

func (r portRange) String() string {
	if r.lo == r.hi {
		return strconv.Itoa(int(r.lo))
	}
	return fmt.Sprintf("%d-%d", r.lo, r.hi)
}

// readPorts reads a list of ports and ranges, split by "/", "," or spaces.
func readPorts(s string) ([]portRange, bool) {
	items := strings.FieldsFunc(s, func(c rune) bool { return strings.ContainsRune("/,，、 \t", c) })
	if len(items) == 0 || len(items) > maxPortRanges {
		return nil, false
	}
	out := make([]portRange, 0, len(items))
	for _, it := range items {
		a, b, isRange := strings.Cut(it, "-")
		lo, err := strconv.ParseUint(a, 10, 16)
		hi := lo
		if err == nil && isRange {
			hi, err = strconv.ParseUint(b, 10, 16)
		}
		if err != nil || lo == 0 || hi < lo {
			return nil, false
		}
		out = append(out, portRange{uint16(lo), uint16(hi)})
	}
	return out, true
}

// portsHold says whether ports, as a rule's value has them, hold port.
func portsHold(ports string, port uint16) bool {
	list, _ := readPorts(ports)
	for _, r := range list {
		if r.lo <= port && port <= r.hi {
			return true
		}
	}
	return false
}

// cutNetwork takes "tcp" or "udp" off either end of s, set apart by a
// space, a colon or a slash: "udp 3478", "tcp:22", "51820/udp".
func cutNetwork(s string) (network, rest string) {
	for _, n := range []string{"tcp", "udp"} {
		if r, ok := strings.CutPrefix(s, n); ok && r != "" && strings.ContainsRune(" :/", rune(r[0])) {
			return n, strings.TrimSpace(r[1:])
		}
		if r, ok := strings.CutSuffix(s, n); ok && r != "" && strings.ContainsRune(" :/", rune(r[len(r)-1])) {
			return n, strings.TrimSpace(r[:len(r)-1])
		}
	}
	return "", s
}

// looksLikePorts says whether s is written as ports are, and as no domain,
// address or list's name is: digits, ranges and the marks between them,
// with a network before or after.
func looksLikePorts(s string) bool {
	_, rest := cutNetwork(strings.ToLower(strings.TrimSpace(s)))
	return rest != "" && strings.ContainsAny(rest, "0123456789") &&
		!strings.ContainsFunc(rest, func(c rune) bool { return !strings.ContainsRune("0123456789-/,，、 \t", c) })
}

// everyone are the ports a rule can't take: every site uses them, so a
// rule for one would take far more than the traffic it is meant for.
// 53 is DNS, 80 and 443 the web, over TCP and over UDP (QUIC).
var everyone = []uint16{53, 80, 443}

// parsePorts reads ports as people write them: 22, 6881-6889, 3478/5349
// or 80,8080, with tcp or udp before or after to hold the rule to one
// network (udp 3478-3481, 51820/udp). The value is as splitPorts reads it.
func parsePorts(s string) (string, error) {
	network, rest := cutNetwork(strings.ToLower(strings.TrimSpace(s)))
	list, ok := readPorts(rest)
	if !ok {
		return "", fmt.Errorf(i18n.T("不是端口或端口范围: %s", "Not a port or a range of ports: %s"), s)
	}
	for _, r := range list {
		for _, p := range everyone {
			if r.lo <= p && p <= r.hi {
				if p == 53 {
					return "", errors.New(i18n.T("53 是 DNS 的端口，所有域名的查询都经过它，不能按它分流。", "Port 53 is DNS, which every name is looked up by: a rule can't go by it."))
				}
				return "", fmt.Errorf(i18n.T("所有网站都用 %d 端口，按它分流会带走全部网页的连接。要让一个网站走这里，写它的域名。", "Every website uses port %d: a rule for it would take all web traffic. To send a site here, add its domain."), p)
			}
		}
	}
	parts := make([]string, len(list))
	for i, r := range list {
		parts[i] = r.String()
	}
	v := strings.Join(parts, "/")
	if network != "" {
		v = network + ":" + v
	}
	return v, nil
}

// portAnd is a rule for ports held to a network as UserRule.Mihomo writes
// it, with or without a target after it.
var portAnd = regexp.MustCompile(`(?i)^AND,\(\(NETWORK,(TCP|UDP)\),\(DST-PORT,([0-9/-]+)\)\)(,.*)?$`)

// PortRule reads a rule for ports as mihomo writes it, a target after it
// or not: DST-PORT,22 or the AND of NETWORK and DST-PORT that
// UserRule.Mihomo writes. network is "tcp", "udp" or "" for both; ok is
// false for any other rule.
func PortRule(text string) (network, ports string, ok bool) {
	s := strings.TrimSpace(text)
	if m := portAnd.FindStringSubmatch(s); m != nil {
		return strings.ToLower(m[1]), m[2], true
	}
	kind, rest, found := strings.Cut(s, ",")
	if !found || !strings.EqualFold(strings.TrimSpace(kind), "DST-PORT") {
		return "", "", false
	}
	ports, _, _ = strings.Cut(rest, ",")
	return "", strings.TrimSpace(ports), true
}

// Conn is a connection as it is tested against the rules: to a host (a
// domain or an address, or "" for any) on a port (0 for none given), over
// TCP unless UDP is set.
type Conn struct {
	Host string
	Port uint16
	UDP  bool
}

// ParseConn reads what is typed to test where a connection would go: a
// domain or an address, as a rule takes them (a pasted link too), with a
// port after it (example.com:22, [2001:db8::1]:8443, or :22 alone for any
// host on it), and "udp" before it for UDP.
func ParseConn(text string) (Conn, error) {
	var t Conn
	s := strings.TrimSpace(text)
	if network, rest := cutNetwork(strings.ToLower(s)); network != "" && strings.HasPrefix(strings.ToLower(s), network) {
		t.UDP, s = network == "udp", s[len(s)-len(rest):]
	}
	if strings.Contains(s, "://") {
		if u, err := url.Parse(s); err == nil && u.Hostname() != "" {
			s = u.Host
		}
	}
	s, _, _ = strings.Cut(s, "/")
	if h, p, err := net.SplitHostPort(s); err == nil {
		n, err := strconv.ParseUint(p, 10, 16)
		if err != nil || n == 0 {
			return Conn{}, fmt.Errorf(i18n.T("不是端口: %s", "Not a port: %s"), p)
		}
		t.Port, s = uint16(n), h
		if s == "" {
			return t, nil
		}
	}
	if r, err := ParseRule(KindDomain, s, ""); err == nil {
		t.Host = r.Value
		return t, nil
	}
	r, err := ParseRule(KindIP, s, "")
	if err != nil {
		return Conn{}, err
	}
	t.Host, _, _ = strings.Cut(r.Value, "/")
	return t, nil
}

// ObservationPort constrains the connections shown for a URL without
// supplying an implicit port to the rule matcher.
func (t Conn) ObservationPort(text string) uint16 {
	if t.Port != 0 {
		return t.Port
	}
	_, target := cutNetwork(strings.ToLower(strings.TrimSpace(text)))
	switch {
	case strings.HasPrefix(target, "https://"):
		return 443
	case strings.HasPrefix(target, "http://"):
		return 80
	}
	return 0
}

// String is the target as it is typed: example.com:22.
func (t Conn) String() string {
	s := t.Host
	if t.Port != 0 {
		s = net.JoinHostPort(t.Host, strconv.Itoa(int(t.Port)))
	}
	if t.UDP {
		s = "udp " + s
	}
	return s
}

// portShown is a port rule's value as people read it: TCP 22, UDP
// 3478-3481, or 端口 6881-6889 for both.
func portShown(v string) string {
	network, ports := splitPorts(v)
	ports = strings.ReplaceAll(ports, "/", ", ")
	if network == "" {
		return fmt.Sprintf(i18n.T("端口 %s", "Port %s"), ports)
	}
	return strings.ToUpper(network) + " " + ports
}
