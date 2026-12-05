package main

// Skins: the interface's looks as a whole. A skin is a palette for the
// light Mac and one for the dark, or one only, which it keeps whatever the
// Mac is set to; its faces, for text and for the big type; how round its
// corners are; a glow for the big type and what is pressed; and a texture
// laid over the window, under nothing that takes input. What the
// interface does stays the same in every skin: only how it is drawn
// changes. The theme color stays the user's, but picking a skin picks its
// own with it (skinPick).

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

type skin struct {
	id     string
	zh, en string
	// note says what it is like, in each language.
	noteZh, noteEn string
	// light and dark are its palettes; one nil, it keeps the other.
	light, dark *pal
	// accent is the theme color picking it sets.
	accent string
}

func (k *skin) name() string { return i18n.T(k.zh, k.en) }
func (k *skin) note() string { return i18n.T(k.noteZh, k.noteEn) }

// pal is its palette for a Mac in the dark or not.
func (k *skin) pal(dark bool) *pal {
	if k.light == nil || dark && k.dark != nil {
		return k.dark
	}
	return k.light
}

// fixed is the appearance it keeps, "" when it follows the setting.
func (k *skin) fixed() string {
	switch {
	case k.light == nil:
		return "dark"
	case k.dark == nil:
		return "light"
	}
	return ""
}

// The skins' faces. Jost and IBM Plex Mono are bundled (registerFonts);
// the rest are the desktop's, each falling to a face that is there. A
// desktop without the Mac's monospace faces gets the bundled one, not
// whichever its system calls monospace.
const (
	faceMono    = "SF Mono, Menlo, IBM Plex Mono, PingFang SC, monospace"
	facePlex    = "IBM Plex Mono, Raise Sans, PingFang SC, monospace"
	faceJost    = "Jost, Raise Sans, PingFang SC, system-ui"
	faceSerif   = "Georgia, Songti SC, serif"
	faceDIN     = "DIN Alternate, Raise Sans, PingFang SC"
	faceFutura  = "Futura, Raise Sans, PingFang SC"
	faceRounded = "Arial Rounded MT Bold, Raise Sans, PingFang SC"
	faceDidot   = "Didot, Bodoni 72, Georgia, Songti SC, serif"
)

var (
	broadsheetLight = pal{
		paper: ui.Hex("#efe7d4"), paper2: ui.Hex("#e7dec8"), card: ui.Hex("#f5eedd"), sheet: ui.Hex("#f8f2e4"),
		ink: ui.Hex("#1b1712"), ink2: ui.Hex("#3e372d"), mute: ui.Hex("#7f7461"), faint: ui.Hex("#bcb098"),
		hair: ui.RGBA(27, 23, 18, .2), hair2: ui.RGBA(27, 23, 18, .09), hover: ui.RGBA(27, 23, 18, .04),
		signal: ui.Hex("#b3261e"), good: ui.Hex("#2f6b3a"), warn: ui.Hex("#a8700c"),
		route: map[string]ui.Color{"default": ui.Hex("#1f3f74"), "ai": ui.Hex("#6b3d7a"), "media": ui.Hex("#b3261e"), "dev": ui.Hex("#2b6a66"), "direct": ui.Hex("#8a8170")},
		font:  sans, display: faceSerif, round: .3, deco: decoBroadsheet, bake: true,
	}
	broadsheetDark = pal{
		dark:  true,
		paper: ui.Hex("#1a1814"), paper2: ui.Hex("#201d18"), card: ui.Hex("#24211b"), sheet: ui.Hex("#2a261f"),
		ink: ui.Hex("#efe6d0"), ink2: ui.Hex("#cdc3ab"), mute: ui.Hex("#8f8670"), faint: ui.Hex("#4e483b"),
		hair: ui.RGBA(239, 230, 208, .18), hair2: ui.RGBA(239, 230, 208, .08), hover: ui.RGBA(239, 230, 208, .04),
		signal: ui.Hex("#e0533f"), good: ui.Hex("#6fb87a"), warn: ui.Hex("#e2a540"),
		route: map[string]ui.Color{"default": ui.Hex("#7d9bd1"), "ai": ui.Hex("#b48ac4"), "media": ui.Hex("#e0705f"), "dev": ui.Hex("#66b3a9"), "direct": ui.Hex("#857c69")},
		font:  sans, display: faceSerif, round: .3, deco: decoBroadsheet, bake: true,
	}

	phosphorPal = pal{
		dark:  true,
		paper: ui.Hex("#050b07"), paper2: ui.Hex("#08120b"), card: ui.Hex("#0b170e"), sheet: ui.Hex("#0e1d12"),
		ink: ui.Hex("#a6ffbc"), ink2: ui.Hex("#74dc8f"), mute: ui.Hex("#3f8f55"), faint: ui.Hex("#1e4a2a"),
		hair: ui.RGBA(110, 255, 150, .2), hair2: ui.RGBA(110, 255, 150, .09), hover: ui.RGBA(110, 255, 150, .05),
		signal: ui.Hex("#ff5f4a"), good: ui.Hex("#5dff8a"), warn: ui.Hex("#ffc24a"),
		route: map[string]ui.Color{"default": ui.Hex("#46f08a"), "ai": ui.Hex("#f5c542"), "media": ui.Hex("#ff7a59"), "dev": ui.Hex("#39d5ff"), "direct": ui.Hex("#3f8f55")},
		font:  faceMono, display: faceMono, round: 0, glow: ui.RGBA(70, 240, 138, .55), deco: decoPhosphor,
	}

	neonPal = pal{
		dark:  true,
		paper: ui.Hex("#0d0a1f"), paper2: ui.Hex("#130f2b"), card: ui.Hex("#171233"), sheet: ui.Hex("#1c163f"),
		ink: ui.Hex("#f6f2ff"), ink2: ui.Hex("#cbc2f2"), mute: ui.Hex("#857cb6"), faint: ui.Hex("#3b3468"),
		hair: ui.RGBA(190, 160, 255, .18), hair2: ui.RGBA(190, 160, 255, .09), hover: ui.RGBA(190, 160, 255, .06),
		signal: ui.Hex("#ff3b6b"), good: ui.Hex("#2bffc6"), warn: ui.Hex("#ffd23f"),
		route: map[string]ui.Color{"default": ui.Hex("#3bd8ff"), "ai": ui.Hex("#b46bff"), "media": ui.Hex("#ff3fa4"), "dev": ui.Hex("#2bffc6"), "direct": ui.Hex("#6c6699")},
		font:  sans, display: faceFutura, round: 1.3, glow: ui.RGBA(255, 63, 164, .6), deco: decoNeon,
	}

	blueprintPal = pal{
		dark:  true,
		paper: ui.Hex("#0e3363"), paper2: ui.Hex("#113a6e"), card: ui.Hex("#123e76"), sheet: ui.Hex("#15457f"),
		ink: ui.Hex("#f0f7ff"), ink2: ui.Hex("#c7def6"), mute: ui.Hex("#86abd4"), faint: ui.Hex("#3f6ca3"),
		hair: ui.RGBA(220, 236, 255, .26), hair2: ui.RGBA(220, 236, 255, .11), hover: ui.RGBA(220, 236, 255, .06),
		signal: ui.Hex("#ff7a59"), good: ui.Hex("#7dffb3"), warn: ui.Hex("#ffd166"),
		route: map[string]ui.Color{"default": ui.Hex("#ffffff"), "ai": ui.Hex("#ffd166"), "media": ui.Hex("#ff8fa3"), "dev": ui.Hex("#7de3ff"), "direct": ui.Hex("#86abd4")},
		font:  sans, display: faceDIN, round: .25, deco: decoBlueprint,
	}

	sakuraLight = pal{
		paper: ui.Hex("#fbf2f0"), paper2: ui.Hex("#f6e7e4"), card: ui.Hex("#fff9f7"), sheet: ui.Hex("#fffbfa"),
		ink: ui.Hex("#2e1c23"), ink2: ui.Hex("#5c4049"), mute: ui.Hex("#a1838c"), faint: ui.Hex("#dcc2c8"),
		hair: ui.RGBA(120, 50, 70, .13), hair2: ui.RGBA(120, 50, 70, .065), hover: ui.RGBA(120, 50, 70, .035),
		signal: ui.Hex("#de4358"), good: ui.Hex("#3a9a6c"), warn: ui.Hex("#d18a24"),
		route: map[string]ui.Color{"default": ui.Hex("#6c7fd8"), "ai": ui.Hex("#a468d6"), "media": ui.Hex("#e45a8a"), "dev": ui.Hex("#35a6a1"), "direct": ui.Hex("#b49aa1")},
		font:  sans, display: faceRounded, round: 1.6, deco: decoSakura,
	}
	sakuraDark = pal{
		dark:  true,
		paper: ui.Hex("#1e1419"), paper2: ui.Hex("#24181e"), card: ui.Hex("#2a1c23"), sheet: ui.Hex("#302029"),
		ink: ui.Hex("#f8e9ee"), ink2: ui.Hex("#dcc3cc"), mute: ui.Hex("#a08590"), faint: ui.Hex("#56404a"),
		hair: ui.RGBA(255, 200, 220, .14), hair2: ui.RGBA(255, 200, 220, .07), hover: ui.RGBA(255, 200, 220, .045),
		signal: ui.Hex("#ff6b7f"), good: ui.Hex("#5fd39a"), warn: ui.Hex("#f2b04a"),
		route: map[string]ui.Color{"default": ui.Hex("#8e9cff"), "ai": ui.Hex("#c792ff"), "media": ui.Hex("#ff7fae"), "dev": ui.Hex("#4fd1c9"), "direct": ui.Hex("#8a7480")},
		font:  sans, display: faceRounded, round: 1.6, deco: decoSakura,
	}
)

// The second set: 山水 and 暮色, then 青瓷, 敦煌, 极光, 黑曜 and 孔版.
var (
	shanshuiLight = pal{
		paper: ui.Hex("#f1eee4"), paper2: ui.Hex("#e9e5d9"), card: ui.Hex("#f7f5ed"), sheet: ui.Hex("#faf8f1"),
		ink: ui.Hex("#1a1a18"), ink2: ui.Hex("#3d3d39"), mute: ui.Hex("#85837a"), faint: ui.Hex("#c2bfb3"),
		hair: ui.RGBA(26, 26, 24, .13), hair2: ui.RGBA(26, 26, 24, .065), hover: ui.RGBA(26, 26, 24, .035),
		signal: ui.Hex("#c8372d"), good: ui.Hex("#3f8468"), warn: ui.Hex("#a67c1a"),
		route: map[string]ui.Color{"default": ui.Hex("#3a5f8a"), "ai": ui.Hex("#6f5a8c"), "media": ui.Hex("#b5495b"), "dev": ui.Hex("#3f8f7a"), "direct": ui.Hex("#96948a")},
		font:  sans, display: faceSerif, round: .8, deco: decoShanshui, bake: true,
	}
	shanshuiDark = pal{
		dark:  true,
		paper: ui.Hex("#121413"), paper2: ui.Hex("#171918"), card: ui.Hex("#1b1d1c"), sheet: ui.Hex("#202322"),
		ink: ui.Hex("#ebe8de"), ink2: ui.Hex("#c8c5ba"), mute: ui.Hex("#86857c"), faint: ui.Hex("#454743"),
		hair: ui.RGBA(235, 232, 222, .13), hair2: ui.RGBA(235, 232, 222, .065), hover: ui.RGBA(235, 232, 222, .04),
		signal: ui.Hex("#e85a4c"), good: ui.Hex("#6dbb99"), warn: ui.Hex("#d9ad4c"),
		route: map[string]ui.Color{"default": ui.Hex("#7fa3d1"), "ai": ui.Hex("#a995cc"), "media": ui.Hex("#e0808f"), "dev": ui.Hex("#6fc4ad"), "direct": ui.Hex("#7a7a72")},
		font:  sans, display: faceSerif, round: .8, deco: decoShanshui, bake: true,
	}
	duskPal = pal{
		dark:  true,
		paper: ui.Hex("#15132b"), paper2: ui.Hex("#1a1733"), card: ui.Hex("#1f1b3a"), sheet: ui.Hex("#252043"),
		ink: ui.Hex("#f7efe9"), ink2: ui.Hex("#d6c9cf"), mute: ui.Hex("#9486a3"), faint: ui.Hex("#453c63"),
		hair: ui.RGBA(255, 225, 215, .15), hair2: ui.RGBA(255, 225, 215, .075), hover: ui.RGBA(255, 225, 215, .05),
		signal: ui.Hex("#ff6b6b"), good: ui.Hex("#7fe0b0"), warn: ui.Hex("#ffc66b"),
		route: map[string]ui.Color{"default": ui.Hex("#8fb0ff"), "ai": ui.Hex("#c9a0ff"), "media": ui.Hex("#ff8fb0"), "dev": ui.Hex("#6fe0d0"), "direct": ui.Hex("#7d7296")},
		font:  sans, display: faceSerif, round: 1.2, deco: decoDusk,
	}
)

