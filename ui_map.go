package main

// The exit map: an arc from 你 to the exit of each route, thicker for
// more traffic, with dots travelling along it. The view fits whatever
// places are known (you may be anywhere), wrapping longitudes around you
// so that arcs take the short way. Arc ends, widths and opacities ease to
// their targets, so switching a node slides its arc to the new city.

import (
	"context"
	"encoding/base64"
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/geo"
	"github.com/oboo/moho/internal/i18n"
)

// youTrace, if set, sees where you are drawn on the map in each frame, and
// where its land's dots are laid out from (one is there); for tests.
var youTrace func(x, y, landX, landY float32)

// turnsTrace, if set, sees by how much each turn of the world the map
// draws you, the routes and the places on is moved, in each frame; for
// tests.
var turnsTrace func(shifts []float32)

// mapTrace, if set, sees the map's box and the names written on it in
// each frame, with their marks; for tests.
var mapTrace func(r ui.Rect, names []mapName)

// legendTrace, if set, sees the rows of the map's legend as laid out.
var legendTrace func(rows []ui.Rect)

// cardTrace, if set, sees a route card's node name and delay as laid out.
var cardTrace func(route string, name, delay ui.Rect)

type mapName struct {
	text        string
	mark, label ui.Rect
}

func bg() context.Context { return context.Background() }

type mapPoint struct {
	x, y  float32 // 0–1 within the map
	label string
	known bool
}

// projection fits places into a unit square, equirectangular, with the
// longitudes unwrapped around the user's.
type projection struct {
	lon0, lon1, lat0, lat1 float64
	aspect                 float64 // of the area it is fitted to, w/h
	span                   float32 // the share of the width it may use, from the left
}

func (pr projection) spanOr1() float32 {
	if pr.span <= 0 {
		return 1
	}
	return pr.span
}

func (pr projection) at(lat, lon float64) (float32, float32) {
	x := (lon - pr.lon0) / (pr.lon1 - pr.lon0) * float64(pr.spanOr1())
	y := (pr.lat1 - lat) / (pr.lat1 - pr.lat0)
	return float32(x), float32(y)
}

func unwrap(lon, around float64) float64 {
	for lon-around > 180 {
		lon -= 360
	}
	for lon-around < -180 {
		lon += 360
	}
	return lon
}

// maxLonSpan is the most of the world, in degrees of longitude, a map
// shows across.
const maxLonSpan = 300

func fit(places []*Place, around float64, aspect float64) projection {
	lon0, lon1, lat0, lat1 := 1e9, -1e9, 1e9, -1e9
	for _, pl := range places {
		lon := unwrap(pl.Lon, around)
		lon0, lon1 = math.Min(lon0, lon), math.Max(lon1, lon)
		lat0, lat1 = math.Min(lat0, pl.Lat), math.Max(lat1, pl.Lat)
	}
	if lon0 > lon1 { // nothing known: East Asia
		lon0, lon1, lat0, lat1 = 96, 150, -4, 46
	}
	// At least 40°×24°, padded, and shaped like the area.
	cx, cy := (lon0+lon1)/2, (lat0+lat1)/2
	w, h := math.Max(lon1-lon0, 40)*1.3, math.Max(lat1-lat0, 24)*1.45
	k := math.Cos(cy * math.Pi / 180) // a degree of longitude is shorter away from the equator
	if w*k/h < aspect {
		w = h * aspect / k
	} else {
		h = w * k / aspect
	}
	// A strip wider than a turn of the world would show it twice over: it
	// shows a band of it instead, at most 300° across.
	if w > maxLonSpan {
		w = maxLonSpan
		h = w * k / aspect
	}
	// Never beyond the poles: a tall, narrow area shows more ocean, not 120°N.
	h = math.Min(h, 150)
	cy = math.Max(-75+h/2, math.Min(80-h/2, cy))
	return projection{lon0: cx - w/2, lon1: cx + w/2, lat0: cy - h/2 - h*.04, lat1: cy + h/2 - h*.04, aspect: aspect}
}

// land is landGrid decoded: whether the cell at row (from 90°N) and col
// (from 180°W) is land.
var land = func() func(row, col int) bool {
	b, err := base64.StdEncoding.DecodeString(landGrid)
	if err != nil {
		panic(err)
	}
	cols, rows := 360/landStep, 180/landStep
	return func(row, col int) bool {
		if row < 0 || row >= rows {
			return false
		}
		i := row*cols + ((col%cols)+cols)%cols
		return b[i/8]>>(i%8)&1 != 0
	}
}()

// mapFlowPeriod is how long, in milliseconds, a comet takes along its arc.
const mapFlowPeriod = 3400

// landDots calls dot at every pitch DIPs of r where there is land: the
// same density however far the map is zoomed, a sketch of where the
// places are, not a chart of the coasts. One dot is at (ax, ay), where a
// place on the map is drawn, so that they move with it as the map pans;
// as it zooms, the dots stay put around that place rather than slide past
// it, as a lattice anchored far away (at 0°, 0°) would.
func landDots(pr projection, r ui.Rect, pitch, ax0, ay0 float32, dot func(x, y float32)) {
	pxLon := float64(r.W*pr.spanOr1()) / (pr.lon1 - pr.lon0)
	pxLat := float64(r.H) / (pr.lat1 - pr.lat0)
	p := float64(pitch)
	ax, ay := float64(ax0), float64(ay0)
	x0 := ax + math.Ceil((float64(r.X)-ax)/p)*p
	y0 := ay + math.Ceil((float64(r.Y)-ay)/p)*p
	for y := y0; y < float64(r.Y+r.H); y += p {
		lat := pr.lat1 - (y-float64(r.Y))/pxLat
		if lat <= -90 || lat >= 90 {
			continue
		}
		row := int((90 - lat) / landStep)
		for x := x0; x < float64(r.X+r.W); x += p {
			lon := pr.lon0 + (x-float64(r.X))/pxLon
			if land(row, int(math.Floor((lon+180)/landStep))) {
				dot(float32(x), float32(y))
			}
		}
	}
}

