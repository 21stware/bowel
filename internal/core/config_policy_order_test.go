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
			want:   []string{"rbb.abc.com", "+.corp-bowel.cn", "rule-set:ads"},
		},
		{
			name:   "no broad user pattern puts the rest last",
			policy: map[string][]string{"+.corp-bowel.cn": {"B"}, "rbb.abc.com": {"X"}},
			user:   []string{"rbb.abc.com=X"},
			want:   []string{"rbb.abc.com", "+.corp-bowel.cn"},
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
