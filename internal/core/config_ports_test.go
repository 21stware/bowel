package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oboo/moho/internal/devnet"
	"github.com/oboo/moho/internal/routes"
)

// portUsers are rules for ports of each network, in the AI group.
var portUsers = []routes.UserRule{
	{Kind: routes.KindPort, Value: "6881-6889/51413", Route: "ai"},
	{Kind: routes.KindPort, Value: "tcp:22", Route: "ai"},
	{Kind: routes.KindPort, Value: "udp:3478-3481", Route: "ai"},
}

// TestPortHolds: in a locked group a rule for ports of both networks is
// held as any rule is, one for UDP by its ports alone, one for TCP not at
// all: it has no UDP.
func TestPortHolds(t *testing.T) {
	_, rules, _ := lockConfig(t, Input{Routes: lockedWith(portUsers), UserRules: portUsers, Mode: "rule"})
	for _, want := range []string{
		"DST-PORT,6881-6889/51413,AI 服务",
		"AND,((NETWORK,UDP),(DST-PORT,6881-6889/51413)),REJECT",
		"AND,((NETWORK,TCP),(DST-PORT,22)),AI 服务",
		"AND,((NETWORK,UDP),(DST-PORT,3478-3481)),AI 服务",
		"AND,((NETWORK,UDP),(DST-PORT,3478-3481)),REJECT",
	} {
		if !has(rules, want) {
			t.Errorf("no %s in\n%s", want, strings.Join(rules, "\n"))
		}
	}
	for _, r := range rules {
		if strings.Contains(r, "DST-PORT,22)") && strings.HasSuffix(r, "REJECT") {
			t.Errorf("TCP's rule is held: %s", r)
		}
	}
}

// The real core takes rules for ports, and their holds, as they are
// written.
func TestPortRulesAccepted(t *testing.T) {
	bin, geo := bundledMihomo(t)
	dir := coreDir(t, geo)
	var p routes.Plan
	p.SetLocked("ai", true)
	in := devInput("rule", devnet.Overlay{})
	in.Routes, in.UserRules = routes.Build(p, portUsers), portUsers
	b, err := BuildConfig(in)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(bin, "-t", "-d", dir, "-f", path).CombinedOutput(); err != nil {
		t.Errorf("%v\n%s\n%s", err, out, b)
	}
}