// mapView is how the expanded map is panned and zoomed from where it fits
// the places: zoom times as large (0 for 1), its center moved by dlon and
// dlat degrees.
type mapView struct {
	zoom       float64
	dlon, dlat float64
	moved      bool // by the pointer since the last frame: the map follows at once
	press      *mapPress
}

type mapPress struct {
	x, y    float32 // where it went down
	dragged bool
}

// view is pr panned and zoomed by v.
func (pr projection) view(v mapView) projection {
	z := v.zoom
	if z == 0 {
		z = 1
	}
	cx, cy := (pr.lon0+pr.lon1)/2+v.dlon, (pr.lat0+pr.lat1)/2+v.dlat
	w, h := (pr.lon1-pr.lon0)/z, (pr.lat1-pr.lat0)/z
	pr.lon0, pr.lon1, pr.lat0, pr.lat1 = cx-w/2, cx+w/2, cy-h/2, cy+h/2
	return pr
}

// pan moves the view of fit, shown in a box w×h DIPs, by dx, dy DIPs.
func (v *mapView) pan(fit projection, w, h, dx, dy float32) {
	pr := fit.view(*v)
	v.dlon -= float64(dx/(w*fit.spanOr1())) * (pr.lon1 - pr.lon0)
	v.dlat += float64(dy/h) * (pr.lat1 - pr.lat0)
	v.clamp(fit)
}

// zoomAt zooms the view by s, keeping the place at (x, y) where it is.
func (v *mapView) zoomAt(fit projection, w, h, x, y float32, s float64) {
	pr := fit.view(*v)
	fx, fy := float64(x/(w*fit.spanOr1())), float64(y/h)
	lon, lat := pr.lon0+fx*(pr.lon1-pr.lon0), pr.lat1-fy*(pr.lat1-pr.lat0)
	z := v.zoom
	if z == 0 {
		z = 1
	}
	fw, fh := fit.lon1-fit.lon0, fit.lat1-fit.lat0
	// From the whole world (in height or width) to a city or so.
	z = max(fh/170, fw/360, min(z*s, fw/8))
	v.zoom = z
	w2, h2 := fw/z, fh/z
	v.dlon = lon - fx*w2 + w2/2 - (fit.lon0+fit.lon1)/2
	v.dlat = lat + fy*h2 - h2/2 - (fit.lat0+fit.lat1)/2
	v.clamp(fit)
}

// clamp keeps the view off the poles, and its center within half a turn
// of where it fits the places.
func (v *mapView) clamp(fit projection) {
	pr := fit.view(*v)
	h, cy := pr.lat1-pr.lat0, (pr.lat0+pr.lat1)/2
	lo, hi := -90+h/2, 90-h/2
	if lo > hi {
		lo, hi = 0, 0
	}
	v.dlat += max(lo, min(hi, cy)) - cy
	// The world goes round: a view panned a turn or more is the same
	// view, and its center stays within half a turn of the places.
	v.dlon = math.Remainder(v.dlon, 360)
}

// mapInput pans the expanded map as the pointer drags it or two fingers
// scroll it, and zooms it as they pinch or a mouse wheel turns; a click
// that doesn't drag folds it up.
func (u *UI) mapInput(e ui.Element, fit projection, box ui.Rect) {
	v := &u.home.mapView
	e.Cursor(style.CursorGrab)
	if v.press != nil && v.press.dragged {
		e.Cursor(style.CursorGrabbing)
	}
	e.HandleInput(func(ev ui.InputEvent) bool {
		// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
		switch ev.Kind {
		case ui.InputPointerDown:
			if ev.Button != 0 {
				return false
			}
			v.press = &mapPress{x: ev.X, y: ev.Y}
		case ui.InputPointerMove:
			pr := v.press
			if pr == nil || ev.Button != 0 {
				return false
			}
			dx, dy := ev.X-pr.x, ev.Y-pr.y
			if !pr.dragged && dx*dx+dy*dy < 16 {
				return true
			}
			pr.dragged = true
			v.pan(fit, box.W, box.H, dx, dy)
			pr.x, pr.y, v.moved = ev.X, ev.Y, true
		case ui.InputPointerUp:
			pr := v.press
			v.press = nil
			if pr == nil {
				return false
			}
			if !pr.dragged && !ev.Canceled {
				u.home.x = ""
			}
		case ui.InputScroll:
			if ev.Precise && ev.Mods&ui.Ctrl == 0 {
				v.pan(fit, box.W, box.H, -ev.DX, -ev.DY)
			} else {
				v.zoomAt(fit, box.W, box.H, ev.X, ev.Y, math.Exp(float64(-ev.DY)*.004))
			}
			v.moved = true
		case ui.InputZoom:
			v.zoomAt(fit, box.W, box.H, ev.X, ev.Y, float64(ev.Scale))
			v.moved = true
		default:
			return false
		}
		return true
	})
}

// mapPitch is how far apart the land dots are, in DIPs.
const mapPitch = 7

