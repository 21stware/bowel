package core

import (
	"strings"
	"testing"

	"github.com/oboo/moho/internal/routes"
	"gopkg.in/yaml.v3"
)

// backupGroups is the route groups of the config for in, by name, with
// what the core goes by to leave a node.
func backupGroups(t *testing.T, in Input) map[string]map[string]any {
	t.Helper()
	in.Mode, in.MixedPort, in.ProbePort, in.TestURL = "rule", 7899, 7900, "https://base.example/204"
	in.Providers = []ProviderRef{{ID: "a", Path: "a.yaml"}}
	in.Orders = map[string][]string{"ai": {"n1" + NodeSep + "a", "n2" + NodeSep + "a"}}
	out, err := BuildConfig(in)
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Groups []map[string]any `yaml:"proxy-groups"`
	}
	if err := yaml.Unmarshal(out, &cfg); err != nil {
		t.Fatal(err)
	}
	groups := map[string]map[string]any{}
	for _, g := range cfg.Groups {
		groups[g["name"].(string)] = g
	}
	return groups
}

// TestBackupLeavesADeadNode (issue 460): a route's fallback group tests its
// steps every minute and after two failed connections, where the automatic
// group keeps the test interval of the settings and the core's own count.
func TestBackupLeavesADeadNode(t *testing.T) {
	for name, all := range map[string][]routes.Route{"open": routes.Template(), "locked": lockedAI(t)} {
		t.Run(name, func(t *testing.T) {
			groups := backupGroups(t, Input{Routes: all})
			backup := groups["AI 服务·备用"]
			if backup["type"] != "fallback" || backup["interval"] != BackupInterval || backup["max-failed-times"] != BackupMaxFailed || backup["lazy"] != true {
				t.Errorf("backup group = %v", backup)
			}
			if _, set := backup["timeout"]; set {
				t.Errorf("backup group sets a timeout: %v", backup)
			}
			auto := groups["AI 服务·自动"]
			if auto["interval"] != DefaultOptions.URLTestInterval || auto["max-failed-times"] != nil {
				t.Errorf("automatic group = %v", auto)
			}
			steps := 0
			for n, g := range groups {
				if !strings.HasPrefix(n, "AI 服务·备用·") {
					continue
				}
				steps++
				// A step's own test is of the whole provider: left as it was.
				if g["max-failed-times"] != nil || (g["interval"] != nil && g["interval"] != DefaultOptions.URLTestInterval) {
					t.Errorf("step %s = %v", n, g)
				}
			}
			if steps != 2 {
				t.Errorf("%d steps in %v", steps, groups)
			}
		})
	}
}

// TestBackupIntervalNoLongerThanTheUsers: a test interval set under a
// minute holds for the fallback group too; a longer one doesn't slow it.
func TestBackupIntervalNoLongerThanTheUsers(t *testing.T) {
	for set, want := range map[int]int{20: 20, 900: BackupInterval} {
		groups := backupGroups(t, Input{Routes: routes.Template(), Options: Options{URLTestInterval: set}})
		if got := groups["AI 服务·备用"]["interval"]; got != want {
			t.Errorf("test interval %d: backup interval = %v, want %d", set, got, want)
		}
		if got := groups["AI 服务·自动"]["interval"]; got != set {
			t.Errorf("test interval %d: automatic interval = %v", set, got)
		}
	}
}
