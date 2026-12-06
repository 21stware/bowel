package ui

import "time"

// Spatial focus: a TV remote or a game pad has arrows and OK, no pointer
// and no Tab. With SpatialFocus on, the elements that click take the focus
// as buttons do, the arrows no element takes move the focus to the nearest
// one that way, as Android's FocusFinder does, and Enter (the remote's OK)
// clicks it. (Bowel patch, for Android TV.)

// SpatialFocus turns on moving the focus with the arrow keys, by where the
// elements are, for a remote control. Off (the default) the arrows scroll
// and only Focusable elements take the focus, as before. Set it before the
// window shows; it is read on every frame.
var SpatialFocus bool

// How a remote's focus looks (spatialCapsule, spatialRing), seen across a
// room: a capsule in the theme's ink (Theme.Inverse) under what has the
// focus, its text and icons turned to the paper (InverseText), at least
// spatialPadX and spatialPadY around them, with spatialRadius corners where
// the element has none, and spatialEdge in from the window's sides; or,
// around a small control with no text and a text field, a ring of ink
// spatialStroke wide, spatialGap out from it.
const (
	spatialPadX   = 12
	spatialPadY   = 6
	spatialRadius = 10
	spatialEdge   = 8
	spatialGap    = 3
	spatialStroke = 3
	// spatialSmall is the largest side of a small control.
	spatialSmall = 48
)

// spatialBackdrop is the share of the window an element covers from which
// it is no place for the focus: a backdrop taking the presses outside a
// sheet or a dialog, a page's background.
const spatialBackdrop = 0.85

// spatialItem is an element the focus can move to, where it showed in
// the last frame.
type spatialItem struct {
	id    uint64
	r     Rect
	modal uint64
}

// spatialNav is what spatial focus keeps between frames.
type spatialNav struct {
	items []spatialItem
	w, h  float32
	// pending is the arrow that found nothing and scrolled: the frame
	// after the scroll looks again for what came into view.
	pending Key
	// editing is the text field OK opened for typing (spatialEditKey).
	editing uint64
	// last is where the focus was in the last frame it was on one of the
	// items, had whether it was.
	last Rect
	had  bool
	// name is the text of the element with the focus in the last frame
	// it was on one (spatialName); lostAt when, since, it is on none.
	name   string
	lostAt time.Time
}

// spatialTyping reports whether the focused element may take text from
// the keyboard, which opens the on-screen keyboard: always without
// SpatialFocus; with it, once OK opened the field, as on Android TV, where
// moving the focus onto a field opens no keyboard that would then take
// the arrows.
func (rt *engine) spatialTyping() bool {
	if !SpatialFocus {
		return true
	}
	n := &rt.spatial
	if n.editing != 0 && n.editing != rt.focused {
		n.editing = 0 // the focus left it
	}
	return n.editing != 0
}

// spatialEditKey takes the keys of a remote on a text field, before the
// field does. Not yet opened, it is a place the focus stops at, as a
// button: the arrows move on, OK opens it for typing. Opened, left and
// right move its caret, and leave it at its ends; up and down leave it, a
// text area's too. Leaving closes it; Back (Escape) closes it, or, not
// open, leaves it. It reports whether it took the key.
func (rt *engine) spatialEditKey(k keyEvent) bool {
	if !SpatialFocus || k.mods != 0 {
		return false
	}
	s := rt.states[rt.focused]
	if s == nil || s.flags&flagEditable == 0 || s.flags&flagDisabled != 0 {
		return false
	}
	open := rt.spatial.editing == s.id
	switch k.key {
	case KeyEnter:
		if open {
			return false // typing: a new line, or the field's submit
		}
		rt.spatial.editing = s.id
		rt.focusVisible = true
		rt.requestFrame()
		return true
	case KeyLeft, KeyRight:
		if open && s.editor != nil {
			a, b := s.editor.selection()
			if k.key == KeyLeft && b > 0 || k.key == KeyRight && a < s.editor.buf.n {
				return false // the caret's
			}
		}
	case KeyEscape:
		// Back, as Android hands it on (Escape first): it closes the
		// field opened; on one not opened, it takes the focus out of it,
		// to the nearest element above, below or beside, rather than
		// clearing it; the next goes back.
		if open {
			rt.spatial.editing = 0
			rt.requestFrame()
			return true
		}
		for _, key := range []Key{KeyUp, KeyDown, KeyLeft, KeyRight} {
			if rt.spatialMove(key, false) {
				rt.requestFrame()
				return true
			}
		}
		return false
	case KeyUp, KeyDown:
	default:
		return false
	}
	if rt.spatialKey(k) {
		return true
	}
	if rt.claimed(k) {
		return false
	}
	// Nothing that way, nothing to scroll: kept from the field all the
	// same while it is not open, which would take it and keep the focus.
	return !open
}