func (u *UI) mapCell(p *pal, v string, box ui.Rect) {
	c := ui.Current()
	s := u.snap
	phone := onPhone()
	// On a phone, not taken over, the routes and their exits show as they
	// are, not grayed (only the state line says it is off); nothing moves
	// along them, as nothing goes.
	flowing := s.Takeover.On
	on := flowing || phone
	// What to draw.
	var you *Place
	if s.You != nil {
		you = s.You.Place
	}
	type arc struct {
		route, color string
		node         NodeView
		place        *Place
		share        float64
		live         bool
	}
	var arcs []arc
	var places []*Place
	if you != nil {
		places = append(places, you)
	}
	for _, r := range s.Routes {
		if r.Direct {
			continue
		}
		n, ok := u.node(r.Node)
		if !ok {
			continue
		}
		u.see(n.Name, r.Main.URL)
		a := arc{route: r.ID, node: n.On(r.ID), place: n.Where.Place, share: r.Share, live: u.active(r.ID) || phone && u.inMode(r.ID)}
		arcs = append(arcs, a)
		if a.place != nil {
			places = append(places, a.place)
		}
	}
	around := 120.0
	if you != nil {
		around = you.Lon
	}
	// Expanded, the route cards take the right 300 DIPs: fit the places left of them.
	span := float32(1)
	if v == "expanded" && box.W > 600 {
		span = (box.W - 300) / box.W
	} else if lw := u.home.legendW; v != "expanded" && lw > 0 && box.W > 3*lw {
		// The legend takes the right of the map: fit the places left of it.
		span = (box.W - lw - 28) / box.W
	}
	aspect := float64(box.W * span / max(box.H, 1))
	fitted := fit(places, around, aspect)
	fitted.span = span
	// The stats take the top 44 DIPs of a cell's map, and the legend's
	// last line the bottom 24: a short one zooms out until the places, and
	// their labels, sit between them.
	if v != "expanded" && box.W >= 300 && box.H >= 170 && len(places) > 0 {
		north, south := places[0].Lat, places[0].Lat
		for _, pl := range places {
			north, south = math.Max(north, pl.Lat), math.Min(south, pl.Lat)
		}
		g := float64(44 / box.H)
		if lat1 := (north - g*fitted.lat0) / (1 - g); lat1 > fitted.lat1 {
			grow := (fitted.lon1 - fitted.lon0) * ((lat1-fitted.lat0)/(fitted.lat1-fitted.lat0) - 1) / 2
			fitted.lat1 = lat1
			fitted.lon0, fitted.lon1 = fitted.lon0-grow, fitted.lon1+grow
		}
		g = float64(24 / box.H)
		if lat0 := (south - g*fitted.lat1) / (1 - g); lat0 < fitted.lat0 {
			grow := (fitted.lon1 - fitted.lon0) * ((fitted.lat1-lat0)/(fitted.lat1-fitted.lat0) - 1) / 2
			fitted.lat0 = lat0
			fitted.lon0, fitted.lon1 = fitted.lon0-grow, fitted.lon1+grow
		}
	}

	h := &u.home
	e := ui.Box().Key("map").Style(style.Width(style.Fill), style.Height(style.Fill))
	target := fitted
	if v == "expanded" {
		target = fitted.view(h.mapView)
		u.mapInput(e, fitted, box)
	} else {
		h.mapView = mapView{}
	}
	// The view eases to where it fits the places, and follows the pointer
	// at once; so do the places on it, by their degrees, so that they
	// stay on their land.
	ease := ui.Animation{Duration: 700 * time.Millisecond, Ease: ui.CubicBezier(.32, .86, .22, 1)}
	follow := func(name string, v float64) float64 {
		if h.mapView.moved {
			// TODO(mygo 1.0): animations keyed on an element are gone: Jump, Velocity and Settled are methods of the *ui.Animated made once (see docs/ui/migration.md#animation)
			return float64(e.Jump(name, float32(v)))
		}
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
		return float64(e.AnimateTo(name, float32(v), ease))
	}
	pr := target
	pr.lon0, pr.lon1 = follow("lon0", target.lon0), follow("lon1", target.lon1)
	pr.lat0, pr.lat1 = follow("lat0", target.lat0), follow("lat1", target.lat1)
	// A place on pr, by its degrees as they ease; one not known stays
	// at (fx, fy) of the view.
	place := func(key string, pl *Place, fx, fy float64) (float32, float32) {
		lat, lon := target.lat1-fy*(target.lat1-target.lat0), target.lon0+fx/float64(span)*(target.lon1-target.lon0)
		if pl != nil {
			lat, lon = pl.Lat, unwrap(pl.Lon, around)
		}
		return pr.at(follow("lat"+key, lat), follow("lon"+key, lon))
	}
	yx, yy := place("you", you, .5, .55)
	type drawn struct {
		x, y   float32
		w, a   *paintEase // eased as the map paints (paintEase)
		col    style.Color
		label  string
		known  bool
		head   bool
		route  string
		wv, av float32 // w and a as painted now
		draw   float32 // how much of the arc is drawn, 0–1
		off    float32 // where its comets are in the flow's cycle
	}
	var ds []drawn
	ex, exOK := u.exitNode()
	for i, a := range arcs {
		label, known := i18n.T("定位中…", "Locating…"), false
		if a.node.Where.Source != "locating" {
			label = i18n.T("位置未知", "Unknown location")
		}
		if a.place != nil {
			label, known = geo.Display(a.place.City), true
		}
		tx, ty := place(a.route, a.place, .64, .8)
		w, al := float32(1), float32(.3)
		if a.live {
			// Thicker with traffic, but a hairline still: 1.2 to 4 px.
			w, al = 1.2+float32(a.share)*2.8, .9
		}
		if !on {
			w, al = 0, 0
		}
		draw := float32(0)
		if on {
			draw = 1
		}
		ds = append(ds, drawn{
			draw: e.AnimateTo("d"+a.route, draw, ui.Animation{Duration: 1100 * time.Millisecond, Ease: ui.CubicBezier(.45, 0, .2, 1)}),
			off:  float32(i) * .37,
			x:    tx, y: ty,
			w: h.paintEase(v+"/w"+a.route, w), a: h.paintEase(v+"/a"+a.route, al),
			col: p.routeColor(a.route), label: label, known: known, route: a.route,
			head: exOK && a.place != nil && ex.Where.Place != nil && ex.Where.Place.City == a.place.City,
		})
	}
	// Only now: the places above follow the pointer as the view does.
	h.mapView.moved = false
	// The land's dots are laid out from you; where you are not known, you
	// stay put in the view, so they go from 0°, 0° to move with the map.
	anchorX, anchorY := pr.at(0, 0)
	if you != nil {
		anchorX, anchorY = yx, yy
	}
	small := box.W < 300 || box.H < 170
	// On a phone's board the map is a strip at the top, with the speed in
	// a corner (phoneMapSpeed). Short as it is, it names every place, not
	// only the exit in use: each name, and 你's, goes where it is clear of
	// the others, the speed and the strip's edge, and one with no clear
	// side is left out, the exit's first, then 你's, then the others'.
	strip := phone && v == "normal"
	bare := small && !strip // marks with no names, but the exit's
	// The caption and the legend, or the route cards, as last laid out:
	// the names on the map keep off them.
	var keepOff []ui.Rect
	// The skin's map surface holds still where the window is not in use.
	// TODO(mygo 1.0): c.WindowActive() returns a ui.Reader[bool] in 1.0: read it with Get in a binding to follow it
	still := !c.WindowActive()
	grid := e.AnimateTo("grid", map[bool]float32{true: .6, false: .25}[on], ease)
	// What the map is drawn on: the cell's paper, or the sheet it opens to.
	ground := p.paper
	if v == "expanded" {
		ground = p.sheet
	}
	// plate lays a name on a patch of that ground, so the land's dots and
	// the lines do not run through its letters.
	plate := func(s ui.Span) ui.Span {
		s.Background, s.Radius, s.PaddingX, s.PaddingY = ground.Alpha(.86), p.r(3), 3, 1
		return s
	}

	// The land (and the skin's surface) and what goes over it are two
	// drawings: a frame that only paints again, for the comets, paints
	// what moves and leaves the land's thousands of dots as they were.
	paint := func(pt *ui.Painter, r ui.Rect, land bool) {
		if tvNoMap() {
			return // a TV shows the numbers, not the map (ui_tv_plain.go)
		}
		// shift moves what is drawn by a turn of the world (copies).
		var shift float32
		at := func(x, y float32) (float32, float32) { return r.X + x*r.W + shift, r.Y + y*r.H }
		// What moves on its own, the comets and the pulse around you, moves
		// with the frame's time and asks for frames that only paint: a
		// frame that builds the view again would build the whole window,
		// many times a second, for a few dots.
		now := pt.Now().UnixMilli()
		if tvPlain() {
			now = 0 // a TV's map holds still (ui_tv_plain.go)
		}
		phase := float32(now%mapFlowPeriod) / mapFlowPeriod
		comets := false
		// The land goes round the world, and so do you, the routes and the
		// places: each is drawn again a turn of the world (360°) to the
		// left or right wherever that turn shows, as the map is panned far
		// or zoomed out. The same arcs, at the same eased values, painted
		// again, not new elements.
		home, copies, pitch := float32(0), []float32{0}, float32(mapPitch)
		if world := r.W * pr.spanOr1() * float32(360/(pr.lon1-pr.lon0)); world > 0 && !math.IsInf(float64(world), 0) {
			// The dots fill a turn of the world a whole number of times
			// over, so that every turn of you sits on one, as the first.
			pitch = world / max(1, round(world/mapPitch))
			lo, hi := yx, yx
			for _, d := range ds {
				lo, hi = min(lo, d.x), max(hi, d.x)
			}
			// Room for the arcs' bulge and the names beside the marks.
			const room = 180
			lo, hi = r.X+lo*r.W-room, r.X+hi*r.W+room
			copies = copies[:0]
			for k := math.Floor(float64((r.X - hi) / world)); len(copies) < 4; k++ {
				s := float32(k) * world
				if lo+s > r.X+r.W {
					break
				}
				if hi+s >= r.X {
					copies = append(copies, s)
				}
			}
			if len(copies) == 0 {
				copies = []float32{0}
			}
			home = copies[0]
			for _, s := range copies {
				if abs32(s) < abs32(home) {
					home = s
				}
			}
		}
		// Land, as dots: one small square each, on whole pixels (a dot
		// between them blurs to nothing; a path of thousands loses some).
		const d = 2
		q := pt.Scale()
		// The dots are texture, under every word on the map: as far from
		// the ground in every skin, 1.6:1 with routes drawn and 1.25:1
		// without, well under the faintest text's 3:1 and more.
		dot := toContrast(p.ink, ground, 1+float64(grid))
		shift = home
		lx, ly := at(anchorX, anchorY)
		if land {
			landDots(pr, r, pitch, lx, ly, func(x, y float32) {
				x, y = round((x-d/2)*q)/q, round((y-d/2)*q)/q
				pt.Fill(ui.Rect{X: x, Y: y, W: d, H: d}, dot, d/2)
			})
			if !small {
				mapSurface(pt, r, p, still)
			}
			return
		}
		// The arcs' width and alpha, eased here so that easing them paints
		// again rather than building the window.
		easing := false
		for i := range ds {
			ds[i].wv, ds[i].av = ds[i].w.at(pt), ds[i].a.at(pt)
			easing = easing || ds[i].w.moving(pt) || ds[i].a.moving(pt)
		}
		if easing {
			pt.AnimationFrame()
		}
		if turnsTrace != nil {
			turnsTrace(copies)
		}
		for _, turn := range copies {
			shift = turn
			ox, oy := at(yx, yy)
			curve := func(d drawn) (float32, float32, float32, float32, float32, float32) {
				tx, ty := at(d.x, d.y)
				mx, my := (ox+tx)/2, (oy+ty)/2
				dx, dy := tx-ox, ty-oy
				l := float32(math.Hypot(float64(dx), float64(dy)))
				return ox, oy, mx - dy*.22, my - l*.28, tx, ty
			}
			for _, d := range ds {
				if d.av < .01 || d.draw < .01 {
					continue
				}
				x0, y0, cx, cy, x1, y1 := curve(d)
				var path ui.Path
				path.MoveTo(x0, y0).QuadTo(cx, cy, x1, y1).Cap(ui.RoundCap)
				if d.draw < 1 {
					path.Trim(0, d.draw)
				}
				w := max(d.wv, .5)
				if !d.known {
					path.Dash(0, 3, 5)
					pt.StrokePath(&path, w, d.col.Alpha(d.av))
					continue
				}
				// Fainter where it leaves you, full at the exit.
				ang := float32(math.Atan2(float64(x1-x0), float64(y0-y1)) * 180 / math.Pi)
				pt.StrokePathGradient(&path, w, ui.LinearGradient{From: d.col.Alpha(d.av * .3), To: d.col.Alpha(d.av * .8), Angle: ang})
				if d.av < .5 || !flowing || d.draw < .99 {
					continue
				}
				// Comets: data on the move, two to an arc, a little quicker in
				// the middle of the way than at its ends.
				comets = true
				along, length := alongQuad(x0, y0, cx, cy, x1, y1)
				cw := max(w*.9, 2)
				for k := 0; k < 2; k++ {
					t := frac(phase + d.off + float32(k)/2)
					s := t - .55*float32(math.Sin(2*math.Pi*float64(t)))/(2*math.Pi)
					fade := min(1, s/.08, (1-s)/.1)
					// The trail, in pieces that fade towards its tail.
					const pieces = 6
					trail := min(.2, 64/max(length, 1))
					for j := 0; j < pieces; j++ {
						f0 := s - trail*float32(pieces-j)/pieces
						f1 := s - trail*float32(pieces-j-1)/pieces
						if f1 <= 0 {
							continue
						}
						var seg ui.Path
						seg.MoveTo(x0, y0).QuadTo(cx, cy, x1, y1).Trim(max(f0, 0), f1)
						q := float32(j+1) / pieces
						pt.StrokePath(&seg, cw*(.45+.55*q), d.col.Alpha(fade*q*q))
					}
					hx, hy := along(s)
					var glow, core, glint ui.Path
					hr := cw/2 + 1.2
					pt.FillPath(glow.Circle(hx, hy, hr+3), d.col.Alpha(.18*fade))
					pt.FillPath(core.Circle(hx, hy, hr), d.col.Alpha(fade))
					pt.FillPath(glint.Circle(hx, hy, max(hr*.45, .9)), style.RGBA(255, 255, 255, .95*fade))
					// It lands: a ripple at the exit, as the next one sets off.
					if t < .3 {
						u := t / .3
						var ring ui.Path
						pt.StrokePath(ring.Circle(x1, y1, 5+11*u), 1.2*(1-u)+.3, d.col.Alpha(.45*(1-u)*(1-u)))
					}
				}
			}
			// The places, a mark each. Exits that end on one spot share it and
			// its name: one known only by its country is drawn at its main
			// city (美国 at 洛杉矶), and those not located yet wait together.
			var marks []*mapMark
			seen := map[string]bool{}
			for _, d := range ds {
				if d.av < .05 || seen[d.label] {
					continue
				}
				seen[d.label] = true
				tx, ty := at(d.x, d.y)
				if i := slices.IndexFunc(marks, func(m *mapMark) bool {
					return m.known == d.known && abs32(m.x-tx) < 4 && abs32(m.y-ty) < 4
				}); i >= 0 {
					marks[i].label += " · " + d.label
					marks[i].head = marks[i].head || d.head
					continue
				}
				marks = append(marks, &mapMark{x: tx, y: ty, label: d.label, known: d.known, head: d.head})
			}
			// Each name goes beside its mark, on the first side of right, left,
			// below and above where it stays on the map and off the other marks
			// and names, you, the caption and the legend, or else where it
			// covers least; the exit in use first.
			col := p.ink
			if !on {
				col = p.faint
			}
			youName := plate(ui.Span{Text: p.cap(i18n.T("你", "You")), Style: style.Of(style.Font(p.labelFace()), style.FontSize(13), style.FontWeight(700), style.TextColor(col))})
			yw, yh := pt.MeasureText(0, youName)
			youDot, youBox := ui.Rect{X: ox - 8, Y: oy - 8, W: 16, H: 16}, ui.Rect{X: ox + 9, Y: oy - 22, W: yw, H: yh}
			if strip {
				youBox = ui.Rect{} // placed with the names, below
			}
			taken := append(slices.Clone(keepOff), youDot, youBox)
			for _, m := range marks {
				taken = append(taken, m.box(p))
			}
			slices.SortStableFunc(marks, func(a, b *mapMark) int {
				switch {
				case a.head == b.head:
					return 0
				case a.head:
					return -1
				}
				return 1
			})
			onMap := ui.Rect{X: r.X + 6, Y: r.Y, W: r.W - 12, H: r.H}
			if strip {
				onMap = ui.Rect{X: r.X + 6, Y: r.Y + 4, W: r.W - 12, H: r.H - 8}
			}
			// pick is the first of sides clear of the map's edge and what is
			// taken, or else the one that covers least, and what it covers.
			pick := func(sides []ui.Rect) (ui.Rect, float32) {
				best, least := sides[0], float32(-1)
				for _, s := range sides {
					cost := float32(0)
					if s.X < onMap.X || s.Y < onMap.Y || s.X+s.W > onMap.X+onMap.W || s.Y+s.H > onMap.Y+onMap.H {
						cost = 4 * (s.W*s.H - overlap(s, onMap)) // off the map is worse than over something
					}
					for _, o := range taken {
						cost += overlap(s, o)
					}
					if least < 0 || cost < least {
						best, least = s, cost
					}
					if cost < 1 { // clear, but for a hair
						break
					}
				}
				return best, least
			}
			// On the strip 你's name goes after the exit's, before the
			// others': above right of you as on a larger map, or on the
			// first other side that is clear.
			youPlaced := !strip
			placeYou := func() {
				youPlaced = true
				b, cost := pick([]ui.Rect{
					{X: ox + 9, Y: oy - 22, W: yw, H: yh}, {X: ox + 9, Y: oy - yh/2, W: yw, H: yh},
					{X: ox - 9 - yw, Y: oy - yh/2, W: yw, H: yh}, {X: ox - 9 - yw, Y: oy - 22, W: yw, H: yh},
					{X: ox - yw/2, Y: oy + 9, W: yw, H: yh}, {X: ox - yw/2, Y: oy - 9 - yh, W: yw, H: yh},
				})
				if cost < 1 {
					youBox = b
					taken[len(keepOff)+1] = b
				}
			}
			var traced []mapName
			for _, m := range marks {
				if !youPlaced && !m.head {
					placeYou()
				}
				tx, ty := m.x, m.y
				// place puts a name w×h DIPs gap DIPs beside the mark, or below
				// or above it, and says where; on the strip, nowhere (an
				// empty rect) where no side is clear.
				place := func(gap, w, h float32) ui.Rect {
					half := m.box(p).W / 2
					best, cost := pick([]ui.Rect{
						{X: tx + gap, Y: ty - h/2, W: w, H: h}, {X: tx - gap - w, Y: ty - h/2, W: w, H: h},
						{X: tx - w/2, Y: ty + half + 3, W: w, H: h}, {X: tx - w/2, Y: ty - half - 3 - h, W: w, H: h},
					})
					if strip && cost >= 1 {
						return ui.Rect{}
					}
					taken = append(taken, best)
					traced = append(traced, mapName{m.label, m.box(p), best})
					return best
				}
				if !m.known {
					var ring ui.Path
					ring.Circle(tx, ty, 9).Dash(0, 2, 3)
					pt.StrokePath(&ring, 1.5, p.warn)
					if !bare {
						span := plate(ui.Span{Text: m.label, Style: style.Of(style.Font(p.font), style.FontSize(12), style.FontWeight(700), style.TextColor(p.warn))})
						lw, lh := pt.MeasureText(0, span)
						if b := place(14, lw, lh); b.W > 0 {
							pt.RichText(b.X, b.Y, 0, span)
						}
					}
					continue
				}
				if p.marker != "" {
					skinMarker(pt, p, ground, tx, ty, m.label, m.head, bare, place)
					continue
				}
				rad := float32(4)
				if m.head {
					rad = 6
				}
				var dot ui.Path
				pt.FillPath(dot.Circle(tx, ty, rad), p.paper)
				var ring ui.Path
				w := float32(1.5)
				if m.head {
					w = 2.5
				}
				pt.StrokePath(ring.Circle(tx, ty, rad), w, p.ink)
				if !bare || m.head {
					size, weight := float32(11.5), 600
					if m.head {
						size, weight = 13, 700
					}
					span := plate(ui.Span{Text: m.label, Style: style.Of(style.Font(p.font), style.FontSize(size), style.FontWeight(style.Weight(weight)), style.TextColor(p.ink))})
					lw, lh := pt.MeasureText(0, span)
					if b := place(10, lw, lh); b.W > 0 {
						pt.RichText(b.X, b.Y, 0, span)
					}
				}
			}
			if !youPlaced {
				placeYou()
			}
			// You.
			if youTrace != nil && shift == home {
				youTrace(ox, oy, lx, ly)
			}
			if mapTrace != nil && shift == home {
				mapTrace(r, append(traced, mapName{"你", youDot, youBox}))
			}
			var you ui.Path
			if p.marker != "" {
				// A skin with marks of its own has no round dots.
				pt.Fill(ui.Rect{X: ox - 3, Y: oy - 3, W: 6, H: 6}, col, 0)
			} else {
				pt.FillPath(you.Circle(ox, oy, 5), col)
			}
			pulse := float32(math.Mod(float64(now)/60, 14))
			var ring ui.Path
			pt.StrokePath(ring.Circle(ox, oy, 8+pulse), 1, col.Alpha(max(0, .3-pulse/46)))
			if youBox.W > 0 {
				pt.RichText(youBox.X, youBox.Y, 0, youName)
			}
		}
		switch {
		case tvPlain():
		case comets && phone:
			pt.AnimationFrameRate(30) // a phone's battery: smooth enough
		case comets:
			pt.AnimationFrameRate(60)
		case !small:
			pt.AnimationFrameRate(20) // the pulse, a step every 50 ms
		}
	}
	e.Draw(func(pt *ui.Painter, r ui.Rect) { paint(pt, r, true) }).
		DrawOver(func(pt *ui.Painter, r ui.Rect) { paint(pt, r, false) })

	// The stats at the top right.
	var statsH float32
	if !small && box.W >= 420 {
		st := u.mapStats(p).LayoutBounds()
		if statsTrace != nil {
			statsTrace(st)
		}
		if st.W > 0 {
			statsH = st.H
		}
		keepOff = append(keepOff, st)
	}
	if strip {
		// The speed keeps to a corner clear of you, the exits, and the
		// names of you and the exit in use, where they are likely to go.
		near := func(x, y, r float32) ui.Rect { return ui.Rect{X: x*box.W - r, Y: y*box.H - r, W: 2 * r, H: 2 * r} }
		avoid := []ui.Rect{near(yx, yy, 10), {X: yx*box.W + 6, Y: yy*box.H - 24, W: 30, H: 22}}
		for _, d := range ds {
			avoid = append(avoid, near(d.x, d.y, 10))
			if d.head {
				avoid = append(avoid, ui.Rect{X: d.x*box.W + 8, Y: d.y*box.H - 11, W: 14*float32(len([]rune(d.label))) + 8, H: 22})
			}
		}
		keepOff = append(keepOff, u.phoneMapSpeed(p, box.W, box.H, ground, avoid))
	}
	u.home.legendW = 0 // the legend, if drawn, says again
	// The routes' cards, in the expanded map: they come in one after
	// another from the right as it opens, and fade as it shuts.
	since := u.home.shown["map"].since
	leaving := v != "expanded" && !u.home.cardsAt.IsZero() && c.Now().Sub(since) < cardsOut
	if v != "expanded" && !leaving {
		u.home.cardsAt = time.Time{} // gone
	}
	// At a phone's width the cards would cover the map: the groups list
	// on the home says the same, each row leading to its group.
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if (v == "expanded" || leaving) && box.W >= phoneWidth {
		fresh := v == "expanded" && !u.home.cardsAt.Equal(since)
		gone := float32(1)
		if leaving {
			gone = 1 - float32(c.Now().Sub(since))/float32(cardsOut)
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(16 * time.Millisecond)
		} else {
			u.home.cardsAt = since
		}
		// TODO(mygo 1.0): .Top(max(50, 16+statsH+14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .MaxHeight(max(0, box.H-max(50, 16+statsH+14)-18)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		sc := ui.ScrollView().Key("map-routes").Style(style.Position(style.Absolute), style.Right(18), style.Top(max(50, 16+statsH+14)), style.MaxHeight(max(0, box.H-max(50, 16+statsH+14)-18)), style.Width(270), style.Gap(8))
		if leaving {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			sc.Style(ui.LiveOpacity(gone * gone)).IgnoreInput(true).AccessHidden(true)
		}
		sc.Children(func() {
			for i, a := range arcs {
				rid := a.route
				// A long node name ends in … within the card, the delay
				// keeps its line at the right, and the card's tooltip
				// has the whole name.
				// TODO(mygo 1.0): .Radius(p.r(8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(p.sheet.Alpha(.88)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				b := ui.ButtonBase().Key(rid).Style(style.Direction(style.Horizontal), style.Gap(10), style.Padding(8, 10), style.Radius(p.r(8)), style.Background(p.sheet.Alpha(.88)), style.BorderWidth(1), style.BorderColor(p.hair), style.Align(style.Center)).
					Tooltip(a.node.Display).
					OnClick(func() { u.home.x, u.home.sub = "routes", rid })
				in := cardIn
				in.Delay = cardsAfter + time.Duration(i)*cardStagger
				if fresh {
					b.Jump("in", 0)
				}
				q := b.AnimateTo("in", 1, in)
				op := q
				if !a.live {
					op *= .4
				}
				// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				b.Style(ui.LiveOpacity(op)).Translate(18*(1-q), 0)
				var nameEl, delayEl ui.Element
				var traced int
				b.Children(func() {
					swatch(p.routeColor(rid), 8).Style(style.NoShrink(true))
					ui.Column().Style(style.Grow(1), style.Shrink(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
						flagged(p, a.node, 14, func() {
							traced++
							// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							nameEl = ui.Text(a.node.Display).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(p.ink), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
						}).Style(style.MinWidth(0))
						ui.Row().Style(style.Gap(6), style.Align(style.Center), style.MinWidth(0)).Children(func() {
							// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							place := ui.Text(u.route(rid).Name+" · "+placeName(a.node)).Style(style.FontSize(11.5), style.TextColor(p.mute), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
							if net := exitNet(a.node.Where); net != "" {
								place.Tooltip(net)
							}
							locTag(p, a.node.Where.Source)
						})
					})
					if p.timedOut(a.node.Delay, a.node.Tested) {
						traced++
						delayEl = failTag(p, fmtDelay(a.node), 11)
					} else {
						traced++
						// TODO(mygo 1.0): .TextColor(delayColor(p, a.node.Delay, a.node.Tested)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						delayEl = ui.Text(fmtDelay(a.node)).Style(style.FontSize(12), style.FontFeatures("tnum"), style.TextColor(delayColor(p, a.node.Delay, a.node.Tested)), style.NoWrap(true), style.NoShrink(true))
					}
				})
				if cardTrace != nil && traced == 2 {
					cardTrace(rid, nameEl.LayoutBounds(), delayEl.LayoutBounds())
				}
				if !leaving {
					keepOff = append(keepOff, b.LayoutBounds())
				}
			}
		})
	}
	// The legend is the board's: with another cell open, the routes say
	// their colors there themselves.
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if v != "expanded" && !small && on && u.home.x == "" {
		var rows []ui.Rect
		defer func() {
			if legendTrace != nil {
				legendTrace(rows)
			}
			u.home.legendW = 0
			for _, r := range rows {
				u.home.legendW = max(u.home.legendW, r.W)
			}
		}()
		// TODO(mygo 1.0): .MaxHeight(max(0, box.H-14-statsH-16-8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.ScrollView().Key("map-legend").Style(style.Position(style.Absolute), style.Right(20), style.Bottom(14), style.MaxHeight(max(0, box.H-14-statsH-16-8)), style.Gap(3), style.Align(style.End)).Children(func() {
			for _, a := range arcs {
				// TODO(mygo 1.0): .Opacity(map[bool]float32{true: 1, false: .35}[a.live]) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				row := ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Opacity(map[bool]float32{true: 1, false: .35}[a.live])).Children(func() {
					// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(u.route(a.route).Name).Style(style.FontSize(11), style.TextColor(p.ink2))
					// TODO(mygo 1.0): .Radius(p.r(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(p.routeColor(a.route)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Size(14, 2).Style(style.Radius(p.r(1)), style.Background(p.routeColor(a.route)))
				})
				keepOff = append(keepOff, row.LayoutBounds())
				rows = append(rows, row.LayoutBounds())
			}
		})
	}
}