var (
	celadonLight = pal{
		paper: ui.Hex("#e8efe8"), paper2: ui.Hex("#dee7de"), card: ui.Hex("#f1f6f0"), sheet: ui.Hex("#f6faf5"),
		ink: ui.Hex("#14231d"), ink2: ui.Hex("#33483f"), mute: ui.Hex("#6c8277"), faint: ui.Hex("#b3c4b8"),
		hair: ui.RGBA(20, 35, 29, .13), hair2: ui.RGBA(20, 35, 29, .065), hover: ui.RGBA(20, 35, 29, .035),
		signal: ui.Hex("#c4452f"), good: ui.Hex("#2f8a5c"), warn: ui.Hex("#b9801a"),
		route: map[string]ui.Color{"default": ui.Hex("#2f6f9e"), "ai": ui.Hex("#7a5aa8"), "media": ui.Hex("#c4567a"), "dev": ui.Hex("#1f8f86"), "direct": ui.Hex("#8d9b92")},
		font:  sans, display: faceSerif, round: 1.25, deco: decoCeladon,
	}
	celadonDark = pal{
		dark:  true,
		paper: ui.Hex("#0f1a17"), paper2: ui.Hex("#13201c"), card: ui.Hex("#172621"), sheet: ui.Hex("#1b2c26"),
		ink: ui.Hex("#e4f0e9"), ink2: ui.Hex("#bcd0c5"), mute: ui.Hex("#7d968a"), faint: ui.Hex("#3b5148"),
		hair: ui.RGBA(200, 235, 215, .13), hair2: ui.RGBA(200, 235, 215, .065), hover: ui.RGBA(200, 235, 215, .04),
		signal: ui.Hex("#f0705a"), good: ui.Hex("#5fcf98"), warn: ui.Hex("#e6b04e"),
		route: map[string]ui.Color{"default": ui.Hex("#6fb0dc"), "ai": ui.Hex("#b094dc"), "media": ui.Hex("#ee88a8"), "dev": ui.Hex("#4fd0c2"), "direct": ui.Hex("#6f857a")},
		font:  sans, display: faceSerif, round: 1.25, deco: decoCeladon,
	}

	dunhuangLight = pal{
		paper: ui.Hex("#ead9bb"), paper2: ui.Hex("#e2cfae"), card: ui.Hex("#f1e3c8"), sheet: ui.Hex("#f5e9d2"),
		ink: ui.Hex("#2a1a12"), ink2: ui.Hex("#4d3526"), mute: ui.Hex("#876c54"), faint: ui.Hex("#c4ad8a"),
		hair: ui.RGBA(42, 26, 18, .18), hair2: ui.RGBA(42, 26, 18, .085), hover: ui.RGBA(42, 26, 18, .04),
		signal: ui.Hex("#b8321f"), good: ui.Hex("#2f7a5e"), warn: ui.Hex("#b0700c"),
		route: map[string]ui.Color{"default": ui.Hex("#24528f"), "ai": ui.Hex("#7a4a8a"), "media": ui.Hex("#c2513a"), "dev": ui.Hex("#1f7f72"), "direct": ui.Hex("#96826a")},
		font:  sans, display: faceSerif, round: .6, deco: decoDunhuang, bake: true,
	}
	dunhuangDark = pal{
		dark:  true,
		paper: ui.Hex("#1c1410"), paper2: ui.Hex("#231914"), card: ui.Hex("#291d17"), sheet: ui.Hex("#30231b"),
		ink: ui.Hex("#f0dfc0"), ink2: ui.Hex("#d2bd99"), mute: ui.Hex("#97826a"), faint: ui.Hex("#54433a"),
		hair: ui.RGBA(240, 223, 192, .16), hair2: ui.RGBA(240, 223, 192, .075), hover: ui.RGBA(240, 223, 192, .04),
		signal: ui.Hex("#e8604a"), good: ui.Hex("#5fbf9c"), warn: ui.Hex("#e6aa48"),
		route: map[string]ui.Color{"default": ui.Hex("#6f9be0"), "ai": ui.Hex("#b98acb"), "media": ui.Hex("#ee7a62"), "dev": ui.Hex("#4fc4b0"), "direct": ui.Hex("#86735f")},
		font:  sans, display: faceSerif, round: .6, deco: decoDunhuang, bake: true,
	}

	auroraPal = pal{
		dark:  true,
		paper: ui.Hex("#0a1220"), paper2: ui.Hex("#0e1828"), card: ui.Hex("#111d30"), sheet: ui.Hex("#152338"),
		ink: ui.Hex("#e8f1fb"), ink2: ui.Hex("#bccbdf"), mute: ui.Hex("#7389a6"), faint: ui.Hex("#2f405a"),
		hair: ui.RGBA(180, 215, 255, .15), hair2: ui.RGBA(180, 215, 255, .075), hover: ui.RGBA(180, 215, 255, .05),
		signal: ui.Hex("#ff6b7a"), good: ui.Hex("#5ff0b0"), warn: ui.Hex("#ffcf6b"),
		route: map[string]ui.Color{"default": ui.Hex("#6cb6ff"), "ai": ui.Hex("#b79cff"), "media": ui.Hex("#ff8fc0"), "dev": ui.Hex("#4ff0d0"), "direct": ui.Hex("#5f7391")},
		font:  sans, display: faceDIN, round: 1.1, glow: ui.RGBA(95, 240, 176, .28), deco: decoAurora, bake: true,
	}

	obsidianPal = pal{
		dark:  true,
		paper: ui.Hex("#050505"), paper2: ui.Hex("#0a0a0a"), card: ui.Hex("#0f0f0e"), sheet: ui.Hex("#151514"),
		ink: ui.Hex("#f5f5f2"), ink2: ui.Hex("#c9c9c4"), mute: ui.Hex("#7c7c77"), faint: ui.Hex("#3a3a37"),
		hair: ui.RGBA(255, 255, 255, .14), hair2: ui.RGBA(255, 255, 255, .07), hover: ui.RGBA(255, 255, 255, .05),
		signal: ui.Hex("#ff4d3d"), good: ui.Hex("#3ddc84"), warn: ui.Hex("#ffb020"),
		route: map[string]ui.Color{"default": ui.Hex("#5b9dff"), "ai": ui.Hex("#b18cff"), "media": ui.Hex("#ff6fa0"), "dev": ui.Hex("#2ad4d4"), "direct": ui.Hex("#6a6a66")},
		font:  sans, display: faceDIN, round: .5, deco: decoObsidian,
	}

	risoPal = pal{
		paper: ui.Hex("#f4efe3"), paper2: ui.Hex("#ebe5d6"), card: ui.Hex("#faf6ec"), sheet: ui.Hex("#fdfaf2"),
		ink: ui.Hex("#1b2466"), ink2: ui.Hex("#3a4388"), mute: ui.Hex("#7c83ad"), faint: ui.Hex("#c3c6da"),
		hair: ui.RGBA(27, 36, 102, .18), hair2: ui.RGBA(27, 36, 102, .085), hover: ui.RGBA(27, 36, 102, .04),
		signal: ui.Hex("#f0425a"), good: ui.Hex("#1f9d6b"), warn: ui.Hex("#d99200"),
		route: map[string]ui.Color{"default": ui.Hex("#2b46d6"), "ai": ui.Hex("#8a3fd1"), "media": ui.Hex("#ff48a0"), "dev": ui.Hex("#00a39a"), "direct": ui.Hex("#9a9fbd")},
		font:  sans, display: faceFutura, round: .8, deco: decoRiso, bake: true,
	}
)

// 黑客军团: a terminal after dark. Next to 荧光屏's green tube it is a
// modern one: near-black, cold gray type, the terminal's muted colors for
// the routes, and one red, which is also what is under the pointer,
// darkened.
var mrRobotPal = pal{
	dark:  true,
	paper: ui.Hex("#0b0c0e"), paper2: ui.Hex("#121316"), card: ui.Hex("#16171a"), sheet: ui.Hex("#1e2024"),
	ink: ui.Hex("#f2f2f2"), ink2: ui.Hex("#bcbcbc"), mute: ui.Hex("#8a8d94"), faint: ui.Hex("#4a4d54"),
	hair: ui.RGBA(212, 212, 212, .15), hair2: ui.RGBA(212, 212, 212, .075), hover: ui.RGBA(224, 36, 43, .2),
	signal: ui.Hex("#ff2e3b"), good: ui.Hex("#6f9e72"), warn: ui.Hex("#e6c35c"),
	route: map[string]ui.Color{"default": ui.Hex("#7a9dd0"), "ai": ui.Hex("#b385b5"), "media": ui.Hex("#d9822b"), "dev": ui.Hex("#88c3c5"), "direct": ui.Hex("#6c7079")},
	font:  faceMono, display: faceMono, round: 0, glow: ui.RGBA(224, 36, 43, .3), deco: decoMrRobot,
	console: true,
}

// The Machine: a surveillance feed. Black, white type, and the three
// colors of its boxes: white for what is well, yellow for what is chosen,
// red for what failed. Labels are in capitals in a geometric face, data in
// a monospace.
var machinePal = pal{
	dark:  true,
	paper: ui.Hex("#050505"), paper2: ui.Hex("#101010"), card: ui.Hex("#0b0b0b"), sheet: ui.Hex("#141414"),
	ink: ui.Hex("#f4f4f2"), ink2: ui.Hex("#c9c9c6"), mute: ui.Hex("#8b8b88"), faint: ui.Hex("#3c3c3a"),
	hair: ui.RGBA(244, 244, 242, .24), hair2: ui.RGBA(244, 244, 242, .11), hover: ui.RGBA(244, 244, 242, .06),
	signal: ui.Hex("#ff453a"), good: ui.Hex("#f4f4f2"), warn: ui.Hex("#f2e02a"),
	route: map[string]ui.Color{"default": ui.Hex("#f4f4f2"), "ai": ui.Hex("#f2e02a"), "media": ui.Hex("#5ec98b"), "dev": ui.Hex("#4d8df7"), "direct": ui.Hex("#6e6e6b")},
	font:  facePlex, display: faceJost, label: faceJost, round: 0, deco: decoMachine,
	pick: "bracket", tags: "solid", marker: "box", caps: true, console: true,
}

// Samaritan: the other machine, all in one monospace over a fine grid,
// with one red. White, as it mostly is, or dark, as its maps are. Red is
// both what is chosen and what failed here, so a failure is a solid tag
// (console) among outlined ones.
var (
	samaritanLight = pal{
		paper: ui.Hex("#f4f4f1"), paper2: ui.Hex("#eaeae6"), card: ui.Hex("#fafaf8"), sheet: ui.Hex("#ffffff"),
		ink: ui.Hex("#101211"), ink2: ui.Hex("#343836"), mute: ui.Hex("#636965"), faint: ui.Hex("#b9bdb8"),
		hair: ui.RGBA(16, 18, 17, .22), hair2: ui.RGBA(16, 18, 17, .1), hover: ui.RGBA(16, 18, 17, .05),
		signal: ui.Hex("#c8141d"), good: ui.Hex("#101211"), warn: ui.Hex("#806200"),
		route: map[string]ui.Color{"default": ui.Hex("#101211"), "ai": ui.Hex("#e3202b"), "media": ui.Hex("#74683c"), "dev": ui.Hex("#3f6861"), "direct": ui.Hex("#9a9f9a")},
		font:  facePlex, display: facePlex, label: facePlex, round: 0, deco: decoSamaritan,
		pick: "block", tags: "outline", marker: "cross", caps: true, console: true,
	}
	samaritanDark = pal{
		dark:  true,
		paper: ui.Hex("#0d0f0e"), paper2: ui.Hex("#171a19"), card: ui.Hex("#121514"), sheet: ui.Hex("#1b1f1d"),
		ink: ui.Hex("#eceeea"), ink2: ui.Hex("#bfc4be"), mute: ui.Hex("#858b85"), faint: ui.Hex("#3d423e"),
		hair: ui.RGBA(236, 238, 234, .24), hair2: ui.RGBA(236, 238, 234, .1), hover: ui.RGBA(236, 238, 234, .06),
		signal: ui.Hex("#ff4b4f"), good: ui.Hex("#eceeea"), warn: ui.Hex("#d9bd62"),
		route: map[string]ui.Color{"default": ui.Hex("#eceeea"), "ai": ui.Hex("#e3202b"), "media": ui.Hex("#b9ae8c"), "dev": ui.Hex("#7fa39d"), "direct": ui.Hex("#555b56")},
		font:  facePlex, display: facePlex, label: facePlex, round: 0, deco: decoSamaritan,
		pick: "block", tags: "outline", marker: "cross", caps: true, console: true,
	}
)