// spatialCandidate reports whether the element takes the focus from the
// arrows: what takes the focus but a page (Focusable), and what clicks,
// as a button with OnClick or Clicked does, not a panel keeping the
// presses in it.
func (e *node) spatialCandidate() bool {
	if e.flags&flagFocusable != 0 {
		return e.flags&flagFocusTarget == 0
	}
	return e.flags&flagClickable != 0 && e.flags&flagPassThrough == 0 && (e.clickAction || e.flags&flagHover != 0)
}

// keyFocusable reports whether the element takes the keyboard focus:
// Focusable, or, with SpatialFocus, one that clicks.
func (e *node) keyFocusable() bool {
	return e.flags&flagFocusable != 0 || SpatialFocus && e.flags&flagFocusTarget == 0 && e.spatialCandidate()
}

// noteSpatial notes, as the frame commits, an element the arrows may
// move the focus to: vis is its box in the window, v what shows of it.
func (rt *engine) noteSpatial(e *node, vis, v Rect) {
	if !e.spatialCandidate() || v.W <= 0 || v.H <= 0 {
		return
	}
	n := &rt.spatial
	if n.w > 0 && n.h > 0 && vis.W*vis.H >= spatialBackdrop*n.w*n.h {
		return
	}
	n.items = append(n.items, spatialItem{e.id, vis, rt.commitScope.modal})
}

// spatialPrune takes out of the places for the focus an element around
// others that take it, as a card that clicks holding switches and rows:
// the arrows go to them, as Android's focus goes to a container's children
// before it (FOCUS_AFTER_DESCENDANTS), and a row holding a switch gives way
// to the switch.
func (rt *engine) spatialPrune() {
	n := &rt.spatial
	if len(n.items) < 2 {
		return
	}
	at := make(map[uint64]int, len(n.items))
	for i, it := range n.items {
		at[it.id] = i
	}
	drop := map[int]bool{}
	for _, it := range n.items {
		for s := rt.states[it.id]; s != nil && s.parent != 0; {
			s = rt.states[s.parent]
			if s == nil {
				break
			}
			if i, ok := at[s.id]; ok {
				drop[i] = true
			}
		}
	}
	if len(drop) == 0 {
		return
	}
	kept := n.items[:0]
	for i, it := range n.items {
		if !drop[i] {
			kept = append(kept, it)
		}
	}
	n.items = kept
}

// spatialCommitted runs as the frame commits: an arrow that scrolled for
// want of an element that way looks again among those it brought in.
func (rt *engine) spatialCommitted() {
	n := &rt.spatial
	if SpatialFocus {
		rt.spatialPrune()
		rt.spatialKeep()
	}
	if n.pending == 0 {
		return
	}
	key := n.pending
	n.pending = 0
	if rt.spatialMove(key, true) {
		rt.requestFrame()
	} else if rt.scrollKey(0, key) {
		// Still nothing of the page that way in view: on, a line a
		// frame, until something comes in or the page ends.
		n.pending = key
	}
}