// alongQuad returns where along the quadratic curve (x0, y0) (cx, cy)
// (x1, y1) a fraction of its length is, as Path.Trim measures it, and
// that length.
func alongQuad(x0, y0, cx, cy, x1, y1 float32) (func(f float32) (float32, float32), float32) {
	const n = 48
	var xs, ys, ls [n + 1]float32
	for i := 0; i <= n; i++ {
		t := float32(i) / n
		it := 1 - t
		xs[i] = it*it*x0 + 2*it*t*cx + t*t*x1
		ys[i] = it*it*y0 + 2*it*t*cy + t*t*y1
		if i > 0 {
			ls[i] = ls[i-1] + float32(math.Hypot(float64(xs[i]-xs[i-1]), float64(ys[i]-ys[i-1])))
		}
	}
	return func(f float32) (float32, float32) {
		at := max(0, min(f, 1)) * ls[n]
		i := 1
		for i < n && ls[i] < at {
			i++
		}
		seg := ls[i] - ls[i-1]
		k := float32(0)
		if seg > 0 {
			k = (at - ls[i-1]) / seg
		}
		return xs[i-1] + (xs[i]-xs[i-1])*k, ys[i-1] + (ys[i]-ys[i-1])*k
	}, ls[n]
}

func frac(v float32) float32 { return v - float32(math.Floor(float64(v))) }

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

