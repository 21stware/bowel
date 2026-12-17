package main

import (
	"errors"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/provider"
)

// askPack is where a bowel://add-pack link's service pack, at source,
// is asked about. Until the pack import lands it says so the way the link
// dialog says why a link can't be taken. The pack import (step 3) replaces
// this file with the real confirmation.
func (u *UI) askPack(source string) {
	u.askLink(provider.AddLink{}, errors.New(i18n.T("这个版本的 Bowel 还不能导入服务包", "This version of Bowel can't import service packs yet")))
}