// 圣诞: pine woods on Christmas Eve, lit warm, or a warm room the morning
// after the snow. Holly red to press, gold for the default route and, in
// the dark, the lines between the board's blocks, as candlelight; a
// high-contrast serif for big type, which glows gold in the dark. Snow
// lies on the controls' top edges (snow), a tree stands on the map
// (scene) and the button that matters most is wrapped as a gift (wrap).
var (
	christmasLight = pal{
		paper: ui.Hex("#f8f1e4"), paper2: ui.Hex("#efe3cc"), card: ui.Hex("#fcf7ee"), sheet: ui.Hex("#fdf9f2"),
		ink: ui.Hex("#1c2a20"), ink2: ui.Hex("#3d4a3e"), mute: ui.Hex("#8b826c"), faint: ui.Hex("#dccdb0"),
		hair: ui.RGBA(120, 60, 20, .14), hair2: ui.RGBA(120, 60, 20, .07), hover: ui.RGBA(120, 60, 20, .04),
		signal: ui.Hex("#c4261f"), good: ui.Hex("#1f6b43"), warn: ui.Hex("#b07d0f"),
		route: map[string]ui.Color{"default": ui.Hex("#1f6b43"), "ai": ui.Hex("#6a4fa6"), "media": ui.Hex("#c4261f"), "dev": ui.Hex("#b5821f"), "direct": ui.Hex("#a99b84")},
		font:  sans, display: faceDidot, round: 1.1, deco: decoChristmas, scene: sceneChristmas, snow: true, wrap: true,
	}
	christmasDark = pal{
		dark:  true,
		paper: ui.Hex("#0a1c14"), paper2: ui.Hex("#132d22"), card: ui.Hex("#14301f"), sheet: ui.Hex("#173524"),
		ink: ui.Hex("#fbf2df"), ink2: ui.Hex("#e6d9bc"), mute: ui.Hex("#a3b39f"), faint: ui.Hex("#38563f"),
		hair: ui.RGBA(244, 201, 93, .16), hair2: ui.RGBA(244, 201, 93, .07), hover: ui.RGBA(244, 201, 93, .05),
		signal: ui.Hex("#ff6a5c"), good: ui.Hex("#8fe0a8"), warn: ui.Hex("#f4c95d"),
		route: map[string]ui.Color{"default": ui.Hex("#f4c95d"), "ai": ui.Hex("#c9a8ff"), "media": ui.Hex("#ff6b5e"), "dev": ui.Hex("#6fd8c4"), "direct": ui.Hex("#7d9784")},
		font:  sans, display: faceDidot, round: 1.1, glow: ui.RGBA(255, 196, 90, .55), deco: decoChristmas, scene: sceneChristmas, snow: true, wrap: true,
	}
)

// skins are the looks to pick, in settings.Skins' order; the first is the
// default.
var skins = []skin{
	{id: "paper", zh: "纸墨", en: "Paper", noteZh: "暖白纸面与墨色，安静的报刊排版", noteEn: "Warm paper and ink, set quietly",
		light: &lightPal, dark: &darkPal, accent: "#DDFB4C"},
	{id: "broadsheet", zh: "报刊", en: "Broadsheet", noteZh: "新闻纸、衬线大标题与朱红", noteEn: "Newsprint, serif headlines and vermilion",
		light: &broadsheetLight, dark: &broadsheetDark, accent: "#B3261E"},
	{id: "phosphor", zh: "荧光屏", en: "Phosphor", noteZh: "绿色荧光的老终端：等宽字、扫描线、直角", noteEn: "An old green terminal: monospace, scan lines, square corners",
		dark: &phosphorPal, accent: "#46F08A"},
	{id: "neon", zh: "霓虹", en: "Neon", noteZh: "深夜紫底上发光的品红与青", noteEn: "Glowing magenta and cyan on midnight violet",
		dark: &neonPal, accent: "#FF3FA4"},
	{id: "blueprint", zh: "蓝图", en: "Blueprint", noteZh: "工程蓝底、网格与工程字体", noteEn: "Engineer's blue, a grid and drafting type",
		dark: &blueprintPal, accent: "#FFD166"},
	{id: "sakura", zh: "樱", en: "Sakura", noteZh: "樱花粉、圆润的角与飘落的花瓣", noteEn: "Blossom pink, soft corners and falling petals",
		light: &sakuraLight, dark: &sakuraDark, accent: "#E45A8A"},
	{id: "shanshui", zh: "山水", en: "Shanshui", noteZh: "宣纸、宋体与一方朱印，远山在雾里", noteEn: "Rice paper, serif type and a red seal, hills in the mist",
		light: &shanshuiLight, dark: &shanshuiDark, accent: "#C8372D"},
	{id: "celadon", zh: "青瓷", en: "Celadon", noteZh: "粉青釉色、衬线标题与细细的开片", noteEn: "Pale green glaze, serif headlines and a fine crackle",
		light: &celadonLight, dark: &celadonDark, accent: "#3E9C82"},
	{id: "dunhuang", zh: "敦煌", en: "Dunhuang", noteZh: "壁画的土黄、石青、石绿与朱砂", noteEn: "A mural's ochre, azurite, malachite and cinnabar",
		light: &dunhuangLight, dark: &dunhuangDark, accent: "#1E8573"},
	{id: "dusk", zh: "暮色", en: "Dusk", noteZh: "靛蓝的天沉向一线暖光", noteEn: "An indigo sky sinking to a line of warm light",
		dark: &duskPal, accent: "#FF9E7A"},
	{id: "aurora", zh: "极光", en: "Aurora", noteZh: "极夜深蓝上垂下的绿与紫，几点星", noteEn: "Curtains of green and violet over a polar night, and a few stars",
		dark: &auroraPal, accent: "#5FF0B0"},
	{id: "obsidian", zh: "黑曜", en: "Obsidian", noteZh: "纯黑、细线与一点余烬的橙", noteEn: "True black, hairlines and one ember of orange",
		dark: &obsidianPal, accent: "#FF7A1A"},
	{id: "riso", zh: "孔版", en: "Riso", noteZh: "孔版印刷：蓝墨、荧光粉与网点", noteEn: "Risograph: blue ink, fluorescent pink and halftone dots",
		light: &risoPal, accent: "#FF48A0"},
	{id: "mrrobot", zh: "黑客军团", en: "Mr. Robot", noteZh: "入夜的终端：近黑底、冷灰等宽字与一抹 fsociety 红", noteEn: "A terminal after dark: near-black, cold gray monospace and one fsociety red",
		dark: &mrRobotPal, accent: "#E0242B"},
	{id: "machine", zh: "The Machine", en: "The Machine", noteZh: "监控画面：黑底、白字、黄色的方框与角括号", noteEn: "A surveillance feed: black, white type, yellow boxes and corner brackets",
		dark: &machinePal, accent: "#F2E02A"},
	{id: "samaritan", zh: "Samaritan", en: "Samaritan", noteZh: "另一台机器：等宽字、细网格与一种红", noteEn: "The other machine: monospace, a fine grid and one red",
		light: &samaritanLight, dark: &samaritanDark, accent: "#E3202B"},
	{id: "christmas", zh: "圣诞", en: "Christmas", noteZh: "松林夜色、冬青红、彩灯花环与积雪", noteEn: "Pine woods at night, holly red, a garland of lights and fresh snow",
		light: &christmasLight, dark: &christmasDark, accent: "#C8302A"},
}

func skinByID(id string) *skin {
	for i := range skins {
		if skins[i].id == id {
			return &skins[i]
		}
	}
	return &skins[0]
}

// themeSkin is the skin the windows draw with, which each window's view
// sets (useLook) before it draws, as themeAccent.
var themeSkin = settings.Defaults.Skin

// themeStill is the setting that holds skins' motion still
// (settings.SkinStill), which useLook sets with the skin.
var themeStill bool

// useLook makes s's skin and theme color what is drawn next.
func useLook(s settings.Settings) {
	useAccent(s.Accent)
	themeSkin, themeStill = s.Skin, s.SkinStill
}

// skinMoves says whether what moves in a skin may move: not when the user
// asked skins to hold still, nor for a desktop that asks for less motion.
func skinMoves(pt *ui.Painter) bool {
	return !themeStill && !pt.Preferences().ReduceMotion
}

// appearanceOf is the appearance the Mac draws the windows' frames in: the
// setting's, or the one the skin keeps.
func appearanceOf(s settings.Settings) string {
	if f := skinByID(s.Skin).fixed(); f != "" {
		return f
	}
	return s.Appearance
}

// skinPick sets skin id and its theme color.
func skinPick(s *settings.Settings, id string) {
	s.Skin, s.Accent = id, skinByID(id).accent
}

// r is a corner radius in p's skin: square, as drawn, or rounder.
func (p *pal) r(v float32) float32 { return v * p.round }

// baseRadius is the toolkit's own radius for controls.
var baseRadius = ui.LightTheme().Radius

// applyTheme makes p the toolkit's theme for what is drawn: its colors,
// its corners and, when font, its face.
func applyTheme(c *ui.Context, p *pal, font bool) {
	t := *c.Theme()
	t.Dark = p.dark
	t.Background, t.Text, t.TextMuted, t.Border = p.paper, p.ink, p.mute, p.hair
	t.Surface, t.SurfaceHover = p.card, p.paper2
	accentTheme(&t, p)
	t.Inverse, t.InverseText = p.ink, p.paper
	t.Radius = baseRadius * p.round
	if font {
		t.Font = p.font
	}
	c.SetTheme(&t)
}

// disp is big type in p's skin: its display face, and its glow.
func disp(e ui.Element, p *pal) ui.Element {
	if p.display != "" && p.display != p.font {
		e.Font(p.display)
	}
	if p.glow.A > 0 {
		e.TextShadow(0, 0, 12, p.glow)
	}
	return e
}

// dispIn is disp for big type in col, which may be dimmed: only type in
// ink, or another color that stands out on the paper, glows.
func dispIn(e ui.Element, p *pal, col ui.Color) ui.Element {
	if p.glow.A > 0 && col != p.ink && contrast(col, p.paper) < 4.5 {
		q := *p
		q.glow = ui.Color{}
		return disp(e, &q)
	}
	return disp(e, p)
}

// mono says whether p sets its text in a monospace face, which is wider
// than the faces the layout was drawn for: what holds a fixed width asks.
func (p *pal) mono() bool { return p.font == faceMono || p.font == facePlex }

// lit is what is filled with the accent, glowing in a skin that glows,
// unless it has a terminal's manners: there only the big type glows.
func lit(e ui.Element, p *pal) ui.Element {
	if p.glow.A > 0 && !p.console {
		e.Shadow(0, 0, 14, 0, p.accent.Alpha(.5))
	}
	return e
}