// spatialKeep keeps a remote's focus on something: on the element at the
// top left once the window shows, so the first arrow already moves a focus
// one sees; and, where the element with it went, as a row a press built
// again, on the one nearest to where it was.
func (rt *engine) spatialKeep() {
	n := &rt.spatial
	if s := rt.states[rt.focused]; s != nil && s.seen == rt.frame && s.pass == rt.pass {
		for _, it := range n.items {
			if it.id == rt.focused {
				n.last, n.had, n.lostAt = it.r, true, time.Time{}
				n.name = spatialName(s.node)
				break
			}
		}
		return
	}
	now := rt.now()
	if n.lostAt.IsZero() {
		n.lostAt = now
	}
	best := -1
	var bestD float32
	for i, it := range n.items {
		if rt.modal != 0 && it.modal != rt.modal {
			continue
		}
		if n.had && n.name != "" {
			// The same element built again, under another key.
			if s := rt.states[it.id]; s != nil && spatialName(s.node) == n.name {
				best = i
				break
			}
		}
		var d float32
		if n.had {
			dx := it.r.X + it.r.W/2 - (n.last.X + n.last.W/2)
			dy := it.r.Y + it.r.H/2 - (n.last.Y + n.last.H/2)
			d = dx*dx + dy*dy
		} else {
			d = it.r.X*it.r.X + it.r.Y*it.r.Y
		}
		if best < 0 || d < bestD {
			best, bestD = i, d
		}
	}
	if best < 0 {
		return
	}
	if n.had && (n.name == "" || spatialName(rt.states[n.items[best].id].node) != n.name) && now.Sub(n.lostAt) < spatialSettle {
		// Not found again yet: the page may still be building, a moment.
		rt.requestFrame()
		return
	}
	rt.focusSpatial(n.items[best].id)
	rt.requestFrame()
}

// spatialSettle is how long a remote's focus waits, its element gone, for
// one of the same text to show before going to the nearest.
const spatialSettle = 300 * time.Millisecond

// spatialName is what tells an element built again under another key
// from the others: its label, else its first text.
func spatialName(e *node) string {
	if e == nil {
		return ""
	}
	if e.label != "" {
		return e.label
	}
	if e.kind == kindText && e.text != "" {
		return e.text
	}
	for c := e.first; c != nil; c = c.next {
		if t := spatialName(c); t != "" {
			return t
		}
	}
	return ""
}

// spatialKey moves the focus with an arrow; else, unless a shortcut
// around the focus takes the arrow, scrolls. It reports whether it did
// either. The move comes before the shortcuts: a list's arrows that move
// its selection, say, would keep a remote's focus in its search field.
func (rt *engine) spatialKey(k keyEvent) bool {
	if !SpatialFocus || k.mods != 0 {
		return false
	}
	switch k.key {
	case KeyUp, KeyDown, KeyLeft, KeyRight:
	default:
		return false
	}
	rt.spatial.pending = 0
	if rt.spatialMove(k.key, true) {
		rt.requestFrame()
		return true
	}
	if rt.claimed(k) {
		return false
	}
	if rt.scrollKey(k.mods, k.key) {
		rt.spatial.pending = k.key
		return true
	}
	return false
}

