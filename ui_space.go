package main

// The spacing scale the expanded panels are laid out on: every gap and
// inset is one of these, so blocks line up and keep one rhythm.
const (
	space1 = 4  // within a control: a label and its count
	space2 = 8  // between controls of one group: a strategy and its filters
	space3 = 12 // between a group's lines: a note under its controls
	space4 = 16 // around a group: the room above and below a block
	space5 = 24 // between groups that need air
)

// The expanded panels' measures.
const (
	paneX    = space5 // every block's left and right inset
	controlH = 32     // a row of controls: segments, a filter box, buttons
	barH     = 38     // the add bar at the top of 提供商: 扫码, the field, 添加, 创建复合节点…
	buttonH  = 28.8   // btn's height (padding 5 + a 12 line + 5 + its frame): what stands beside one matches it
)

// The type scale. Headings take one of three sizes, by how much of the
// window they head; text below them stays within 10.5–14. Much of the
// code still writes the half sizes between these (11, 11.5, 13): bring a
// size onto the scale where it is touched.
const (
	textPage    = 24 // a page's own heading: 连接/日志/设备, a provider's name, an empty page
	textTitle   = 22 // an expanded panel's title: 应用, 实时事件, a route group's name
	textSection = 18 // a dialog's or a section's title
	textRow     = 14 // the name that leads a row or a card: a route, a node, a service
	textBody    = 12.5
	textMeta    = 12   // what qualifies a row: counts, hosts, times
	textLabel   = 10.5 // kickers and column heads, spaced out
)