// skinDeco lays p's texture over what is drawn before it in the element
// it is put in, taking no input and hidden from accessibility. place names
// the window, which keeps its texture baked (paintTexture).
func skinDeco(c *ui.Context, p *pal, place string) {
	if p.deco == nil || tvPlain() {
		return
	}
	q := *p
	q.still = !c.WindowActive()
	ui.Box(c.Key("skin-deco")).Absolute().Fill().IgnoreInput(true).AccessHidden(true).
		Draw(func(pt *ui.Painter, r ui.Rect) { paintTexture(pt, r, &q, place) })
	// Falling snow is its own layer, so that its frames paint it alone and
	// not the garland and the rest that hold still.
	if p.snow {
		ui.Box(c.Key("skin-snow")).Absolute().Fill().IgnoreInput(true).AccessHidden(true).
			Draw(func(pt *ui.Painter, r ui.Rect) { snowfall(pt, r, &q) })
	}
}

// vignette darkens r's edges with col, at alpha a.
func vignette(pt *ui.Painter, r ui.Rect, col ui.Color, a float32) {
	pt.FillRadialGradient(r, ui.RadialGradient{Stops: []ui.GradientStop{
		{Color: col.Alpha(0), At: 0}, {Color: col.Alpha(0), At: .55}, {Color: col.Alpha(a), At: 1},
	}}, 0)
}

// glowAt is a soft light of col at x, y, reaching rad.
func glowAt(pt *ui.Painter, x, y, rad float32, col ui.Color, a float32) {
	box := ui.Rect{X: x - rad, Y: y - rad, W: 2 * rad, H: 2 * rad}
	pt.FillRadialGradient(box, ui.RadialGradient{Radius: rad, Stops: []ui.GradientStop{
		{Color: col.Alpha(a), At: 0}, {Color: col.Alpha(a * .45), At: .4}, {Color: col.Alpha(0), At: 1},
	}}, 0)
}

// hash is a cheap, fixed scatter: the same specks in every frame.
func hash(i int) float32 {
	x := uint32(i)*2654435761 ^ 0x9e3779b9
	x ^= x >> 15
	x *= 2246822519
	x ^= x >> 13
	return float32(x%10000) / 10000
}

// decoBroadsheet: newsprint's grain, the edges browned.
func decoBroadsheet(pt *ui.Painter, r ui.Rect, p *pal) {
	speck := p.ink.Alpha(.07)
	if p.dark {
		speck = p.ink.Alpha(.05)
	}
	n := int(r.W * r.H / 520)
	q := pxScale(pt)
	for i := 0; i < n; i++ {
		x, y := r.X+hash(2*i)*r.W, r.Y+hash(2*i+1)*r.H
		s := 1 / q * float32(1+int(hash(i+7)*2))
		fill(pt, ui.Rect{X: x, Y: y, W: s, H: s}, speck, 0)
	}
	vignette(pt, r, ui.Hex("#5a3c14"), map[bool]float32{false: .14, true: .3}[p.dark])
}

// decoPhosphor: the tube's scan lines, its glow in the middle, its dark
// rounded edges.
func decoPhosphor(pt *ui.Painter, r ui.Rect, p *pal) {
	glowAt(pt, r.X+r.W/2, r.Y+r.H/2, max(r.W, r.H)*.6, p.ink, .05)
	line := ui.RGBA(0, 0, 0, .28)
	for y := r.Y; y < r.Y+r.H; y += 3 {
		pt.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: 1}, line, 0)
	}
	vignette(pt, r, ui.Hex("#000000"), .55)
}

// decoNeon: two lights, magenta and cyan, from the corners, and a line of
// both along the top.
func decoNeon(pt *ui.Painter, r ui.Rect, p *pal) {
	big := max(r.W, r.H)
	glowAt(pt, r.X+r.W*.08, r.Y+r.H*.05, big*.55, p.route["media"], .16)
	glowAt(pt, r.X+r.W*.95, r.Y+r.H*.98, big*.55, p.route["default"], .13)
	glowAt(pt, r.X+r.W*.6, r.Y+r.H*.4, big*.3, p.route["ai"], .05)
	pt.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 2}, ui.LinearGradient{From: p.route["media"], To: p.route["default"], Angle: 90}, 0)
}

// decoBlueprint: the drafting grid, fine and every fifth line bold, and
// registration ticks at the corners.
func decoBlueprint(pt *ui.Painter, r ui.Rect, p *pal) {
	const step = 16
	q := pt.Scale()
	w := 1 / q
	minor, major := p.ink.Alpha(.045), p.ink.Alpha(.1)
	for i := 0; float32(i)*step < r.W; i++ {
		col := minor
		if i%5 == 0 {
			col = major
		}
		pt.Fill(ui.Rect{X: r.X + float32(i)*step, Y: r.Y, W: w, H: r.H}, col, 0)
	}
	for i := 0; float32(i)*step < r.H; i++ {
		col := minor
		if i%5 == 0 {
			col = major
		}
		pt.Fill(ui.Rect{X: r.X, Y: r.Y + float32(i)*step, W: r.W, H: w}, col, 0)
	}
	tick := p.ink.Alpha(.45)
	for _, c := range [][2]float32{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
		x, y := r.X+c[0]*r.W, r.Y+c[1]*r.H
		sx, sy := float32(1-2*c[0]), float32(1-2*c[1])
		x, y = x+sx*10, y+sy*10
		pt.Line(x, y, x+sx*14, y, 1.2, tick)
		pt.Line(x, y, x, y+sy*14, 1.2, tick)
	}
	vignette(pt, r, ui.Hex("#04142b"), .35)
}

// decoSakura: a blush of light at the top right, and petals falling
// across it.
func decoSakura(pt *ui.Painter, r ui.Rect, p *pal) {
	pink := p.route["media"]
	big := max(r.W, r.H)
	glowAt(pt, r.X+r.W*.92, r.Y+r.H*.02, big*.5, pink, map[bool]float32{false: .14, true: .1}[p.dark])
	n := max(4, int(r.W*r.H/30000))
	for i := 0; i < n; i++ {
		// Thicker toward the top right, where the blush is.
		u, v := hash(3*i), hash(3*i+1)
		x := r.X + (1-u*u)*r.W
		y := r.Y + v*v*r.H
		size := 5 + hash(3*i+2)*7
		a := .12 + .16*(1-v)
		petal(pt, x, y, size, float32(hash(i+11))*math.Pi*2, pink.Alpha(a))
	}
}

// petal draws one blossom petal at x, y, size long, turned by angle.
func petal(pt *ui.Painter, x, y, size, angle float32, col ui.Color) {
	cos, sin := float32(math.Cos(float64(angle))), float32(math.Sin(float64(angle)))
	at := func(px, py float32) (float32, float32) { return x + px*cos - py*sin, y + px*sin + py*cos }
	var path ui.Path
	l, w := size, size*.62
	path.MoveTo(at(0, 0))
	c1x, c1y := at(-w, -l*.45)
	c2x, c2y := at(-w*.5, -l)
	nx, ny := at(-w*.12, -l*.92)
	path.CubeTo(c1x, c1y, c2x, c2y, nx, ny)
	mx, my := at(0, -l*.8)
	path.LineTo(mx, my) // the notch at its tip
	ex, ey := at(w*.12, -l*.92)
	path.LineTo(ex, ey)
	c3x, c3y := at(w*.5, -l)
	c4x, c4y := at(w, -l*.45)
	ox, oy := at(0, 0)
	path.CubeTo(c3x, c3y, c4x, c4y, ox, oy)
	path.Close()
	pt.FillPath(&path, col)
}

// decoDunhuang: plaster's grain and its worn patches, the pigments'
// light from two corners, the edges browned.
func decoDunhuang(pt *ui.Painter, r ui.Rect, p *pal) {
	big := max(r.W, r.H)
	speck := p.ink.Alpha(map[bool]float32{false: .08, true: .05}[p.dark])
	q := pxScale(pt)
	n := int(r.W * r.H / 420)
	for i := 0; i < n; i++ {
		x, y := r.X+hash(2*i)*r.W, r.Y+hash(2*i+1)*r.H
		s := 1 / q * float32(1+int(hash(i+7)*2))
		fill(pt, ui.Rect{X: x, Y: y, W: s, H: s}, speck, 0)
	}
	patch, pa := ui.Hex("#fff6dc"), float32(.16)
	if p.dark {
		patch, pa = ui.Hex("#8a5a2e"), .07
	}
	m := int(r.W * r.H / 45000)
	for i := 0; i < m; i++ {
		glowAt(pt, r.X+hash(3*i+100)*r.W, r.Y+hash(3*i+101)*r.H, 30+hash(3*i+102)*70, patch, pa)
	}
	glowAt(pt, r.X+r.W, r.Y+r.H, big*.5, p.route["default"], .07)
	glowAt(pt, r.X, r.Y, big*.45, p.signal, .06)
	vignette(pt, r, ui.Hex("#4a2a10"), map[bool]float32{false: .16, true: .32}[p.dark])
}

// decoCeladon: the glaze, thin and bright where the light falls, pooled
// deeper at the edges, and its crackle.
func decoCeladon(pt *ui.Painter, r ui.Rect, p *pal) {
	big := max(r.W, r.H)
	if p.dark {
		glowAt(pt, r.X+r.W*.12, r.Y, big*.6, ui.Hex("#7fe0c0"), .08)
		vignette(pt, r, ui.Hex("#020806"), .45)
	} else {
		glowAt(pt, r.X+r.W*.12, r.Y, big*.6, ui.Hex("#ffffff"), .45)
		vignette(pt, r, ui.Hex("#3f9478"), .16)
	}
	line := p.ink.Alpha(.07)
	w := 1 / pt.Scale()
	n := int(r.W * r.H / 20000)
	for i := 0; i < n; i++ {
		x, y := r.X+hash(5*i)*r.W, r.Y+hash(5*i+1)*r.H
		ang := hash(5*i+2) * math.Pi * 2
		pts := [][2]float32{{x, y}}
		for j := 0; j < 6; j++ {
			ang += (hash(5*i+3+j*13) - .5) * 1.7
			l := 22 + hash(5*i+4+j*29)*46
			x += l * float32(math.Cos(float64(ang)))
			y += l * float32(math.Sin(float64(ang)))
			pts = append(pts, [2]float32{x, y})
		}
		pt.StrokePolyline(pts, w, line)
	}
}

// decoAurora: curtains of light hanging from the top, rays in each, and
// stars.
func decoAurora(pt *ui.Painter, r ui.Rect, p *pal) {
	cols := []ui.Color{p.good, p.route["dev"], p.route["ai"]}
	const step = 3
	for k, col := range cols {
		fk := float64(k)
		for x := float32(0); x < r.W; x += step {
			f := float64(x / r.W)
			// Where the curtain hangs, and how bright this ray of it is.
			top := r.H * float32(.03+.05*fk+.05*math.Sin(f*5.5+fk*2.1))
			fold := .5 + .5*math.Sin(f*9+fk*1.7+2*math.Sin(f*4+fk))
			ray := .6 + .4*math.Sin(f*140+fk*3+6*math.Sin(f*17))
			a := float32(fold * fold * ray * (.15 - .03*fk))
			h := r.H * float32(.16+.2*fold)
			fillGradient(pt, ui.Rect{X: r.X + x, Y: r.Y + top, W: step, H: h}, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: col.Alpha(0), At: 0}, {Color: col.Alpha(a), At: .18}, {Color: col.Alpha(a * .35), At: .55}, {Color: col.Alpha(0), At: 1},
			}}, 0)
		}
	}
	q := pxScale(pt)
	n := int(r.W * r.H / 7000)
	for i := 0; i < n; i++ {
		v := hash(3*i + 1)
		x, y := r.X+hash(3*i)*r.W, r.Y+v*v*r.H
		s := 1 / q * float32(1+int(hash(3*i+2)*2.2))
		fill(pt, ui.Rect{X: x, Y: y, W: s, H: s}, p.ink.Alpha(.18+.3*hash(i+5)*(1-v)), s/2)
	}
	vignette(pt, r, ui.Hex("#02060c"), .4)
}