// spatialMove moves the focus to the nearest element the arrow points
// to, in the dialog on top if one shows, or, with the focus on none of
// them, to the one at the top left. It reports whether it moved it.
// With scrollFirst, it doesn't take the focus out of the container that
// scrolls around it while that can still scroll that way: the rows above,
// scrolled out of view, come before the tabs over the page; the caller
// scrolls instead and looks again.
func (rt *engine) spatialMove(key Key, scrollFirst bool) bool {
	items := rt.spatial.items
	m := rt.modal
	from := -1
	for i, it := range items {
		if it.id == rt.focused && (m == 0 || it.modal == m) {
			from = i
			break
		}
	}
	best, bestBeam, bestLCA := -1, false, 0
	var bestScore float32
	var anc map[uint64]int
	if from >= 0 {
		anc = rt.spatialAncestors(items[from].id)
	}
	for i, it := range items {
		if i == from || m != 0 && it.modal != m {
			continue
		}
		if from < 0 {
			// The first: the nearest to the window's top left corner, as
			// a page reads, rather than a button alone at the top right.
			if d := it.r.X*it.r.X + it.r.Y*it.r.Y; best < 0 || d < bestScore {
				best, bestScore = i, d
			}
			continue
		}
		src := items[from].r
		if !spatialAhead(key, src, it.r) {
			continue
		}
		beam := spatialInBeam(key, src, it.r)
		if !beam && !spatialPast(key, src, it.r) {
			// Off to the side, one goes there only wholly past this one:
			// down from a tab is not the rail beside it.
			continue
		}
		score := spatialScore(key, src, it.r)
		lca := rt.spatialShared(anc, it.id)
		switch {
		case best < 0:
		case beam && !bestBeam:
			// One in the beam wins but over one wholly nearer in the
			// same part of the page, or a nearer one: down from a tab goes
			// down its column, not to the rail beside it.
			if bestLCA >= lca && spatialFarEdge(key, src, items[best].r) < spatialNearEdge(key, src, it.r) {
				continue
			}
		case !beam && bestBeam:
			if lca < bestLCA || spatialFarEdge(key, src, it.r) >= spatialNearEdge(key, src, items[best].r) {
				continue
			}
		case !beam && lca != bestLCA:
			// Off to the side, the one in the nearer part of the page.
			if lca < bestLCA {
				continue
			}
		case !beam && spatialFarEdge(key, src, it.r) < spatialNearEdge(key, src, items[best].r):
			// Off to the side both, one wholly nearer the arrow's way: down
			// goes to the next row, however far along it its places are.
		case !beam && spatialFarEdge(key, src, items[best].r) < spatialNearEdge(key, src, it.r):
			continue
		case score >= bestScore:
			continue
		}
		best, bestBeam, bestScore, bestLCA = i, beam, score, lca
	}
	if from >= 0 && scrollFirst {
		if sc := rt.spatialScrolls(key); sc != 0 && (best < 0 || !rt.spatialHolds(sc, items[best].id)) {
			return false
		}
	}
	if best < 0 {
		return false
	}
	to := items[best].id
	if from >= 0 {
		to = rt.spatialEnter(items, best, anc)
	}
	rt.focusSpatial(to)
	return true
}

// spatialScrolls returns the innermost container around the focus that
// scrolls the arrow's way and can still go that way, 0 when none.
func (rt *engine) spatialScrolls(key Key) uint64 {
	for s := rt.states[rt.focused]; s != nil && s.parent != 0; {
		s = rt.states[s.parent]
		if s == nil {
			break
		}
		var can bool
		switch key {
		case KeyUp:
			can = s.flags&flagScrollY != 0 && s.scrollY > 0.5
		case KeyDown:
			can = s.flags&flagScrollY != 0 && s.scrollY < s.contentH-float64(s.h)-0.5
		case KeyLeft:
			can = s.flags&flagScrollX != 0 && s.scrollX > 0.5
		case KeyRight:
			can = s.flags&flagScrollX != 0 && s.scrollX < s.contentW-float64(s.w)-0.5
		}
		if can {
			return s.id
		}
	}
	return 0
}

// spatialHolds reports whether element outer holds element id.
func (rt *engine) spatialHolds(outer, id uint64) bool {
	for s := rt.states[id]; s != nil && s.parent != 0; {
		if s.parent == outer {
			return true
		}
		s = rt.states[s.parent]
	}
	return false
}

