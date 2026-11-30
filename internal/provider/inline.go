package provider

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/dlclark/regexp2"
	"gopkg.in/yaml.v3"
)

// clashProxies are the nodes a Clash config writes out itself: its own
// `proxies`, then those of its `type: inline` proxy-providers. inline says
// whether any came from an inline provider. Anything but a Clash config has
// none.
func clashProxies(data []byte) (list []map[string]any, inline bool) {
	var doc map[string]any
	if yaml.Unmarshal(data, &doc) != nil || doc == nil {
		return nil, false
	}
	own, _ := doc["proxies"].([]any)
	for _, p := range own {
		if m, isMap := p.(map[string]any); isMap {
			list = append(list, m)
		}
	}
	more := inlineNodes(doc)
	return append(list, more...), len(more) > 0
}

// inlineNodes are the nodes of a config's `type: inline` proxy-providers
// as the core keeps them: each provider's filter and exclude-filter applied
// (split on backticks, as the core does), a name given twice kept once.
// A filter regexp2 can't read keeps every node, so that none is lost to it.
func inlineNodes(doc map[string]any) []map[string]any {
	providers, _ := doc["proxy-providers"].(map[string]any)
	names := make([]string, 0, len(providers))
	for n := range providers {
		names = append(names, n)
	}
	slices.Sort(names) // the same node wins a clash of names each time
	seen := map[string]bool{}
	var out []map[string]any
	for _, n := range names {
		pv, _ := providers[n].(map[string]any)
		if !strings.EqualFold(fmt.Sprint(pv["type"]), "inline") {
			continue
		}
		keep, drop := patterns(pv["filter"]), patterns(pv["exclude-filter"])
		payload, _ := pv["payload"].([]any)
		for _, p := range payload {
			m, isMap := p.(map[string]any)
			if !isMap {
				continue
			}
			name := fmt.Sprint(m["name"])
			if m["name"] == nil || seen[name] || (len(keep) > 0 && !anyMatch(keep, name)) || anyMatch(drop, name) {
				continue
			}
			seen[name] = true
			out = append(out, m)
		}
	}
	return out
}

func patterns(v any) []*regexp2.Regexp {
	s, _ := v.(string)
	if s == "" {
		return nil
	}
	var out []*regexp2.Regexp
	for _, f := range strings.Split(s, "`") {
		re, err := regexp2.Compile(f, regexp2.None)
		if err != nil {
			return nil
		}
		re.MatchTimeout = 100 * time.Millisecond // a subscription's filter must not stall reading it
		out = append(out, re)
	}
	return out
}

func anyMatch(res []*regexp2.Regexp, name string) bool {
	for _, re := range res {
		if ok, _ := re.MatchString(name); ok {
			return true
		}
	}
	return false
}

// Payload is what the core is to read as provider id's nodes when its file
// is a Clash config with inline proxy-providers: its own proxies and theirs.
// It is nil for every other file, which the core reads by its path.
func (s *Store) Payload(id string) []map[string]any {
	b, err := os.ReadFile(s.Path(id))
	if err != nil {
		return nil
	}
	if list, inline := clashProxies(b); inline {
		return list
	}
	return nil
}

// str is a YAML scalar as text: a node may be named 123 or true.
func str(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}
