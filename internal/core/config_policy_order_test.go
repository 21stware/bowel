package core

import (
	"bytes"
	"testing"

	"gopkg.in/yaml.v3"
)

// Bowel's own policy patterns (a VPN's domains, a locked route group's names)
// must be asked before the user's geosite and rule-set patterns, which match
// names broadly. The core takes the first pattern that matches.
func TestOrderedPolicyPlacesBowelPatternsBeforeBroadUserPatterns(t *testing.T) {
	cases := []struct {
		name   string
		policy map[string][]string
		user   []string
		want   []string
	}{
		{
			name:   "VPN domain before a geosite entry",
			policy: map[string][]string{"+.corp-bowel.cn": {"B"}, "geosite:cn": {"A"}},
			user:   []string{"geosite:cn=A"},
			want:   []string{"+.corp-bowel.cn", "geosite:cn"},
		},
		{
			name:   "locked group before a geosite entry with a catch-all",
			policy: map[string][]string{"+.claude.ai": {"L"}, "+.chatgpt.com": {"L"}, "geosite:geolocation-!cn": {"A"}},
			user:   []string{"geosite:geolocation-!cn=A"},
			want:   []string{"+.chatgpt.com", "+.claude.ai", "geosite:geolocation-!cn"},
		},
		{
			name:   "user whole names keep their order and stay before a rule set",
			policy: map[string][]string{"+.corp-bowel.cn": {"B"}, "rbb.abc.com": {"X"}, "rule-set:ads": {"R"}},
			user:   []string{"rbb.abc.com=X", "rule-set:ads=R"},
			want:   []string{"+.corp-bowel.cn", "rbb.abc.com", "rule-set:ads"},
		},
		{
			name:   "locked group's whole name beats a user wildcard; its geosite rule comes after user whole names",
			policy: map[string][]string{"geosite:netflix": {"L"}, "www.held.bowel-test.dev": {"L"}, "+.bowel-test.dev": {"A"}, "geosite:cn": {"A"}},
			user:   []string{"+.bowel-test.dev=A", "geosite:cn=A"},
			want:   []string{"www.held.bowel-test.dev", "+.bowel-test.dev", "geosite:netflix", "geosite:cn"},
		},
		{
			name:   "issue case: whole name and VPN domain before geosite:cn",
			policy: map[string][]string{"rbb.abc.com": {"X"}, "+.abc.com": {"B"}, "geosite:cn": {"A"}},
			user:   []string{"rbb.abc.com=X", "+.abc.com=B", "geosite:cn=A"},
			want:   []string{"rbb.abc.com", "+.abc.com", "geosite:cn"},
		},
		{
			name:   "with only whole names from the user, the rest still goes first",
			policy: map[string][]string{"+.corp-bowel.cn": {"B"}, "rbb.abc.com": {"X"}},
			user:   []string{"rbb.abc.com=X"},
			want:   []string{"+.corp-bowel.cn", "rbb.abc.com"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b, err := yaml.Marshal(orderedPolicy(c.policy, c.user))
			if err != nil {
				t.Fatal(err)
			}
			last := -1
			for _, k := range c.want {
				i := bytes.Index(b, []byte(k+":"))
				if i < 0 {
					i = bytes.Index(b, []byte(k+"\""))
				}
				if i <= last {
					t.Fatalf("key %q out of order in:\n%s", k, b)
				}
				last = i
			}
		})
	}
}
