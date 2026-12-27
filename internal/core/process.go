package core

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"net"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/idna"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/process"
)

// Processing (处理, docs/product-ia.md §10): the connections of the sites
// the user picked go through Bowel's own part, package process, before they
// leave. The core does no such thing itself, so the config makes a detour of
// it, by names that are the core's alone to see:
//
//	an app ─▶ core: the rules say "AI" ─▶ outbound bowel-process@AI (SOCKS5)
//	       ─▶ package process, which reads and changes the requests
//	       ─▶ listener bowel-processed, as the user of "AI" ─▶ AI
//
// The way out is chosen the first time, while the core still knows the app
// and the device; the second time the user name says it. So every rule, the
// exit lock and the modes hold as without the detour.

const (
	// ProcessedListener is where processed connections come back in.
	ProcessedListener = "bowel-processed"
	// ProcessPrefix begins the names of the outbounds that lead to package
	// process; the target the rules chose follows.
	ProcessPrefix = "bowel-process@"
	// processSites is the rule set of the user's sites, and processRules
	// the rules they go by: the config's own, each target by its detour.
	processSites = "bowel-process-sites"
	processRules = "bowel-process-rules"
)

// Processing is the detour, while the user has it on.
type Processing struct {
	Addr     string // where package process listens
	Pass     string // what it wants
	BackPort int    // where processed connections come back
	BackPass string
	// Sites are the user's: a domain stands for its subdomains too.
	Sites []string
}

// processUser is the user name that stands for target, both ways.
func processUser(target string, locked bool) string {
	sum := sha256.Sum256([]byte(target))
	name := hex.EncodeToString(sum[:8])
	if locked {
		return process.LockedPrefix + name
	}
	return "exit-" + name
}

// ProcessTarget is what the rules chose for a connection that goes through
// package process, by the outbound it left the core by.
func ProcessTarget(outbound string) (string, bool) {
	return strings.CutPrefix(outbound, ProcessPrefix)
}

// detour makes cfg, whose rules are made, send the sites of p through
// package process, and returns the listener they come back by.
func (p *Processing) detour(in Input, cfg map[string]any, rules []string) ([]string, map[string]any, error) {
	host, port, err := net.SplitHostPort(p.Addr)
	if err != nil {
		return nil, nil, err
	}
	number, err := strconv.Atoi(port)
	if err != nil {
		return nil, nil, err
	}
	locked := map[string]bool{}
	if in.locks() {
		for _, r := range in.Routes {
			locked[routes.Group(r)] = r.Locked
		}
	}
	var targets []string
	send := func(target string) string {
		switch target {
		case "REJECT", "REJECT-DROP", "PASS", "PASS-RULE":
			return target // refused, or not decided, is so before there is anything to read
		}
		if !slices.Contains(targets, target) {
			targets = append(targets, target)
		}
		return ProcessPrefix + target
	}
	subs := map[string][]string{}
	had, _ := cfg["sub-rules"].(map[string][]string)
	maps.Copy(subs, had)
	var through func(rules []string) []string
	through = func(rules []string) []string {
		out := make([]string, len(rules))
		for i, line := range rules {
			tp, _, target := ruleParts(line)
			if tp != "SUB-RULE" {
				out[i] = withRuleTarget(line, send(target))
				continue
			}
			name := processRules + "/" + target
			if _, done := subs[name]; !done {
				subs[name] = nil // one that names itself ends here
				subs[name] = through(had[target])
			}
			out[i] = withRuleTarget(line, name)
		}
		return out
	}
	subs[processRules] = through(rules)
	cfg["sub-rules"] = subs

	sets, _ := cfg["rule-providers"].(map[string]any)
	sets = maps.Clone(sets)
	if im, ok := cfg["rule-providers"].(map[string]map[string]any); ok { // a provider's own routing
		sets = map[string]any{}
		for k, v := range im {
			sets[k] = v
		}
	}
	if sets == nil {
		sets = map[string]any{}
	}
	payload := make([]string, len(p.Sites))
	for i, s := range p.Sites {
		payload[i] = "+." + s
	}
	sets[processSites] = map[string]any{"type": "inline", "behavior": "domain", "payload": payload}
	cfg["rule-providers"] = sets

	out, _ := cfg["proxies"].([]any)
	out = slices.Clone(out)
	// Back in, a connection goes where its user name says; one that a rule
	// sent to another address says "free", and meets the rules like any.
	var back []string
	users := []any{map[string]any{"username": process.FreeUser, "password": p.BackPass}}
	for _, target := range targets {
		user := processUser(target, locked[target])
		out = append(out, map[string]any{
			"name": ProcessPrefix + target, "type": "socks5", "server": host, "port": number,
			"username": user, "password": p.Pass, "udp": false,
		})
		users = append(users, map[string]any{"username": user, "password": p.BackPass})
		back = append(back, "AND,((IN-NAME,"+ProcessedListener+"),(IN-USER,"+user+")),"+target)
	}
	cfg["proxies"] = out

	const theirs = "(RULE-SET," + processSites + "),(NOT,((IN-NAME," + ProcessedListener + ")))"
	// QUIC can't be read here: refused, a site's client falls back to TCP.
	quic := "AND,((NETWORK,UDP),(DST-PORT,443)," + theirs + "),REJECT"
	in.Refused.add(quic, Refusal{"", WhyRead})
	first := append(back, quic, "SUB-RULE,(AND,((NETWORK,TCP),"+theirs+")),"+processRules)
	listener := map[string]any{
		"name": ProcessedListener, "type": "mixed", "listen": "127.0.0.1", "port": p.BackPort, "users": users, "udp": false,
	}
	return append(first, rules...), listener, nil
}

// ProcessSite is s as Processing.Sites has it, a domain, from what the user
// typed or pasted: a link, or a wildcard, says one too.
func ProcessSite(s string) (string, error) {
	d := strings.TrimSpace(s)
	if _, rest, ok := strings.Cut(d, "://"); ok {
		d = rest
	}
	if i := strings.IndexAny(d, "/?#"); i >= 0 {
		d = d[:i]
	}
	if host, _, err := net.SplitHostPort(d); err == nil {
		d = host
	}
	d = strings.TrimPrefix(strings.TrimPrefix(d, "*."), "+.")
	d = strings.Trim(d, ".")
	bad := fmt.Errorf(i18n.T("「%s」不是域名", "%s is not a domain"), strings.TrimSpace(s))
	if d == "" || net.ParseIP(d) != nil {
		return "", bad
	}
	d, err := idna.Lookup.ToASCII(d)
	if err != nil || len(d) > 253 {
		return "", bad
	}
	return d, nil
}
