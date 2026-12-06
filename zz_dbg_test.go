package main

import (
"testing"
"time"
)

func TestZZDbg(t *testing.T) {
	u, te := regionsFixture(t)
	t.Logf("before: group=%q x=%q sub=%q", u.routes.group, u.home.x, u.home.sub)
	if err := te.Click("＋ 筛选"); err != nil {
		t.Fatal(err)
	}
	te.Frame()
	t.Logf("menu: %q", te.Menu())
	t.Logf("open: group=%q x=%q sub=%q", u.routes.group, u.home.x, u.home.sub)
	if err := te.ChooseMenuItem("地区", "PH"); err != nil {
		t.Fatal(err)
	}
	t.Logf("chosen: group=%q x=%q sub=%q", u.routes.group, u.home.x, u.home.sub)
	te.Frame()
	t.Logf("after: group=%q x=%q sub=%q", u.routes.group, u.home.x, u.home.sub)
	for i := 0; i < 10; i++ {
		te.Advance(100 * time.Millisecond)
		t.Logf("adv %d: group=%q x=%q sub=%q menu=%q pal=%v", i, u.routes.group, u.home.x, u.home.sub, te.Menu(), te.HasText("地区 PH"))
	}
}