// skinMarker is an exit on the map in a skin with marks of its own, at
// tx, ty: a box of brackets, or a cross with the exit's name in a frame.
// The exit in use takes the theme color: its box and its name, or the
// block its name stands on. place puts the name, framed, gap DIPs beside
// the mark, or where it is clear.
func skinMarker(pt *ui.Painter, p *pal, ground style.Color, tx, ty float32, label string, head, small bool, place func(gap, w, h float32) ui.Rect) {
	side := float32(12)
	if head {
		side = 16
	}
	cross := p.marker == "cross"
	if cross {
		pt.Fill(ui.Rect{X: tx - 6, Y: ty - .5, W: 12, H: 1}, p.ink2, 0)
		pt.Fill(ui.Rect{X: tx - .5, Y: ty - 6, W: 1, H: 12}, p.ink2, 0)
	} else {
		box := ui.Rect{X: tx - side/2, Y: ty - side/2, W: side, H: side}
		col := p.ink
		if head {
			col = p.accentLine
		}
		pt.Fill(box, p.paper, 0)
		bracketBox(pt, box, col, false)
	}
	if small && !head {
		return
	}
	span := ui.Span{Text: p.cap(label), Style: style.Of(style.Font(p.labelFace()), style.FontSize(11.5), style.FontWeight(600), style.TextColor(p.ink))}
	if head {
		span.Size, span.Weight = 13, 700
	}
	var padX, padY float32
	if cross {
		padX, padY = 6, 2
	}
	lw, lh := pt.MeasureText(0, span)
	frame := place(side/2+6, lw+2*padX, lh+2*padY)
	if frame.W == 0 {
		return // no clear side for it on a phone's strip
	}
	switch {
	case cross && head:
		pt.Fill(frame, p.accent, 0)
		span.Color = p.onAccent
	case cross:
		pt.Fill(frame, p.sheet, 0)
		pt.Border(frame, p.hair, 1, 0)
	case head:
		span.Color = p.accentLine
	}
	if !cross {
		// On a patch of the map's ground, as the round marks' names are.
		pt.Fill(ui.Rect{X: frame.X - 3, Y: frame.Y - 1, W: frame.W + 6, H: frame.H + 2}, ground.Alpha(.86), p.r(3))
	}
	pt.RichText(frame.X+padX, frame.Y+padY, 0, span)
}

