package skinpack

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"
)

type pt2 struct{ x, y float32 }

// span is one stretch of an along's curve: at gives the point t of the
// way along it, and the direction there in radians.
type span struct {
	length float32
	at     func(t float32) (x, y, angle float32)
}

// curve is an along's curve in the frame being drawn, as spans.
func (d *drawer) curve(v any) []span {
	o, ok := d.res(v).(*Obj)
	if !ok {
		return nil
	}
	if c, ok := d.res(o.Get("catenary")).(*Obj); ok {
		sag := d.length(c.Get("sag"), 1)
		var pts []pt2
		if th, ok := d.res(c.Get("through")).([]any); ok {
			for _, q := range th {
				x, y := d.point(q)
				pts = append(pts, pt2{x, y})
			}
		} else {
			x0, y0 := d.point(c.Get("from"))
			x1, y1 := d.point(c.Get("to"))
			pts = []pt2{{x0, y0}, {x1, y1}}
		}
		var out []span
		for i := 0; i+1 < len(pts); i++ {
			a, b := pts[i], pts[i+1]
			out = append(out, span{
				length: float32(math.Hypot(float64(b.x-a.x), float64(b.y-a.y))),
				at: func(t float32) (float32, float32, float32) {
					x := a.x + (b.x-a.x)*t
					y := a.y + (b.y-a.y)*t + sag*4*t*(1-t)
					dx, dy := b.x-a.x, b.y-a.y+sag*4*(1-2*t)
					return x, y, float32(math.Atan2(float64(dy), float64(dx)))
				},
			})
		}
		return out
	}
	if ds := d.str(o.Get("d")); ds != "" {
		poly := d.p.flattened(ds)
		if len(poly) < 2 {
			return nil
		}
		// In local units, times the frame's unit.
		u := d.unit
		lens := make([]float32, len(poly))
		for i := 1; i < len(poly); i++ {
			lens[i] = lens[i-1] + float32(math.Hypot(float64(poly[i].x-poly[i-1].x), float64(poly[i].y-poly[i-1].y)))
		}
		total := lens[len(lens)-1]
		return []span{{
			length: total * u,
			at: func(t float32) (float32, float32, float32) {
				s := min(max(t, 0), 1) * total
				i := 1
				for i < len(lens)-1 && lens[i] < s {
					i++
				}
				a, b := poly[i-1], poly[i]
				f := float32(0)
				if seg := lens[i] - lens[i-1]; seg > 0 {
					f = (s - lens[i-1]) / seg
				}
				ang := float32(math.Atan2(float64(b.y-a.y), float64(b.x-a.x)))
				return (a.x + (b.x-a.x)*f) * u, (a.y + (b.y-a.y)*f) * u, ang
			},
		}}
	}
	return nil
}

func (p *Pack) flattened(ds string) []pt2 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.curves == nil {
		p.curves = map[string][]pt2{}
	}
	if c, ok := p.curves[ds]; ok {
		return c
	}
	c, _ := flatten(ds)
	p.curves[ds] = c
	return c
}