// spatialEnter is where an arrow from the element whose holders are anc
// lands, given that best is where it would: an element around best that
// names its entry (FocusEntry), and doesn't hold the one the arrow left,
// takes it to its entry instead, as a row of tabs takes it to the tab
// shown. An entry scrolled out of its row is gone to all the same, and
// the focus scrolls it in: down into a row of choices lands on the one
// chosen however far along it is. It decides at the key, so arrows
// pressed faster than frames come each go where they should.
func (rt *engine) spatialEnter(items []spatialItem, best int, anc map[uint64]int) uint64 {
	for s := rt.states[items[best].id]; s != nil; s = rt.states[s.parent] {
		if _, in := anc[s.id]; in {
			return items[best].id // moving inside it
		}
		if s.spatialEntry != 0 && s.spatialEntryAt+1 >= rt.frame {
			for _, it := range items {
				if it.id == s.spatialEntry && it.modal == items[best].modal {
					return it.id
				}
			}
			if e := rt.states[s.spatialEntry]; e != nil && rt.spatialHolds(s.id, e.id) {
				return e.id
			}
		}
		if s.parent == 0 {
			break
		}
	}
	return items[best].id
}

// FocusEntry has an arrow that brings the focus into e from outside land
// on entry, wherever in e it would: a row of tabs, the tab shown; the
// ways of choosing, the one chosen. Call it every frame. Only with
// SpatialFocus (Bowel patch).
func (e Element) FocusEntry(entry Element) Element {
	n, in := e.node(), entry.node()
	if n == nil || in == nil || !n.hasState() || !in.hasState() {
		return e
	}
	n.st.spatialEntry, n.st.spatialEntryAt = in.id, n.c.rt.frame
	return e
}

// spatialAncestors maps the elements holding id, and id, to how deep
// each is, the window's root 0.
func (rt *engine) spatialAncestors(id uint64) map[uint64]int {
	var chain []uint64
	for s := rt.states[id]; s != nil; s = rt.states[s.parent] {
		chain = append(chain, s.id)
		if s.parent == 0 {
			break
		}
	}
	m := make(map[uint64]int, len(chain))
	for i, a := range chain {
		m[a] = len(chain) - 1 - i
	}
	return m
}

// spatialShared is how deep the innermost element holding both id and
// the one anc was made for is: the deeper, the nearer they are in the
// page's parts.
func (rt *engine) spatialShared(anc map[uint64]int, id uint64) int {
	for s := rt.states[id]; s != nil; s = rt.states[s.parent] {
		if d, ok := anc[s.id]; ok {
			return d
		}
		if s.parent == 0 {
			break
		}
	}
	return -1
}

// focusSpatial focuses id from the keyboard and scrolls it into view.
func (rt *engine) focusSpatial(id uint64) {
	rt.focused = id
	rt.focusVisible = true
	rt.blinkStart = rt.now()
	rt.reveal(id)
}

// spatialAhead reports whether dst lies the way key points from src, as
// FocusFinder.isCandidate does.
func spatialAhead(key Key, src, dst Rect) bool {
	switch key {
	case KeyLeft:
		return (src.X+src.W > dst.X+dst.W || src.X >= dst.X+dst.W) && src.X > dst.X
	case KeyRight:
		return (src.X < dst.X || src.X+src.W <= dst.X) && src.X+src.W < dst.X+dst.W
	case KeyUp:
		return (src.Y+src.H > dst.Y+dst.H || src.Y >= dst.Y+dst.H) && src.Y > dst.Y
	case KeyDown:
		return (src.Y < dst.Y || src.Y+src.H <= dst.Y) && src.Y+src.H < dst.Y+dst.H
	}
	return false
}

// spatialPast reports whether dst starts where src ends, or further,
// the way key points.
func spatialPast(key Key, src, dst Rect) bool {
	const slack = 1
	switch key {
	case KeyLeft:
		return dst.X+dst.W <= src.X+slack
	case KeyRight:
		return dst.X >= src.X+src.W-slack
	case KeyUp:
		return dst.Y+dst.H <= src.Y+slack
	}
	return dst.Y >= src.Y+src.H-slack
}

// spatialInBeam reports whether dst overlaps src across the way key
// points: in the same row for left and right, the same column for up and
// down.
func spatialInBeam(key Key, src, dst Rect) bool {
	if key == KeyLeft || key == KeyRight {
		return dst.Y < src.Y+src.H && dst.Y+dst.H > src.Y
	}
	return dst.X < src.X+src.W && dst.X+dst.W > src.X
}