// decoObsidian: two facets catching light, and an ember at the bottom
// left.
func decoObsidian(pt *ui.Painter, r ui.Rect, p *pal) {
	white := ui.Hex("#ffffff")
	var a, b ui.Path
	a.MoveTo(r.X+r.W*.52, r.Y)
	a.LineTo(r.X+r.W, r.Y)
	a.LineTo(r.X+r.W, r.Y+r.H*.62)
	a.Close()
	pt.FillPathGradient(&a, ui.LinearGradient{From: white.Alpha(.055), To: white.Alpha(.01), Angle: 225})
	pt.StrokePolyline([][2]float32{{r.X + r.W*.52, r.Y}, {r.X + r.W, r.Y + r.H*.62}}, 1, white.Alpha(.08))
	b.MoveTo(r.X, r.Y+r.H*.45)
	b.LineTo(r.X+r.W*.42, r.Y+r.H)
	b.LineTo(r.X, r.Y+r.H)
	b.Close()
	pt.FillPathGradient(&b, ui.LinearGradient{From: white.Alpha(.03), To: white.Alpha(.005), Angle: 180})
	pt.StrokePolyline([][2]float32{{r.X, r.Y + r.H*.45}, {r.X + r.W*.42, r.Y + r.H}}, 1, white.Alpha(.05))
	glowAt(pt, r.X+r.W*.04, r.Y+r.H*1.04, max(r.W, r.H)*.42, ui.Hex("#ff7a1a"), .15)
}

// decoMrRobot: a terminal left on in a dark room. Faint scan lines, finer
// than the tube's; the screen's cold light in the middle and the dark at
// its edges; a red rule along the top that fades out, a red light from the
// bottom right, and there the cursor's block, blinking as it waits.
func decoMrRobot(pt *ui.Painter, r ui.Rect, p *pal) {
	big := max(r.W, r.H)
	red := ui.Hex("#e0242b")
	glowAt(pt, r.X+r.W/2, r.Y+r.H*.45, big*.6, ui.Hex("#9aa4b8"), .035)
	glowAt(pt, r.X+r.W, r.Y+r.H, big*.42, red, .09)
	line := ui.RGBA(0, 0, 0, .13)
	for y := r.Y; y < r.Y+r.H; y += 4 {
		pt.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: 1}, line, 0)
	}
	vignette(pt, r, ui.Hex("#000000"), .36)
	pt.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: r.W * .62, H: 2}, ui.LinearGradient{From: red, To: red.Alpha(0), Angle: 90}, 0)
	// The cursor is a character's size in a window, where it blinks, and
	// smaller in a preview of one, where it holds still: a card in the
	// settings is no reason to paint twice a second.
	cw := min(7, r.W*.03)
	if cw < 7 || cursorOn(pt) {
		pt.Fill(ui.Rect{X: r.X + r.W - 2.2*cw, Y: r.Y + r.H - 3*cw, W: cw, H: 1.8 * cw}, red.Alpha(.9), 0)
	}
}

// cursorBlink is how long a terminal's cursor shows, and how long it
// hides.
const cursorBlink = 530 * time.Millisecond

// cursorOn says whether a blinking cursor shows in the frame being
// painted, and asks for the frame it changes in. It stays on for a desktop
// that asks for less motion, and when skins hold still (skinMoves).
func cursorOn(pt *ui.Painter) bool {
	if !skinMoves(pt) {
		return true
	}
	at := time.Duration(pt.Now().UnixNano()) % (2 * cursorBlink)
	pt.After(cursorBlink - at%cursorBlink)
	return at < cursorBlink
}

// scanLines darkens every third line of r, at alpha a: a screen filmed.
func scanLines(pt *ui.Painter, r ui.Rect, a float32) {
	line := ui.RGBA(0, 0, 0, a)
	for y := r.Y; y < r.Y+r.H; y += 3 {
		pt.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: 1}, line, 0)
	}
}

// cornerBrackets draws an L in each corner of r, its arms arm long and w
// thick, inside r.
func cornerBrackets(pt *ui.Painter, r ui.Rect, arm, w float32, col ui.Color) {
	for _, x := range []float32{r.X, r.X + r.W - arm} {
		pt.Fill(ui.Rect{X: x, Y: r.Y, W: arm, H: w}, col, 0)
		pt.Fill(ui.Rect{X: x, Y: r.Y + r.H - w, W: arm, H: w}, col, 0)
	}
	for _, y := range []float32{r.Y, r.Y + r.H - arm} {
		pt.Fill(ui.Rect{X: r.X, Y: y, W: w, H: arm}, col, 0)
		pt.Fill(ui.Rect{X: r.X + r.W - w, Y: y, W: w, H: arm}, col, 0)
	}
}

// bracketBox is the box a camera puts round what it found: a dashed line
// round r with a solid bracket in each corner, and with ticks a short
// mark out of the middle of each side.
func bracketBox(pt *ui.Painter, r ui.Rect, col ui.Color, ticks bool) {
	var box ui.Path
	box.MoveTo(r.X+.5, r.Y+.5).LineTo(r.X+r.W-.5, r.Y+.5).LineTo(r.X+r.W-.5, r.Y+r.H-.5).LineTo(r.X+.5, r.Y+r.H-.5).Close().Dash(0, 3, 3)
	pt.StrokePath(&box, 1, col.Alpha(.55))
	cornerBrackets(pt, r, min(8, min(r.W, r.H)/3), 2, col)
	if !ticks {
		return
	}
	const tick = 5
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	pt.Fill(ui.Rect{X: cx - 1, Y: r.Y - tick, W: 2, H: tick}, col, 0)
	pt.Fill(ui.Rect{X: cx - 1, Y: r.Y + r.H, W: 2, H: tick}, col, 0)
	pt.Fill(ui.Rect{X: r.X - tick, Y: cy - 1, W: tick, H: 2}, col, 0)
	pt.Fill(ui.Rect{X: r.X + r.W, Y: cy - 1, W: tick, H: 2}, col, 0)
}

// picked marks e as the one chosen in a skin that says so with brackets;
// the fill or the ring the other skins give it is the caller's to leave
// out. It takes e's Draw.
func picked(e ui.Element, p *pal, on bool) ui.Element {
	if on && p.brackets() {
		e.Draw(func(pt *ui.Painter, r ui.Rect) { bracketBox(pt, r, p.accentLine, false) })
	}
	return e
}

// frameBrackets is the bracket in each corner of a window, or, smaller,
// of a preview of one.
func frameBrackets(pt *ui.Painter, r ui.Rect, col ui.Color) {
	arm, in := float32(14), float32(6)
	if r.W < 400 {
		arm, in = 7, 3.5
	}
	cornerBrackets(pt, ui.Rect{X: r.X + in, Y: r.Y + in, W: r.W - 2*in, H: r.H - 2*in}, arm, 1.2, col)
}

// decoMachine: the feed's scan lines, a bracket in each corner of the
// window, and a ruler's ticks along its edges. Nothing moves.
func decoMachine(pt *ui.Painter, r ui.Rect, p *pal) {
	scanLines(pt, r, .1)
	if r.W >= 400 {
		tick := p.ink.Alpha(.45)
		for x := float32(125); x < r.W; x += 125 {
			pt.Fill(ui.Rect{X: r.X + x, Y: r.Y, W: 1, H: 5}, tick, 0)
			pt.Fill(ui.Rect{X: r.X + x, Y: r.Y + r.H - 5, W: 1, H: 5}, tick, 0)
		}
		for y := float32(125); y < r.H; y += 125 {
			pt.Fill(ui.Rect{X: r.X, Y: r.Y + y, W: 5, H: 1}, tick, 0)
			pt.Fill(ui.Rect{X: r.X + r.W - 5, Y: r.Y + y, W: 5, H: 1}, tick, 0)
		}
	}
	frameBrackets(pt, r, p.ink.Alpha(.6))
}

// decoSamaritan: a fine grid, every fourth line a little stronger, a
// bracket in each corner of the window and a rail down each side; in the
// dark, scan lines and the edges dimmed too. Nothing moves.
func decoSamaritan(pt *ui.Painter, r ui.Rect, p *pal) {
	const step = 62.5
	w := 1 / pt.Scale()
	grid := func(i int) ui.Color {
		if i%4 == 0 {
			return p.ink.Alpha(.075)
		}
		return p.ink.Alpha(.035)
	}
	for i := 1; float32(i)*step < r.W; i++ {
		pt.Fill(ui.Rect{X: r.X + round(float32(i)*step), Y: r.Y, W: w, H: r.H}, grid(i), 0)
	}
	for i := 1; float32(i)*step < r.H; i++ {
		pt.Fill(ui.Rect{X: r.X, Y: r.Y + round(float32(i)*step), W: r.W, H: w}, grid(i), 0)
	}
	if p.dark {
		scanLines(pt, r, .18)
		vignette(pt, r, ui.Hex("#000000"), .3)
	}
	frameBrackets(pt, r, p.ink.Alpha(.4))
	if r.W < 400 || r.H < 160 {
		return
	}
	for _, x := range []float32{r.X + 3, r.X + r.W - 4} {
		pt.Fill(ui.Rect{X: x, Y: r.Y + 40, W: 1, H: r.H - 80}, p.ink.Alpha(.3), 0)
		for _, f := range []float32{.3, .5, .7} {
			pt.Fill(ui.Rect{X: x - 2, Y: r.Y + round(r.H*f), W: 5, H: 1}, p.ink.Alpha(.45), 0)
		}
	}
}

// decoRiso: halftone dots from the two bottom corners, pink and blue,
// thinning as they go.
func decoRiso(pt *ui.Painter, r ui.Rect, p *pal) {
	const pitch = 9
	dots := func(cx, cy, reach float32, col ui.Color) {
		for gy := 0; float32(gy)*pitch < r.H; gy++ {
			for gx := 0; float32(gx)*pitch < r.W; gx++ {
				x := r.X + float32(gx)*pitch + float32(gy%2)*pitch/2
				y := r.Y + float32(gy)*pitch
				d := float32(math.Hypot(float64(x-cx), float64(y-cy))) / reach
				if d >= 1 {
					continue
				}
				s := (1 - d) * (1 - d) * 6.5
				if s < .6 {
					continue
				}
				fill(pt, ui.Rect{X: x - s/2, Y: y - s/2, W: s, H: s}, col, s/2)
			}
		}
	}
	dots(r.X+r.W, r.Y+r.H, min(r.W, r.H)*.4, p.route["media"].Alpha(.26))
	dots(r.X, r.Y+r.H, min(r.W, r.H)*.36, p.route["default"].Alpha(.2))
}

// decoShanshui: ranges of hills along the bottom, each nearer one darker,
// each fading into the mist below it; and the paper's fibers.
func decoShanshui(pt *ui.Painter, r ui.Rect, p *pal) {
	wash := p.ink
	w := 1 / pxScale(pt)
	n := int(r.W * r.H / 9000)
	for i := 0; i < n; i++ {
		x, y := r.X+hash(4*i)*r.W, r.Y+hash(4*i+1)*r.H
		ang := float64(hash(4*i+2)) * math.Pi
		l := 6 + hash(4*i+3)*14
		line(pt, x, y, x+l*float32(math.Cos(ang)), y+l*float32(math.Sin(ang)), w, wash.Alpha(.035))
	}
	const layers = 4
	for k := 0; k < layers; k++ {
		fk := float64(k)
		base := r.Y + r.H*float32(.60+.085*fk)
		amp := r.H * float32(.085-.008*fk)
		var path ui.Path
		path.MoveTo(r.X, r.Y+r.H)
		top := r.Y + r.H
		for x := float32(0); x <= r.W+4; x += 4 {
			f := float64(x/r.W)*(1.6+.5*fk) + fk*3.7
			h := .55*math.Sin(f*2.1+1.3*fk) + .28*math.Sin(f*5.3+fk) + .12*math.Sin(f*11.7+2*fk) + .05*math.Sin(f*29)
			// Peaks, not waves: sharpen the crests.
			h = math.Copysign(math.Pow(math.Abs(h), .8), h)
			y := base - amp*float32(h)
			top = min(top, y)
			path.LineTo(r.X+x, y)
		}
		path.LineTo(r.X+r.W, r.Y+r.H)
		path.Close()
		a := float32(.05 + .028*fk)
		if p.dark {
			a *= .8
		}
		// The gradient runs over the path's own box, top to bottom.
		pt.FillPathGradient(&path, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: wash.Alpha(a), At: 0}, {Color: wash.Alpha(a * .5), At: .35}, {Color: wash.Alpha(0), At: .8},
		}})
	}
}