// mapMark is a place on the map where one or more exits end: its name,
// theirs joined, whether it is located, and whether the exit in use is
// among them.
type mapMark struct {
	x, y        float32
	label       string
	known, head bool
}

// box is what the mark covers in p: a ring, a dot, a box or a cross.
func (m *mapMark) box(p *pal) ui.Rect {
	half := float32(6)
	switch {
	case !m.known:
		half = 10
	case m.head && p.marker != "cross":
		half = 8
	case p.marker == "":
		half = 5
	}
	return ui.Rect{X: m.x - half, Y: m.y - half, W: 2 * half, H: 2 * half}
}

// overlap is the area a and b share.
func overlap(a, b ui.Rect) float32 {
	return max(0, min(a.X+a.W, b.X+b.W)-max(a.X, b.X)) * max(0, min(a.Y+a.H, b.Y+b.H)-max(a.Y, b.Y))
}

// How the expanded map's cards come and go: each a little after the one
// above it, once the map has room for them, and all at once on the way out.
var cardIn = ui.Animation{Duration: 360 * time.Millisecond, Ease: ui.CubicBezier(.32, .86, .22, 1)}

const (
	cardsAfter  = 120 * time.Millisecond
	cardStagger = 40 * time.Millisecond
	cardsOut    = 140 * time.Millisecond
)