// spatialNearEdge is how far, the way key points, dst starts past src's
// edge; spatialFarEdge, how far it ends.
func spatialNearEdge(key Key, src, dst Rect) float32 {
	switch key {
	case KeyLeft:
		return max(0, src.X-(dst.X+dst.W))
	case KeyRight:
		return max(0, dst.X-(src.X+src.W))
	case KeyUp:
		return max(0, src.Y-(dst.Y+dst.H))
	}
	return max(0, dst.Y-(src.Y+src.H))
}

func spatialFarEdge(key Key, src, dst Rect) float32 {
	switch key {
	case KeyLeft:
		return max(1, src.X-dst.X)
	case KeyRight:
		return max(1, dst.X+dst.W-(src.X+src.W))
	case KeyUp:
		return max(1, src.Y-dst.Y)
	}
	return max(1, dst.Y+dst.H-(src.Y+src.H))
}

// spatialScore weighs the distance the way key points against the offset
// across it, as FocusFinder does (13 major² + minor²): lower is nearer.
func spatialScore(key Key, src, dst Rect) float32 {
	major := spatialNearEdge(key, src, dst)
	var minor float32
	if key == KeyLeft || key == KeyRight {
		minor = (src.Y + src.H/2) - (dst.Y + dst.H/2)
	} else {
		minor = (src.X + src.W/2) - (dst.X + dst.W/2)
	}
	return 13*major*major + minor*minor
}

// spatialRinged reports whether a remote's focus rings e rather than
// filling it: a text field, whose own colors are no capsule's, and a small
// control with no text, a switch, a dot or a close button, which a capsule
// would bury.
func spatialRinged(e *node) bool {
	return e.kind == kindInput || e.w <= spatialSmall && e.h <= spatialSmall && !spatialHasText(e)
}

func spatialHasText(e *node) bool {
	if e.flags&flagInvisible != 0 {
		return false
	}
	if e.kind == kindText && e.tl != nil && e.tl.Width > 0 {
		return true
	}
	for c := e.first; c != nil; c = c.next {
		if spatialHasText(c) {
			return true
		}
	}
	return false
}

// spatialContent widens r to the content boxes of the text and icons in
// e, those not transformed apart from it.
func spatialContent(e *node, r *Rect, ok *bool) {
	if e.flags&flagInvisible != 0 {
		return
	}
	mark := e.fill == fillColor && e.bg.A > 0 && e.w <= spatialSmall/3 && e.h <= spatialSmall/3
	if e.kind == kindText || e.kind == kindIcon || mark {
		// Text, icons, and marks of color, as a group's square.
		b := e.contentBox()
		if mark {
			b = Rect{e.x, e.y, e.w, e.h}
		}
		if b.W > 0 && b.H > 0 {
			if *ok {
				*r = union(*r, b)
			} else {
				*r, *ok = b, true
			}
		}
	}
	for c := e.first; c != nil; c = c.next {
		if !c.transform.set() {
			spatialContent(c, r, ok)
		}
	}
}

// local maps w, a box in the window, into the space box, painting now,
// is in, where the transform only moves and scales.
func (p *Painter) local(box, w Rect) Rect {
	tb := transformRect(p.transform, box)
	if box.W <= 0 || box.H <= 0 || tb.W <= 0 || tb.H <= 0 {
		return w
	}
	sx, sy := tb.W/box.W, tb.H/box.H
	return Rect{box.X + (w.X-tb.X)/sx, box.Y + (w.Y-tb.Y)/sy, w.W / sx, w.H / sy}
}