// decoDusk: the sky's last light: warm along the bottom, rose above it,
// the sun just under the edge.
func decoDusk(pt *ui.Painter, r ui.Rect, p *pal) {
	rose, amber := ui.Hex("#ff5f8f"), ui.Hex("#ffb060")
	pt.FillGradient(r, ui.LinearGradient{Angle: 180, Oklab: true, Stops: []ui.GradientStop{
		{Color: rose.Alpha(0), At: 0}, {Color: rose.Alpha(0), At: .35}, {Color: rose.Alpha(.1), At: .75}, {Color: amber.Alpha(.2), At: 1},
	}}, 0)
	glowAt(pt, r.X+r.W*.3, r.Y+r.H*1.12, max(r.W, r.H)*.55, amber, .22)
	glowAt(pt, r.X+r.W*.85, r.Y, max(r.W, r.H)*.4, ui.Hex("#5a6bff"), .1)
	q := pt.Scale()
	n := int(r.W * r.H / 11000)
	for i := 0; i < n; i++ {
		v := hash(3*i + 1)
		x, y := r.X+hash(3*i)*r.W, r.Y+v*v*r.H*.6
		s := 1 / q * float32(1+int(hash(3*i+2)*2.2))
		pt.Fill(ui.Rect{X: x, Y: y, W: s, H: s}, p.ink.Alpha(.15+.3*hash(i+5)*(1-v)), s/2)
	}
}

// The snow of 圣诞, and the shade under it that lets it read on pale paper.
func snowOf(p *pal) (snow, shade ui.Color) {
	if p.dark {
		return ui.Hex("#eef4f7"), ui.RGBA(140, 175, 200, .35)
	}
	return ui.Hex("#ffffff"), ui.RGBA(110, 140, 165, .4)
}

// giftWrap wraps the button it is put in as a present, in a skin that
// says so (wrap): a gold ribbon down it near its right end, in the
// padding after the label, and a small bow on its top edge.
func giftWrap(c *ui.Context, p *pal) {
	if !p.wrap {
		return
	}
	ui.Box(c.Key("gift-wrap")).Absolute().Fill().IgnoreInput(true).AccessHidden(true).
		Draw(func(pt *ui.Painter, r ui.Rect) {
			x := r.X + r.W - 8
			pt.Clip(r, r.H/2, func() {
				pt.FillGradient(ui.Rect{X: x - 2.5, Y: r.Y, W: 5, H: r.H}, ui.LinearGradient{
					Angle: 90, Stops: []ui.GradientStop{{Color: ui.Hex("#c9952c"), At: 0}, {Color: ui.Hex("#f7dc86"), At: .5}, {Color: ui.Hex("#c9952c"), At: 1}},
				}, 0)
			})
			loops(pt, x, r.Y+1, .5, ui.Hex("#f4c95d"), ui.Hex("#c9952c"))
		})
}

// snowCap lays snow on the top edge of the element it is put in, in a
// skin that says so: a drift a few points high over the edge, an icicle or
// two hanging under it. It takes no input and is hidden from assistive
// technology; a skin without snow puts nothing there.
func snowCap(c *ui.Context, p *pal, radius float32) {
	if !p.snow {
		return
	}
	ui.Box(c.Key("snow-cap")).Absolute().Top(-snowRoom).Left(0).Right(0).Bottom(0).IgnoreInput(true).AccessHidden(true).
		Draw(func(pt *ui.Painter, r ui.Rect) {
			capOfSnow(pt, ui.Rect{X: r.X, Y: r.Y + snowRoom, W: r.W, H: r.H - snowRoom}, radius, p)
		})
}

// snowRoom is how far above its element a cap of snow may rise.
const snowRoom = 8

// capOfSnow draws a cap of snow lying on the top of e, an element with
// corners of radius: thickest along the straight of its top, thinning as
// it runs down the rounded shoulders until it ends on them, lumpy, with an
// icicle or two under the straight. Its shape follows from where it is,
// so it stays the same from frame to frame.
func capOfSnow(pt *ui.Painter, e ui.Rect, radius float32, p *pal) {
	if e.W < 12 {
		return
	}
	snow, shade := snowOf(p)
	seed := int(e.X)*7 + int(e.W)*13
	rad := max(0, min(radius, e.H/2, e.W/2))
	// The top of e at x: level along the straight, down the corners.
	edge := func(x float32) float32 {
		d := float32(0)
		if l := e.X + rad - x; l > 0 {
			d = l
		} else if rr := x - (e.X + e.W - rad); rr > 0 {
			d = rr
		}
		d = min(d, rad)
		return e.Y + rad - float32(math.Sqrt(float64(rad*rad-d*d)))
	}
	// It ends a little way down each shoulder.
	x0, x1 := e.X+rad*.2, e.X+e.W-rad*.2
	if rad < 3 {
		x0, x1 = e.X+1, e.X+e.W-1
	}
	deep := min(float32(5), e.W/14)
	lump := func(x float32) float32 {
		// Smooth lumps: knots every 22 DIPs, eased between.
		k := (x - x0) / 22
		i := int(math.Floor(float64(k)))
		f := k - float32(i)
		f = f * f * (3 - 2*f)
		return .6 + .4*(hash(seed+i)*(1-f)+hash(seed+i+1)*f)
	}
	thick := func(x float32) float32 {
		u := (x - x0) / (x1 - x0)
		end := min(u, 1-u) * (x1 - x0) / max(rad*1.6, 10)
		end = min(1, end)
		end = end * end * (3 - 2*end)
		return deep * lump(x) * (.15 + .85*end)
	}
	steps := max(8, int((x1-x0)/3))
	shape := func(dy float32) *ui.Path {
		var path ui.Path
		for j := 0; j <= steps; j++ {
			x := x0 + (x1-x0)*float32(j)/float32(steps)
			y := edge(x) - thick(x) + dy
			if j == 0 {
				path.MoveTo(x, edge(x)+dy)
			}
			path.LineTo(x, y)
		}
		// Underneath it hugs the edge, a hair over it.
		for j := steps; j >= 0; j-- {
			x := x0 + (x1-x0)*float32(j)/float32(steps)
			path.LineTo(x, edge(x)+.8+dy)
		}
		path.Close()
		return &path
	}
	pt.FillPath(shape(1.2), shade)
	pt.FillPath(shape(0), snow)
	// An icicle or two under the straight.
	if straight := e.W - 2*rad; straight > 24 {
		for j, n := 1, 1+int(hash(seed+7)*2); j <= n; j++ {
			dx := e.X + rad + straight*float32(j)/float32(n+1) + (hash(seed+j)-.5)*8
			dl := 2.5 + hash(seed*3+j)*3.5
			var drip ui.Path
			drip.MoveTo(dx-2.2, e.Y+.5).QuadTo(dx-1.4, e.Y+dl, dx, e.Y+dl+1).QuadTo(dx+1.4, e.Y+dl, dx+2.2, e.Y+.5).Close()
			pt.FillPath(&drip, snow.Alpha(.95))
		}
	}
}

// decoChristmas: the light of the season (candlelight from the lower
// left and the lights' glow along the top in the dark, a warm sun in the
// light), stars that twinkle over the map in the dark, a few big snow
// crystals, a bank of snow along the bottom with presents and holly in
// it, and along the top a garland of pine with lights that twinkle.
func decoChristmas(pt *ui.Painter, r ui.Rect, p *pal) {
	big := max(r.W, r.H)
	snow, shade := snowOf(p)
	phase := twinklePhase(pt, r, p)
	if p.dark {
		glowAt(pt, r.X+r.W*.07, r.Y+r.H*.95, big*.55, ui.Hex("#ff9a3c"), .16)
		glowAt(pt, r.X+r.W*.57, r.Y, big*.3, ui.Hex("#ffc45a"), .12)
		glowAt(pt, r.X+r.W*.96, r.Y+r.H, big*.45, ui.Hex("#2f8a5a"), .16)
		// Stars over the map, each brightening and dimming in turn.
		for i := 0; i < 16; i++ {
			x, y := r.X+r.W*(.38+.6*hash(i+40)), r.Y+r.H*(.09+.22*hash(i+80))
			sz := (1.6 + 3*hash(i+3)) * min(1, r.W/1000)
			starAt(pt, x, y, sz, ui.Hex("#fff1c2").Alpha(.25+.6*hash(i*13+phase)))
		}
	} else {
		glowAt(pt, r.X+r.W*.57, r.Y, big*.5, ui.Hex("#ffd88a"), .28)
		glowAt(pt, r.X+r.W*.05, r.Y+r.H*.97, big*.45, ui.Hex("#e8746a"), .1)
		glowAt(pt, r.X+r.W*.98, r.Y+r.H, big*.4, ui.Hex("#7fb38f"), .14)
	}

	// Big crystals, faint and golden, where little is read.
	cc, ca := ui.Hex("#c9a24a"), float32(.16)
	if p.dark {
		cc, ca = ui.Hex("#f6e2a8"), .07
	}
	for _, k := range [][3]float32{{.33, .8, .065}, {.95, .55, .042}, {.03, .62, .036}} {
		crystal(pt, r.X+r.W*k[0], r.Y+r.H*k[1], big*k[2], cc.Alpha(ca))
	}

	// The bank along the bottom, deeper to the right.
	scale := min(1, r.W/1000)
	lo, hi := 6*scale, 28*scale
	bank := func(lift float32, col ui.Color) {
		var path ui.Path
		path.MoveTo(r.X, r.Y+r.H).LineTo(r.X, r.Y+r.H-lo-lift)
		const steps = 14
		for j := 1; j <= steps; j++ {
			t := float32(j) / steps
			depth := lo + (hi-lo)*t*t
			x, y := r.X+r.W*t, r.Y+r.H-depth-lift-5*scale*hash(300+j)
			path.QuadTo(r.X+r.W*(float32(j)-.5)/steps, y-7*scale*hash(340+j), x, y)
		}
		path.LineTo(r.X+r.W, r.Y+r.H).Close()
		pt.FillPath(&path, col)
	}
	bank(3*scale, shade)
	bank(0, snow)
	// Presents in the snow, left of the holly.
	right, bottom := r.X+r.W, r.Y+r.H
	boxes := []struct {
		dx, w, h, sink float32
		box, ribbon    ui.Color
	}{
		{178, 20, 16, 12, ui.Hex("#ffffff"), ui.Hex("#c4261f")},
		{154, 34, 30, 14, ui.Hex("#c4261f"), ui.Hex("#f4c95d")},
		{116, 26, 22, 14, ui.Hex("#24704a"), ui.Hex("#e8473c")},
	}
	if p.dark {
		boxes[0].box, boxes[2].box = ui.Hex("#e9e1cf"), ui.Hex("#1f6b43")
	}
	for _, b := range boxes {
		present(pt, right-b.dx*scale, bottom-(b.h+b.sink)*scale, b.w*scale, b.h*scale, b.box, b.ribbon, snow)
	}
	holly(pt, right-38*scale, bottom-14*scale, scale)

	garland(pt, r, p, phase)
}

// sceneChristmas sets the map's horizon along r's bottom: snowy hills,
// a few small pines, a decorated tree with a glowing star and lights that
// twinkle, and Merry Christmas in a faint italic.
func sceneChristmas(pt *ui.Painter, r ui.Rect, p *pal) {
	snow, _ := snowOf(p)
	floor := r.Y + r.H
	hill := func(col ui.Color, pts [][2]float32) {
		var path ui.Path
		path.MoveTo(r.X, floor)
		x0, y0 := r.X, floor
		for _, q := range pts {
			x, y := r.X+r.W*q[0], floor-q[1]
			path.QuadTo((x0+x)/2, min(y0, y)-6, x, y)
			x0, y0 = x, y
		}
		path.LineTo(r.X+r.W, floor).Close()
		pt.FillPath(&path, col)
	}
	back, front := ui.Hex("#e8ddc6"), snow
	if p.dark {
		back, front = ui.Hex("#173528"), snow.Alpha(.2)
	}
	hill(back, [][2]float32{{.19, 40}, {.42, 20}, {.78, 34}, {1, 48}})
	hill(front, [][2]float32{{.22, 18}, {.5, 8}, {.86, 18}, {1, 12}})
	narrow := r.W < phoneWidth
	for _, q := range [][3]float32{{.51, 30, .7}, {.55, 22, .6}, {.83, 40, .75}, {.87, 28, .65}, {.11, 24, .5}} {
		if narrow && q[0] < .6 || !christmasPine(q[0]) {
			continue // narrow, the day's traffic is written there
		}
		smallPine(pt, r.X+r.W*q[0], floor-4-hash(int(q[0]*1000))*6, q[1], snow, p.dark, q[2])
	}
	if x, h, ok := christmasTree(r); ok {
		tree(pt, x, floor-4, h, p)
	}
	gold := ui.Hex("#c08f22").Alpha(.75)
	if p.dark {
		gold = ui.Hex("#f4c95d").Alpha(.55)
	}
	// Narrow, as at a phone's width, the line of the day's traffic runs
	// along the bottom left: the words go up the hill, left of the tree.
	tx, ty := r.X+r.W*.3, floor-30
	if narrow {
		tx, ty = r.X+r.W*.06, floor-92
	}
	pt.RichText(tx, ty, 220, ui.Span{Text: "Merry Christmas", Font: faceDidot, Size: 17, Italic: true, Color: gold})
}

