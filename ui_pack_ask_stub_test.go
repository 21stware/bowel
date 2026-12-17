package main

import (
	"testing"
	"time"
)

// Until the pack import lands, a pack link says this version can't import
// it. The pack import (step 3) removes this test with ui_pack_ask_stub.go.
func TestAskPackStub(t *testing.T) {
	u := snapUI()
	u.askPack("https://packs.example.com/p.yaml")
	tt := dialogParts(u.linkDialog)
	tt.Advance(time.Second)
	if !hasTextPart(tt, "打不开这个链接") || !hasTextPart(tt, "还不能导入服务包") {
		t.Errorf("the stub doesn't say packs can't be imported yet: %q", tt.Texts())
	}
	noUntracked(t, tt)
}