// spatialCapsule fills a remote's focus capsule under e's content, box its
// box, and sets the color its text and icons paint in.
func (p *Painter) spatialCapsule(e *node, box Rect) {
	fill, ink := p.Theme().inverse()
	r := box
	var content Rect
	ok := false
	if spatialContent(e, &content, &ok); ok {
		// Room around the text, where the element leaves too little,
		// as a link of bare text has.
		r = union(r, Rect{content.X - spatialPadX, content.Y - spatialPadY, content.W + 2*spatialPadX, content.H + 2*spatialPadY})
	}
	// Off the window's sides, as a rail's items reach them: in from both
	// of the element's, so it stays centered on it.
	win := p.local(box, Rect{0, 0, p.rt.spatial.w, p.rt.spatial.h})
	if p.rt.spatial.w > 0 {
		in := max(0, win.X+spatialEdge-r.X, r.X+r.W-(win.X+win.W-spatialEdge))
		r.X, r.W = r.X+in, r.W-2*in
	}
	// Inside what clips it, a card's edge, a list's, a little in from it
	// where it would reach it.
	c := p.local(box, p.clip)
	const in = spatialEdge / 2
	if r.X < c.X+in {
		r.W, r.X = r.W-(c.X+in-r.X), c.X+in
	}
	if r.X+r.W > c.X+c.W-in {
		r.W = c.X + c.W - in - r.X
	}
	if r.Y < c.Y {
		r.H, r.Y = r.H-(c.Y-r.Y), c.Y
	}
	if r.Y+r.H > c.Y+c.H {
		r.H = c.Y + c.H - r.Y
	}
	if r.W <= 0 || r.H <= 0 {
		return
	}
	radius := e.radius
	if radius == ([4]float32{}) {
		radius = [4]float32{spatialRadius, spatialRadius, spatialRadius, spatialRadius}
	}
	for i := range radius {
		radius[i] = min(radius[i], r.W/2, r.H/2)
	}
	p.fill(r, radius, fill, 0, Color{})
	p.ink = ink
}

// spatialRing rings a remote's focus around e, a small control or a text
// field, box its box: spatialGap out from it, a field's frame rather than
// the field inside it, and at least spatialPadX and spatialPadY from the
// text of a field without one; inside what clips it, nearer, or inside
// its edge where it leaves no room.
func (p *Painter) spatialRing(e *node, box Rect) {
	fill, _ := p.Theme().inverse()
	r, radius := box, e.radius
	dx, dy := float32(spatialGap), float32(spatialGap)
	if e.kind == kindInput {
		if f := spatialFrame(e); f != nil && f != e {
			r, radius = Rect{f.x, f.y, f.w, f.h}, f.radius
		} else {
			dx = max(dx, spatialPadX-e.pad[3])
			dy = max(dy, spatialPadY-e.pad[0])
		}
	}
	out := Rect{r.X - dx - spatialStroke, r.Y - dy - spatialStroke, r.W + 2*(dx+spatialStroke), r.H + 2*(dy+spatialStroke)}
	out = intersect(out, p.local(box, p.clip))
	if out.W <= 2*spatialStroke || out.H <= 2*spatialStroke {
		return
	}
	if radius == ([4]float32{}) {
		radius = [4]float32{spatialRadius / 2, spatialRadius / 2, spatialRadius / 2, spatialRadius / 2}
	}
	for i := range radius {
		radius[i] = min(radius[i]+dx+spatialStroke, out.W/2, out.H/2)
	}
	// The stroke inside out's edge.
	p.fill(out, radius, Color{}, spatialStroke, fill)
}

// spatialFrame returns the box drawn around text field e, for a remote's
// ring to go round: e's own border, else that of an element a little
// larger holding it, as a search field's with its icon and filter button;
// nil for a field drawn bare, as a name to edit in place.
func spatialFrame(e *node) *node {
	f := e
	for range 4 {
		if f == nil || f.w > e.w*2+80 || f.h > e.h*2+8 {
			return nil
		}
		if f.hasBorder() || f.fill == fillColor && f.bg.A > 0 && f != e {
			return f
		}
		f = f.parent
	}
	return nil
}

// FocusedRect returns the box in the window of the element with the
// keyboard focus, and whether one has it, for tests.
func (t *Tester) FocusedRect() (Rect, bool) {
	s := t.rt.states[t.rt.focused]
	if s == nil {
		return Rect{}, false
	}
	return Rect{s.x, s.y, s.w, s.h}, true
}