// flatten turns SVG path data into one polyline: moves after the first
// carry on from where it was. Arcs are refused.
func flatten(ds string) ([]pt2, error) {
	toks, err := pathTokens(ds)
	if err != nil {
		return nil, err
	}
	var out []pt2
	var cx, cy, sx, sy, lcx, lcy float32
	var last byte
	i := 0
	num := func() (float32, error) {
		if i >= len(toks) || toks[i].cmd != 0 {
			return 0, fmt.Errorf("a number is missing after %c", last)
		}
		i++
		return toks[i-1].n, nil
	}
	nums := func(n int) ([]float32, error) {
		v := make([]float32, n)
		for k := range v {
			f, err := num()
			if err != nil {
				return nil, err
			}
			v[k] = f
		}
		return v, nil
	}
	add := func(x, y float32) { out = append(out, pt2{x, y}) }
	cubic := func(x1, y1, x2, y2, x, y float32) {
		for s := 1; s <= 16; s++ {
			t := float32(s) / 16
			mt := 1 - t
			add(mt*mt*mt*cx+3*mt*mt*t*x1+3*mt*t*t*x2+t*t*t*x,
				mt*mt*mt*cy+3*mt*mt*t*y1+3*mt*t*t*y2+t*t*t*y)
		}
	}
	for i < len(toks) {
		cmd := toks[i].cmd
		if cmd == 0 {
			if last == 0 {
				return nil, fmt.Errorf("path data starts with a number, not M")
			}
			cmd = last
			if cmd == 'M' {
				cmd = 'L'
			} else if cmd == 'm' {
				cmd = 'l'
			}
		} else {
			i++
		}
		rel := unicode.IsLower(rune(cmd))
		ox, oy := float32(0), float32(0)
		if rel {
			ox, oy = cx, cy
		}
		switch unicode.ToUpper(rune(cmd)) {
		case 'M':
			v, err := nums(2)
			if err != nil {
				return nil, err
			}
			cx, cy = ox+v[0], oy+v[1]
			sx, sy = cx, cy
			add(cx, cy)
		case 'L':
			v, err := nums(2)
			if err != nil {
				return nil, err
			}
			cx, cy = ox+v[0], oy+v[1]
			add(cx, cy)
		case 'H':
			v, err := nums(1)
			if err != nil {
				return nil, err
			}
			cx = ox + v[0]
			add(cx, cy)
		case 'V':
			v, err := nums(1)
			if err != nil {
				return nil, err
			}
			cy = oy + v[0]
			add(cx, cy)
		case 'C':
			v, err := nums(6)
			if err != nil {
				return nil, err
			}
			cubic(ox+v[0], oy+v[1], ox+v[2], oy+v[3], ox+v[4], oy+v[5])
			lcx, lcy = ox+v[2], oy+v[3]
			cx, cy = ox+v[4], oy+v[5]
		case 'S':
			v, err := nums(4)
			if err != nil {
				return nil, err
			}
			x1, y1 := cx, cy
			if l := unicode.ToUpper(rune(last)); l == 'C' || l == 'S' {
				x1, y1 = 2*cx-lcx, 2*cy-lcy
			}
			cubic(x1, y1, ox+v[0], oy+v[1], ox+v[2], oy+v[3])
			lcx, lcy = ox+v[0], oy+v[1]
			cx, cy = ox+v[2], oy+v[3]
		case 'Q', 'T':
			var qx, qy, x, y float32
			if unicode.ToUpper(rune(cmd)) == 'Q' {
				v, err := nums(4)
				if err != nil {
					return nil, err
				}
				qx, qy, x, y = ox+v[0], oy+v[1], ox+v[2], oy+v[3]
			} else {
				v, err := nums(2)
				if err != nil {
					return nil, err
				}
				qx, qy = cx, cy
				if l := unicode.ToUpper(rune(last)); l == 'Q' || l == 'T' {
					qx, qy = 2*cx-lcx, 2*cy-lcy
				}
				x, y = ox+v[0], oy+v[1]
			}
			cubic(cx+2*(qx-cx)/3, cy+2*(qy-cy)/3, x+2*(qx-x)/3, y+2*(qy-y)/3, x, y)
			lcx, lcy = qx, qy
			cx, cy = x, y
		case 'Z':
			cx, cy = sx, sy
			add(cx, cy)
		case 'A':
			return nil, fmt.Errorf("arcs (A) can't be used in an along's curve; use C or Q")
		default:
			return nil, fmt.Errorf("unknown path command %c", cmd)
		}
		last = cmd
	}
	return out, nil
}

type pathTok struct {
	cmd byte
	n   float32
}

func pathTokens(ds string) ([]pathTok, error) {
	var out []pathTok
	s := ds
	for len(s) > 0 {
		c := s[0]
		switch {
		case c == ' ' || c == ',' || c == '\t' || c == '\n' || c == '\r':
			s = s[1:]
		case strings.IndexByte("MmLlHhVvCcSsQqTtAaZz", c) >= 0:
			out = append(out, pathTok{cmd: c})
			s = s[1:]
		default:
			j := 0
			if j < len(s) && (s[j] == '-' || s[j] == '+') {
				j++
			}
			dot, exp := false, false
			for j < len(s) {
				ch := s[j]
				if ch >= '0' && ch <= '9' {
					j++
				} else if ch == '.' && !dot && !exp {
					dot = true
					j++
				} else if (ch == 'e' || ch == 'E') && !exp && j > 0 {
					exp = true
					j++
					if j < len(s) && (s[j] == '-' || s[j] == '+') {
						j++
					}
				} else {
					break
				}
			}
			if j == 0 {
				return nil, fmt.Errorf("unexpected %q in path data", string(c))
			}
			f, err := strconv.ParseFloat(s[:j], 32)
			if err != nil {
				return nil, fmt.Errorf("bad number %q in path data", s[:j])
			}
			out = append(out, pathTok{n: float32(f)})
			s = s[j:]
		}
	}
	return out, nil
}

// checkPath says what is wrong with SVG path data, if anything.
func checkPath(ds string) error {
	if strings.TrimSpace(ds) == "" {
		return fmt.Errorf("empty path data")
	}
	if _, err := ui.ParsePath(ds); err != nil {
		return err
	}
	return nil
}

// scalePathData is SVG path data with its lengths multiplied by k: an
// arc's flags and turn are kept.
func scalePathData(ds string, k float32) string {
	toks, err := pathTokens(ds)
	if err != nil {
		return ds
	}
	var b strings.Builder
	var cmd byte
	n := 0
	for _, t := range toks {
		if t.cmd != 0 {
			cmd, n = t.cmd, 0
			b.WriteByte(t.cmd)
			continue
		}
		v := t.n
		// An arc's numbers: rx ry turn large sweep x y.
		if cmd == 'A' || cmd == 'a' {
			if i := n % 7; i < 2 || i > 4 {
				v *= k
			}
		} else {
			v *= k
		}
		n++
		b.WriteByte(' ')
		b.WriteString(strconv.FormatFloat(float64(v), 'g', -1, 32))
	}
	return b.String()
}