// smallPine draws a pine of three tiers with snow on each, h tall, its
// foot at x, base, at alpha a.
func smallPine(pt *ui.Painter, x, base, h float32, snow ui.Color, dark bool, a float32) {
	green := ui.Hex("#2c5a44")
	if dark {
		green = ui.Hex("#123526")
	}
	for k := 0; k < 3; k++ {
		top := base - h + float32(k)*h*.26
		wid, bot := h*(.2+float32(k)*.1), top+h*.42
		var tier ui.Path
		tier.MoveTo(x, top).LineTo(x+wid, bot).LineTo(x-wid, bot).Close()
		pt.FillPath(&tier, green.Alpha(a))
		var cap ui.Path
		cap.MoveTo(x, top).LineTo(x+wid*.55, top+h*.22).QuadTo(x, top+h*.17, x-wid*.55, top+h*.22).Close()
		pt.FillPath(&cap, snow.Alpha(.95*a))
	}
}

// tree draws a decorated Christmas tree h tall, its foot at x, base: four
// tiers with snow on them, gold tinsel, small lights that twinkle and a
// star on top that glows in the dark.
func tree(pt *ui.Painter, x, base, h float32, p *pal) {
	snow, _ := snowOf(p)
	phase := twinklePhase(pt, ui.Rect{W: 1000}, p)
	if p.dark {
		glowAt(pt, x, base-h*.45, h*.9, ui.Hex("#ffc760"), .2)
	}
	trunk := ui.Hex("#6b4128")
	greens := []ui.Color{ui.Hex("#1f5c3c"), ui.Hex("#28704a"), ui.Hex("#2f8255")}
	gold := ui.Hex("#c89a2e")
	if p.dark {
		trunk = ui.Hex("#4a2f1e")
		greens = []ui.Color{ui.Hex("#164a30"), ui.Hex("#1c5a3a"), ui.Hex("#226a44")}
		gold = ui.Hex("#f4c95d")
	}
	pt.Fill(ui.Rect{X: x - 4, Y: base - 10, W: 8, H: 10}, trunk, 0)
	for k := 0; k < 4; k++ {
		fk := float32(k)
		top := base - 8 - h + fk*h*.2
		bot, wid := top+h*.38+fk*4, h*(.17+fk*.085)
		var tier ui.Path
		tier.MoveTo(x, top).LineTo(x+wid, bot).QuadTo(x, bot+5, x-wid, bot).Close()
		pt.FillPath(&tier, greens[k%3])
		var rim ui.Path
		rim.MoveTo(x-wid, bot).QuadTo(x-wid*.5, bot-4, x, bot+1).QuadTo(x+wid*.5, bot-4, x+wid, bot).QuadTo(x, bot+5, x-wid, bot).Close()
		pt.FillPath(&rim, snow.Alpha(.9))
	}
	for k := 0; k < 3; k++ {
		fk := float32(k)
		y, w := base-h*(.72-fk*.22), h*(.13+fk*.1)
		var tinsel ui.Path
		tinsel.MoveTo(x-w, y).QuadTo(x, y+9, x+w, y-4).Cap(ui.RoundCap).Dash(0, 1, 2.2)
		pt.StrokePath(&tinsel, 1.3, gold.Alpha(.95))
	}
	lights := []ui.Color{ui.Hex("#e23b30"), ui.Hex("#f4c95d"), ui.Hex("#7fc8ff"), ui.Hex("#ffffff"), ui.Hex("#c58bff")}
	for i := 0; i < 16; i++ {
		t := .18 + hash(i+70)*.78
		wid := h * (.06 + t*.33)
		ox, oy := x+(hash(i+90)*2-1)*wid*.8, base-8-h+t*h*.98
		rad := 1.8 + hash(i)*1.2
		pt.Fill(ui.Rect{X: ox - rad, Y: oy - rad, W: 2 * rad, H: 2 * rad}, lights[i%len(lights)].Alpha(.45+.55*hash(i*7+phase)), rad)
	}
	sy := base - 10 - h
	if p.dark {
		glowAt(pt, x, sy, 22, ui.Hex("#ffd77a"), .55+.25*hash(phase))
	}
	var star ui.Path
	for k := 0; k < 10; k++ {
		a := -math.Pi/2 + float64(k)*math.Pi/5
		rr := float32(8)
		if k%2 == 1 {
			rr = 3.4
		}
		px, py := x+float32(math.Cos(a))*rr, sy+float32(math.Sin(a))*rr
		if k == 0 {
			star.MoveTo(px, py)
		} else {
			star.LineTo(px, py)
		}
	}
	star.Close()
	starCol := ui.Hex("#d9a52a")
	if p.dark {
		starCol = ui.Hex("#ffd86b")
	}
	pt.FillPath(&star, starCol)
}

// starAt draws a star of four thin points at x, y, sz across a point.
func starAt(pt *ui.Painter, x, y, sz float32, col ui.Color) {
	var path ui.Path
	path.MoveTo(x, y-sz*2).LineTo(x+sz*.35, y-sz*.35).LineTo(x+sz*2, y).LineTo(x+sz*.35, y+sz*.35).
		LineTo(x, y+sz*2).LineTo(x-sz*.35, y+sz*.35).LineTo(x-sz*2, y).LineTo(x-sz*.35, y-sz*.35).Close()
	pt.FillPath(&path, col)
}

// present draws a wrapped box at x, y, w×h: a lid, a ribbon down its
// middle with a bow on top, and snow on the lid.
func present(pt *ui.Painter, x, y, w, h float32, box, ribbon, snow ui.Color) {
	k := w / 34
	pt.Fill(ui.Rect{X: x, Y: y, W: w, H: h}, box, 2*k)
	pt.Fill(ui.Rect{X: x + w*.62, Y: y, W: w * .38, H: h}, ui.RGBA(0, 0, 0, .14), 2*k)
	pt.Fill(ui.Rect{X: x - 3*k, Y: y - 6*k, W: w + 6*k, H: 9 * k}, box, 2*k)
	pt.Fill(ui.Rect{X: x + w/2 - 3.5*k, Y: y - 6*k, W: 7 * k, H: h + 6*k}, ribbon, 0)
	bx, by := x+w/2, y-6*k
	for _, side := range []float32{-1, 1} {
		var loop ui.Path
		loop.MoveTo(bx, by).CubeTo(bx+side*16*k, by-14*k, bx+side*18*k, by+2*k, bx, by).Close()
		pt.FillPath(&loop, ribbon)
	}
	pt.Fill(ui.Rect{X: bx - 2.6*k, Y: by - 2.6*k, W: 5.2 * k, H: 5.2 * k}, ribbon, 2.6*k)
	var lid ui.Path
	lid.MoveTo(x-3*k, y-6*k).QuadTo(x+w*.25, y-11*k, x+w*.5, y-8*k).QuadTo(x+w*.8, y-12*k, x+w+3*k, y-6*k).Close()
	pt.FillPath(&lid, snow.Alpha(.95))
}

// snowAt is where the snow was in its last frame that moved, in seconds:
// where it stays while the window is not in use.
var snowAt float64

// snowFPS is how often falling snow is drawn. Each frame paints the whole
// window again, which at 30 a second cost about a quarter of a core of an
// M-series Mac; the snow drifts slowly, and 20 look as smooth.
const snowFPS = 20

// snowfall: snow falling through r, far flakes small, faint and slow, near
// ones larger, brighter and faster, the nearest drawn as stars. Each sways
// as it falls. Go works out where each flake is; the GPU draws them all in
// one call (snowShader). In the window in use, drawn on a GPU, it moves;
// in another window it stops where it last was (snowAt), however often
// that window is painted; in a preview of one, on a CPU, or when skins
// hold still (skinMoves), it holds still where it was at the start.
func snowfall(pt *ui.Painter, r ui.Rect, p *pal) {
	var t float64
	if r.W >= 700 && pt.Accelerated() && skinMoves(pt) {
		if p.still {
			t = snowAt
		} else {
			t = float64(pt.Now().UnixNano()%int64(time.Hour)) / 1e9
			snowAt = t
			pt.AnimationFrameRate(snowFPS)
		}
	}
	// The garland's baubles swing in the same frames.
	baubles(pt, r, p, t)
	k := min(1, r.W/1000)
	col, a0 := ui.Hex("#ffffff"), float32(.8)
	if !p.dark {
		col, a0 = ui.Hex("#7f9fb8"), .6
	}
	n := int(r.W * r.H / 4200)
	in := shader.Instances{Rects: make([]ui.Rect, 0, n), Data: make([]float32, 0, n*4), Stride: 4}
	for i := 0; i < n; i++ {
		depth := hash(5*i + 3) // 0 far, 1 near
		size := (.8 + 1.9*depth*depth) * max(k, .5)
		speed := float64(10 + 34*depth) // points a second
		fall := r.H + 20
		y := r.Y - 10 + float32(math.Mod(float64(hash(5*i+1)*fall)+t*speed, float64(fall)))
		sway := float32(math.Sin(t*(.4+.5*float64(hash(5*i+4)))+float64(hash(5*i+2))*6.28)) * (6 + 10*depth)
		x := r.X + hash(5*i)*r.W + sway
		star := float32(0)
		if depth > .93 && size > 2.3 {
			star, size = 1, size*2.6
		} else {
			size *= 1.6 // the dot's soft edge
		}
		turn := t*.3 + float64(hash(i))*6.28
		in.Rects = append(in.Rects, ui.Rect{X: x - size/2, Y: y - size/2, W: size, H: size})
		in.Data = append(in.Data, a0*(.35+.65*depth), star, float32(math.Cos(turn)), float32(math.Sin(turn)))
	}
	snowShader.DrawInstances(pt, in, shader.Options{Uniforms: map[string]any{"Col": col}})
}

// snowShader draws a flake in its quad: a soft round dot, or a star of six
// arms (three lines through its middle, the first along the direction its
// data gives). Its data: opacity, 1 for a star, the direction's cosine and
// sine.
var snowShader = shader.MustCompile(`package main

var Col vec4

func Fragment(dst vec4, pos vec2) vec4 {
	a := instanceData(0)
	d := vec2(instanceData(2), instanceData(3))
	s := rectSize()
	p := pos - s/2
	r := s.x / 2
	px := 1 / pixelScale()
	cov := 1 - smoothstep(r*0.35, r, length(p))
	if instanceData(1) > 0.5 {
		d2 := vec2(d.x*0.5-d.y*0.8660254, d.x*0.8660254+d.y*0.5)
		d3 := vec2(-d.x*0.5-d.y*0.8660254, d.x*0.8660254-d.y*0.5)
		l := min(abs(p.x*d.y-p.y*d.x), min(abs(p.x*d2.y-p.y*d2.x), abs(p.x*d3.y-p.y*d3.x)))
		w := max(r*0.09, px*0.6)
		cov = (1 - smoothstep(w, w+px, l)) * (1 - smoothstep(r-px, r, length(p)))
	}
	alpha := Col.a * a * cov
	return vec4(Col.rgb*alpha, alpha)
}
`)

