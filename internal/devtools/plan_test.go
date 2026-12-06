package devtools

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// A plan writes nothing, and committing it writes exactly its After.
func TestPlanIsWhatIsWritten(t *testing.T) {
	applies(t)
	o := opts(t)
	put(t, o.path(shellFile), "export A=1\n")
	c, err := Plan(o, Shell, KindApply)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Files) != 1 || c.Files[0].File != "~/.zshenv" || c.Files[0].Before != "export A=1\n" {
		t.Fatalf("%+v", c)
	}
	if get(t, o.path(shellFile)) != "export A=1\n" {
		t.Fatal("the plan wrote")
	}
	if err := Commit(o, c); err != nil {
		t.Fatal(err)
	}
	if got := get(t, o.path(shellFile)); got != c.Files[0].After {
		t.Errorf("wrote %q, planned %q", got, c.Files[0].After)
	}
	// And Apply writes the same.
	o2 := opts(t)
	put(t, o2.path(shellFile), "export A=1\n")
	if err := Apply(o2, Shell); err != nil {
		t.Fatal(err)
	}
	if get(t, o2.path(shellFile)) != c.Files[0].After {
		t.Error("Apply and the plan differ")
	}
}

// What a preview showed must still be what is there when it is written.
func TestCommitRefusesAChangedFile(t *testing.T) {
	applies(t)
	o := opts(t)
	put(t, o.path(sshFile), "Host a\n")
	c, err := Plan(o, GitSSH, KindApply)
	if err != nil {
		t.Fatal(err)
	}
	put(t, o.path(sshFile), "Host b\n")
	if err := Commit(o, c); !errors.Is(err, ErrChanged) {
		t.Fatalf("err %v", err)
	}
	if get(t, o.path(sshFile)) != "Host b\n" {
		t.Error("it wrote anyway")
	}
}

func TestPlanColimaRemembers(t *testing.T) {
	applies(t)
	o := opts(t)
	put(t, o.path(colimaConfig), colimaSample)
	c, err := Plan(o, Dockerd, KindApply)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := o.loadWritten()[Dockerd]; ok {
		t.Fatal("the plan remembered")
	}
	d := c.Files[0].Diff(1)
	if !slices.ContainsFunc(d, func(l DiffLine) bool {
		return l.Op == '+' && strings.Contains(l.Text, "http-proxy: http://192.168.5.2:7899")
	}) {
		t.Errorf("diff %q", d)
	}
	if err := Commit(o, c); err != nil {
		t.Fatal(err)
	}
	if _, ok := o.loadWritten()[Dockerd]; !ok {
		t.Error("the commit didn't remember")
	}
	u, err := Plan(o, Dockerd, KindUndo)
	if err != nil || len(u.Files) != 1 || u.Files[0].After != colimaSample {
		t.Errorf("undo %v %+v", err, u)
	}
}

// An address that moved shows as the old line out and the new one in.
func TestPlanUpdateShowsThePort(t *testing.T) {
	applies(t)
	o := opts(t)
	put(t, o.path(sshFile), "Host a\n  User x\n")
	if err := Apply(o, GitSSH); err != nil {
		t.Fatal(err)
	}
	moved := o
	moved.Port = 7000
	c, err := Plan(moved, GitSSH, KindUpdate)
	if err != nil {
		t.Fatal(err)
	}
	var del, add []string
	for _, l := range c.Files[0].Diff(1) {
		switch l.Op {
		case '-':
			del = append(del, l.Text)
		case '+':
			add = append(add, l.Text)
		}
	}
	if strings.Join(del, "\n") == "" || !strings.Contains(strings.Join(del, "\n"), "7899") || !strings.Contains(strings.Join(add, "\n"), "7000") || strings.Contains(strings.Join(add, "\n"), "7899") {
		t.Errorf("- %q\n+ %q", del, add)
	}
}

// Asking for what is already there plans nothing to write.
func TestPlanNothingToDo(t *testing.T) {
	applies(t)
	o := opts(t)
	if err := Direct(o, GitHTTPS); err != nil {
		t.Fatal(err)
	}
	c, err := Plan(o, GitHTTPS, KindDirect)
	if err != nil || len(c.Files) != 0 {
		t.Errorf("%v %+v", err, c)
	}
	if c, err := Plan(o, Containers, KindUndo); err != nil || len(c.Files) != 0 {
		t.Errorf("%v %+v", err, c)
	}
}

func TestDiffHunks(t *testing.T) {
	a := "1\n2\n3\n4\n5\n6\n7\n8\n9\n"
	b := "1\n2\n3\n4\nfive\n6\n7\n8\n9\nten\n"
	got := FileChange{Before: a, After: b}.Diff(1)
	var s []string
	for _, l := range got {
		s = append(s, string(l.Op)+l.Text)
	}
	want := []string{"…", " 4", "-5", "+five", " 6", "…", " 9", "+ten"}
	if strings.Join(s, "|") != strings.Join(want, "|") {
		t.Errorf("got %q\nwant %q", s, want)
	}
	if d := (FileChange{Before: "", After: "x\n"}).Diff(2); len(d) != 1 || d[0] != (DiffLine{'+', "x"}) {
		t.Errorf("new file: %q", d)
	}
	if d := (FileChange{Before: a, After: a}).Diff(2); d != nil {
		t.Errorf("no change: %q", d)
	}
}

func TestAbsent(t *testing.T) {
	if Absent(nil) != nil {
		t.Error("named programs before detecting")
	}
	got := Absent([]Tool{{ID: Shell}, {ID: GitSSH}})
	if strings.Join(got, ",") != "Colima,Git,Go · pip · Homebrew" {
		t.Errorf("%q", got)
	}
	if got := Absent([]Tool{{ID: Dockerd}, {ID: Containers}, {ID: Shell}, {ID: Langs}, {ID: GitHTTPS}, {ID: GitSSH}}); got != nil {
		t.Errorf("%q", got)
	}
}