// paintEase is a value of the map eased as it paints, with the map's
// 700 ms curve: an arc's width, which follows its route's share of the
// traffic every second. Eased by AnimateTo, each tick would build the
// whole window again for half a second; eased here, the frames on the way
// only paint the map's routes again. A new target starts its curve from
// where the value is, at the first painting after it was set.
type paintEase struct {
	from, to float32
	at0      time.Time
	next     float32
	pending  bool
}

var mapEase = ui.CubicBezier(.32, .86, .22, 1)

const mapEaseFor = 700 * time.Millisecond

// paintEase returns the eased value under key, going to target.
func (h *homeUI) paintEase(key string, target float32) *paintEase {
	if h.eases == nil {
		h.eases = map[string]*paintEase{}
	}
	pe := h.eases[key]
	if pe == nil {
		pe = &paintEase{from: target, to: target}
		h.eases[key] = pe
		return pe
	}
	goal := pe.to
	if pe.pending {
		goal = pe.next
	}
	if target != goal {
		pe.next, pe.pending = target, true
	}
	return pe
}

func (pe *paintEase) value(now time.Time) float32 {
	t := float32(now.Sub(pe.at0)) / float32(mapEaseFor)
	if t >= 1 || pe.at0.IsZero() {
		return pe.to
	}
	return pe.from + (pe.to-pe.from)*mapEase(max(t, 0))
}

// at is the value as pt paints it.
func (pe *paintEase) at(pt *ui.Painter) float32 {
	now := pt.Now()
	if pe.pending {
		pe.from, pe.to, pe.at0, pe.pending = pe.value(now), pe.next, now, false
		if pt.Preferences().ReduceMotion {
			pe.from = pe.to
		}
	}
	return pe.value(now)
}

// moving reports whether the value is still on its way.
func (pe *paintEase) moving(pt *ui.Painter) bool {
	return pe.pending || !pe.at0.IsZero() && pt.Now().Sub(pe.at0) < mapEaseFor
}