// crystal draws a six-armed snow crystal at x, y, rad across its arm.
func crystal(pt *ui.Painter, x, y, rad float32, col ui.Color) {
	w := max(1, rad/40)
	for k := 0; k < 6; k++ {
		a := float64(k) * math.Pi / 3
		dx, dy := float32(math.Sin(a)), -float32(math.Cos(a))
		slant(pt, x, y, x+dx*rad, y+dy*rad, w, col)
		for _, b := range [][2]float32{{.38, .26}, {.62, .22}, {.84, .13}} {
			cx, cy := x+dx*rad*b[0], y+dy*rad*b[0]
			for _, side := range []float64{-1, 1} {
				ba := a + side*math.Pi/4
				slant(pt, cx, cy, cx+float32(math.Sin(ba))*rad*b[1], cy-float32(math.Cos(ba))*rad*b[1], w, col)
			}
		}
	}
}

// holly draws a sprig of three leaves and three berries, its foot at x, y.
func holly(pt *ui.Painter, x, y, k float32) {
	leaf := func(rot float64, col ui.Color) {
		cos, sin := float32(math.Cos(rot)), float32(math.Sin(rot))
		at := func(px, py float32) (float32, float32) { return x + (px*cos-py*sin)*k, y + (px*sin+py*cos)*k }
		pts := [][2]float32{{-8, -6}, {-10, -16}, {-6, -22}, {-12, -24}, {-12, -32}, {-6, -36}, {-12, -40}, {-10, -50}, {-2, -54},
			{2, -46}, {10, -46}, {12, -40}, {8, -36}, {10, -28}, {14, -26}, {10, -20}, {8, -10}}
		var path ui.Path
		path.MoveTo(at(0, 0))
		for i := 0; i+2 < len(pts); i += 3 {
			c1x, c1y := at(pts[i][0], pts[i][1])
			c2x, c2y := at(pts[i+1][0], pts[i+1][1])
			ex, ey := at(pts[i+2][0], pts[i+2][1])
			path.CubeTo(c1x, c1y, c2x, c2y, ex, ey)
		}
		c1x, c1y := at(pts[15][0], pts[15][1])
		c2x, c2y := at(pts[16][0], pts[16][1])
		path.CubeTo(c1x, c1y, c2x, c2y, x, y).Close()
		pt.FillPath(&path, col)
	}
	tilt := -18 * math.Pi / 180
	leaf(tilt-40*math.Pi/180, ui.Hex("#2a6b44"))
	leaf(tilt+25*math.Pi/180, ui.Hex("#3c8f5c"))
	leaf(tilt-5*math.Pi/180, ui.Hex("#24603f"))
	for _, b := range [][3]float32{{-4, 2, 7}, {6, 6, 6}, {-10, 9, 5.5}} {
		bx, by, br := x+b[0]*k, y+b[1]*k, b[2]*k
		pt.Fill(ui.Rect{X: bx - br, Y: by - br, W: 2 * br, H: 2 * br}, ui.Hex("#d42c25"), br)
		hl := br * .3
		pt.Fill(ui.Rect{X: bx - br*.35 - hl, Y: by - br*.35 - hl, W: 2 * hl, H: 2 * hl}, ui.RGBA(255, 255, 255, .55), hl)
	}
}

// twinkle is how long a light of the garland holds its brightness.
const twinkle = 900 * time.Millisecond

// twinklePhase is the garland's lights' and the stars' turn: it steps
// every twinkle in the wide window in use, asking to be painted at the
// next; in another window, a preview of one, or when skins hold still
// (skinMoves), it stays 0.
func twinklePhase(pt *ui.Painter, r ui.Rect, p *pal) int {
	if r.W < 700 || p.still || !skinMoves(pt) {
		return 0
	}
	at := pt.Now().UnixNano()
	pt.After(twinkle - time.Duration(at%int64(twinkle)))
	return int(at / int64(twinkle))
}

// garlandJoins are where the garland's swags meet along r's top, from the
// end of the tabs to before what is at the right of the title bar: a bow
// at each, a bauble under some (baubles).
func garlandJoins(r ui.Rect) [4]float32 {
	return [4]float32{r.X + r.W*.37, r.X + r.W*.53, r.X + r.W*.69, r.X + r.W*.82}
}

// garland hangs three thick swags of pine along r's top, with snow on
// them, old-style bulbs along each that twinkle (phase) and a red bow
// with tails at each join.
func garland(pt *ui.Painter, r ui.Rect, p *pal, phase int) {
	k := min(1, r.W/1000)
	xs := garlandJoins(r)
	y0, sag := r.Y+3*k, 15*k
	snow, _ := snowOf(p)
	needles := []ui.Color{ui.Hex("#2f6b4c"), ui.Hex("#3f7f5b"), ui.Hex("#24553c"), ui.Hex("#356e50")}
	if p.dark {
		needles = []ui.Color{ui.Hex("#1f4a35"), ui.Hex("#2c6247"), ui.Hex("#173a2a"), ui.Hex("#24563d")}
	}
	lights := []ui.Color{ui.Hex("#ff4a3d"), ui.Hex("#ffc94a"), ui.Hex("#4fd08b"), ui.Hex("#5aa9ff"), ui.Hex("#fff1d0"), ui.Hex("#ff7ad1")}
	along := func(i int, t float32) (float32, float32) {
		return xs[i] + (xs[i+1]-xs[i])*t, y0 + sag*4*t*(1-t)
	}
	for i := 0; i < 3; i++ {
		steps := int((xs[i+1] - xs[i]) / (3.6 * k))
		for j := 0; j <= steps; j++ {
			x, y := along(i, float32(j)/float32(steps))
			for m := 0; m < 4; m++ {
				a := float64(hash(i*400+j*4+m)) * math.Pi * 2
				l := (6.5 + hash(j+m*9)*5.2) * k
				slant(pt, x, y, x+float32(math.Cos(a))*l, y+float32(math.Sin(a))*l*.7, 1.8*k, needles[m])
			}
		}
		for j := 1; j < 10; j++ {
			x, y := along(i, float32(j)/10)
			rw := (5 + hash(j+i*11)*5) * k
			pt.Fill(ui.Rect{X: x - rw + (hash(j+i*7)-.5)*6*k, Y: y - 5.5*k, W: 2 * rw, H: 3.6 * k}, snow.Alpha(.92), 1.8*k)
		}
	}
	n := 0
	for i := 0; i < 3; i++ {
		for j := 1; j < 9; j++ {
			x, top := along(i, float32(j)/9)
			y := top + 7*k
			col := lights[n%len(lights)]
			on := .55 + .45*hash(n*17+phase)
			b := 3.6 * k
			if p.dark {
				glowAt(pt, x, y+b*1.3, b*4.5, col, .75*on)
			} else {
				glowAt(pt, x, y+b*1.3, b*4, col, .34*on)
			}
			pt.Fill(ui.Rect{X: x - .5*k, Y: top, W: 1 * k, H: y - top}, ui.Hex("#5f5435"), 0)
			pt.Fill(ui.Rect{X: x - b*.55, Y: y - 1*k, W: b * 1.1, H: b * .9}, ui.Hex("#8a7a50"), 1*k)
			// An old-style C9 bulb: a fat drop.
			var drop ui.Path
			drop.MoveTo(x-b*.5, y+b*.3).CubeTo(x-b*1.05, y+b*1.2, x-b*.9, y+b*2.4, x, y+b*2.7).
				CubeTo(x+b*.9, y+b*2.4, x+b*1.05, y+b*1.2, x+b*.5, y+b*.3).Close()
			pt.FillPath(&drop, col.Alpha(.7+.3*on))
			pt.Fill(ui.Rect{X: x - b*.5, Y: y + b*.8, W: b * .36, H: b}, ui.RGBA(255, 255, 255, .6), b*.18)
			n++
		}
	}
	for _, x := range xs {
		bow(pt, x, y0+3*k, k)
	}
}

// bow draws a red bow with two tails, its knot at x, y, k its scale.
func bow(pt *ui.Painter, x, y, k float32) {
	tail := func(d string, col ui.Color) {
		var path ui.Path
		if d == "l" {
			path.MoveTo(x, y).CubeTo(x-4*k, y+8*k, x-10*k, y+16*k, x-8*k, y+26*k).LineTo(x-3*k, y+22*k).LineTo(x+1*k, y+27*k).CubeTo(x, y+16*k, x+3*k, y+8*k, x, y).Close()
		} else {
			path.MoveTo(x, y).CubeTo(x+5*k, y+8*k, x+12*k, y+15*k, x+12*k, y+25*k).LineTo(x+7*k, y+22*k).LineTo(x+4*k, y+27*k).CubeTo(x+3*k, y+16*k, x+2*k, y+8*k, x, y).Close()
		}
		pt.FillPath(&path, col)
	}
	tail("l", ui.Hex("#b02219"))
	tail("r", ui.Hex("#c8302a"))
	loops(pt, x, y, k, ui.Hex("#d4332b"), ui.Hex("#a8221d"))
}

// loops draws a bow's two loops and its knot at x, y.
func loops(pt *ui.Painter, x, y, k float32, col, knot ui.Color) {
	for _, side := range []float32{-1, 1} {
		var loop ui.Path
		loop.MoveTo(x, y).CubeTo(x+side*14*k, y-12*k, x+side*20*k, y+2*k, x+side*14*k, y+6*k).
			CubeTo(x+side*9*k, y+9*k, x+side*4*k, y+4*k, x, y).Close()
		pt.FillPath(&loop, col)
	}
	pt.Fill(ui.Rect{X: x - 3.4*k, Y: y - 3.4*k, W: 6.8 * k, H: 6.8 * k}, knot, 3.4*k)
}

// baubles hang glass baubles on threads from the garland's joins, each
// swinging a little at t, in seconds; t that stays put holds them still.
func baubles(pt *ui.Painter, r ui.Rect, p *pal, t float64) {
	k := min(1, r.W/1000)
	xs := garlandJoins(r)
	top := r.Y + 9*k
	gold := ui.Hex("#d6b25a")
	for i, b := range []struct {
		x, thread, rad float32
		col            ui.Color
	}{
		{xs[0] + 6*k, 12, 6.5, ui.Hex("#2f8f5b")},
		{xs[1], 18, 9, ui.Hex("#d8322b")},
		{xs[2], 26, 8, ui.Hex("#d9a83a")},
		{xs[3] - 6*k, 14, 7, ui.Hex("#3d7fd6")},
	} {
		swing := .07 * math.Sin(t*1.3+float64(i)*1.3)
		l := (b.thread + b.rad + 3) * k
		dx, dy := float32(math.Sin(swing))*l, float32(math.Cos(swing))*l
		cx, cy := b.x+dx, top+dy
		rad := b.rad * k
		slant(pt, b.x, top, cx, cy, 1*k, gold.Alpha(.9))
		if p.dark {
			glowAt(pt, cx, cy, rad*2.6, b.col, .3)
		}
		pt.Fill(ui.Rect{X: cx - rad*.32, Y: cy - rad - 4*k, W: rad * .64, H: 4.5 * k}, gold, 1*k)
		pt.Fill(ui.Rect{X: cx - rad, Y: cy - rad, W: 2 * rad, H: 2 * rad}, b.col, rad)
		// The glass: darker below, a light up and to the left.
		pt.FillRadialGradient(ui.Rect{X: cx - rad, Y: cy - rad, W: 2 * rad, H: 2 * rad}, ui.RadialGradient{
			Center: ui.Point{X: .35, Y: .3}, Radius: rad * 1.6, Stops: []ui.GradientStop{
				{Color: ui.RGBA(255, 255, 255, .8), At: 0}, {Color: ui.RGBA(255, 255, 255, 0), At: .3},
				{Color: ui.RGBA(0, 0, 0, 0), At: .6}, {Color: ui.RGBA(0, 0, 0, .35), At: 1},
			}}, rad)
		var band ui.Path
		band.MoveTo(cx-rad*.92, cy+2*k).QuadTo(cx, cy+rad*.45+2*k, cx+rad*.92, cy+2*k)
		pt.StrokePath(&band, 1.4*k, ui.Hex("#f4d27a").Alpha(.85))
	}
}

// slant is a line at any angle, with round ends: the painter's Line draws
// only level and upright ones.
func slant(pt *ui.Painter, x0, y0, x1, y1, w float32, col ui.Color) {
	var path ui.Path
	path.MoveTo(x0, y0).LineTo(x1, y1).Cap(ui.RoundCap)
	pt.StrokePath(&path, w, col)
}
