import 'dart:math' as math;
import 'dart:typed_data';
import 'dart:ui' as ui;

import 'package:flutter/painting.dart';
import 'package:path_parsing/path_parsing.dart';

import 'images.dart';
import 'pack.dart';
import 'particles.dart';

// The drawing half of docs/skin-format.md: a layer, a symbol or an adorn's
// items, drawn on a Canvas. Packs are read as they are, maps and lists; a
// static layer is drawn once into a picture, so reading them while drawing
// costs little.

/// The family a face of the file is drawn in on iOS; null is the system's
/// own. A face preset names what skins.go defines; a family list takes its
/// first family, as the desktop's faces do on the phone (flutter_skins_test.go).
String? faceFamily(Object? face) {
  if (face is! String || face.isEmpty) return null;
  final preset = switch (face) {
    'sans' => '',
    'mono' => 'Menlo',
    'plex' => 'IBM Plex Mono',
    'jost' => 'Jost',
    'serif' => 'Georgia',
    'din' => 'DIN Alternate',
    'futura' => 'Futura',
    'rounded' => 'Arial Rounded MT Bold',
    'didot' => 'Didot',
    _ => null,
  };
  if (preset != null) return preset.isEmpty ? null : preset;
  for (var f in face.split(',')) {
    f = f.trim().replaceAll('"', '').replaceAll("'", '');
    switch (f) {
      case 'SF Mono' || '':
        continue;
      case 'Raise Sans' || 'sans-serif' || 'system-ui':
        return null;
      case 'serif':
        return 'Georgia';
      case 'monospace':
        return 'Menlo';
      default:
        return f;
    }
  }
  return null;
}

/// Everything a drawing depends on besides its items.
class SkinScene {
  SkinScene({
    required this.pack,
    required this.dark,
    required this.area,
    this.platform = 'mobile',
    this.tabBar = false,
    this.motion = false,
    this.phase = 0,
    this.time = 0,
    this.vars = const {},
    this.self,
    this.seed = 0,
    this.accent,
    this.lang = 'en',
    this.family = faceFamily,
  });

  final SkinPack pack;

  /// The appearance asked for; a single-palette pack draws its own.
  final bool dark;

  /// The rectangle drawings are laid out in, in the canvas's coordinates.
  final Rect area;
  final String platform;
  final bool tabBar, motion;

  /// The twinkle's step and the frames' time in seconds: 0 while still.
  final int phase;
  final double time;

  /// `$radius`, `$w` and `$h` in adorn.
  final Map<String, double> vars;

  /// The control's own shape, in the area's coordinates, for `clip: self`.
  final Path? self;

  /// The seed a drift's lumps come from: the control's.
  final int seed;
  final Color? accent;
  final String lang;
  final String? Function(Object? face) family;

  bool get isDark => pack.isDark(dark);
}

/// Whether a `when` holds in [s].
bool whenHolds(Object? when, SkinScene s) {
  if (when is! Map) return true;
  for (final MapEntry(:key, :value) in when.entries) {
    final ok = switch (key) {
      'dark' => value == s.isDark,
      'minWidth' => s.area.width >= (value as num),
      'platform' => value == s.platform,
      'tabBar' => value == s.tabBar,
      'motion' => value == s.motion,
      _ => true, // a key this engine doesn't know: the checker's business
    };
    if (!ok) return false;
  }
  return true;
}

/// A layer's `k`.
double layerScale(Object? scale, Size area) {
  if (scale is num) return scale.toDouble();
  if (scale is! Map) return 1;
  final ref = (scale['ref'] as num?)?.toDouble() ?? 1;
  final side = switch (scale['by']) {
    'height' => area.height,
    'min' => math.min(area.width, area.height),
    'max' => math.max(area.width, area.height),
    _ => area.width,
  };
  final lo = (scale['min'] as num?)?.toDouble() ?? 0, hi = (scale['max'] as num?)?.toDouble() ?? double.infinity;
  return (side / ref).clamp(lo, hi);
}

final _paths = <String, Path>{};

/// An SVG path's data as a Path, parsed once.
Path svgPath(String d) => _paths.putIfAbsent(d, () {
      final p = Path();
      writeSvgPathDataToPath(d, _PathProxy(p));
      return p;
    });

class _PathProxy extends PathProxy {
  _PathProxy(this.p);
  final Path p;
  @override
  void close() => p.close();
  @override
  void cubicTo(double x1, double y1, double x2, double y2, double x3, double y3) => p.cubicTo(x1, y1, x2, y2, x3, y3);
  @override
  void lineTo(double x, double y) => p.lineTo(x, y);
  @override
  void moveTo(double x, double y) => p.moveTo(x, y);
}

/// The multiplier of a copy's index in `rand`'s hash, and the distance
/// between two fields' slots (docs/skin-format.md leaves both open).
const randStride = 7919, slotStride = 101;

/// Draws a pack's items on [c] in [s].
class SkinDraw {
  SkinDraw(this.s, this.c) : _pal = s.pack.palette(s.dark);

  final SkinScene s;
  final Canvas c;
  final Map<String, Color?> _pal;

  double _k = 1, _u = 1, _alpha = 1;
  int _i = 0, _seed = 0, _depth = 0;

  /// The item being copied by a scatter or along, whose rand fields have
  /// slots; null outside one.
  Map? _root;
  static final _slots = Expando<Map<Object, int>>();

  /// A rand field's slot: its place among the rand fields of the item being
  /// copied, counted from 1, depth first in JSON order; 1 outside a copy.
  int _slotOf(Map r) {
    final root = _root;
    if (root == null) return 1;
    final m = _slots[root] ??= () {
      final m = Map<Object, int>.identity();
      var n = 0;
      void walk(Object? x) {
        if (x is Map) {
          if (x['rand'] is List && !x.containsKey('pick')) m[x] = ++n;
          x.values.forEach(walk);
        } else if (x is List) {
          x.forEach(walk);
        }
      }

      walk(root);
      return m;
    }();
    return m[r] ?? 1;
  }
  final _params = <Map<String, Object?>>[];
  final _symbols = <String>[];

  double get _w => s.area.width;
  double get _h => s.area.height;
  double get _max => math.max(_w, _h);

  /// The area in local units, for what fills it.
  Rect get _localArea => Rect.fromLTWH(0, 0, _w / _u, _h / _u);

  /// Draws [layers] in order: each that holds, in the area.
  void layers(Iterable<Object?> layers) {
    for (final l in layers) {
      if (l is Map) layer(l);
    }
  }

  void layer(Map l) {
    if (!whenHolds(l['when'], s)) return;
    _k = layerScale(l['scale'], s.area.size);
    _u = _k;
    c.save();
    c.translate(s.area.left, s.area.top);
    c.scale(_k);
    items(l['items']);
    c.restore();
  }

  /// Draws adorn's items in the control's box, [s.area].
  void adorn(List<Object?> list) {
    _k = 1;
    _u = 1;
    c.save();
    c.translate(s.area.left, s.area.top);
    items(list);
    c.restore();
  }

  void items(Object? list) {
    if (list is! List) return;
    for (final it in list) {
      if (it is Map) item(it);
    }
  }

  // ------------------------------------------------------------- values

  /// A value with its varying forms resolved for this copy.
  Object? v(Object? r) {
    for (var hops = 0; hops < 16; hops++) {
      if (r is Map) {
        if ((r.containsKey('light') || r.containsKey('dark')) && r.length <= 2) {
          r = r[s.isDark ? 'dark' : 'light'] ?? r['light'] ?? r['dark'];
          continue;
        }
        if (r['pick'] is List) {
          final l = r['pick'] as List;
          if (l.isEmpty) return null;
          r = l[r['rand'] == true ? (hash(_seed + _i * randStride) * l.length).floor() : _i % l.length];
          continue;
        }
        if (r['rand'] is List) {
          final ab = r['rand'] as List;
          final a = (v(ab[0]) as num).toDouble(), b = (v(ab[1]) as num).toDouble();
          return a + (b - a) * hash(_seed + _i * randStride + _slotOf(r) * slotStride);
        }
        if (r['twinkle'] is List) {
          final lh = r['twinkle'] as List;
          final lo = (v(lh[0]) as num).toDouble(), hi = (v(lh[1]) as num).toDouble();
          return lo + (hi - lo) * hash(_i * 17 + s.phase);
        }
        if (r['blink'] is List) {
          // on and off with the twinkle's step: the first value on even steps
          final ab = r['blink'] as List;
          return (v(ab[s.phase.isOdd ? 1 : 0]) as num).toDouble();
        }
        if (r['swing'] is Map) {
          final sw = r['swing'] as Map;
          final deg = _num(sw['deg']), period = _num(sw['period'], 1), ph = _num(sw['phase']);
          return deg * math.sin(2 * math.pi * s.time / period + ph);
        }
        return r;
      }
      if (r is String && r.startsWith(r'$') && !r.contains('@')) {
        if (r.startsWith(r'$param.')) {
          r = _param(r.substring(7));
          continue;
        }
        final x = s.vars[r.substring(1)];
        if (x != null) return x;
      }
      return r;
    }
    return r;
  }

  /// A parameter of the symbol being drawn: a symbol sees only its own.
  Object? _param(String name) => _params.isEmpty ? null : _params.last[name];

  double _num(Object? r, [double or = 0]) {
    final x = v(r);
    if (x is num) return x.toDouble();
    if (x is String) return double.tryParse(x) ?? _expr(x, _w) ?? or;
    return or;
  }

  /// A length or position string in local units; null if it isn't one.
  double? _expr(String str, double dim) {
    final t = str.trim();
    if (t.startsWith('%max') || t.startsWith('%min')) {
      final n = double.tryParse(t.substring(4).trim()) ?? 0;
      return n / 100 * (t.startsWith('%max') ? _max : math.min(_w, _h)) / _u;
    }
    final m = RegExp(r'^(-?[\d.]+)%\s*(?:([+-])\s*([\d.]+))?$').firstMatch(t);
    if (m == null) return double.tryParse(t);
    final pct = double.parse(m[1]!) / 100 * dim / _u;
    if (m[2] == null) return pct;
    final n = double.parse(m[3]!) * _k / _u;
    return m[2] == '+' ? pct + n : pct - n;
  }

  double _len(Object? r, double dim) {
    final x = v(r);
    if (x is num) return x.toDouble();
    if (x is String) return _expr(x, dim) ?? 0;
    return 0;
  }

  double _x(Object? r) => _len(r, _w);
  double _y(Object? r) => _len(r, _h);

  Offset _at(Object? r) => r is List && r.length >= 2 ? Offset(_x(r[0]), _y(r[1])) : Offset.zero;

  /// A color of the file, with the drawing's alpha not yet in it.
  Color? color(Object? r) {
    final x = v(r);
    if (x is String) return _color(x);
    return null;
  }

  Color? _color(String str) {
    var a = 1.0;
    final at = str.lastIndexOf('@');
    if (at > 0) {
      a = double.tryParse(str.substring(at + 1)) ?? 1;
      str = str.substring(0, at);
    }
    Color? col;
    if (str.startsWith('#')) {
      col = hexColor(str);
    } else if (str.startsWith(r'$')) {
      final name = str.substring(1);
      if (name.startsWith('param.')) {
        col = color(_param(name.substring(6)));
      } else if (_pal.containsKey(name)) {
        col = _pal[name];
      } else if (name == 'accent') {
        col = s.accent;
      } else if (s.pack.colors.containsKey(name)) {
        col = color(s.pack.colors[name]);
      }
    }
    if (col == null) return null;
    return a == 1 ? col : withAlpha(col, a);
  }

  Color _lit(Color c) => _alpha >= 1 ? c : c.withValues(alpha: c.a * _alpha);

  /// A fill or stroke: a color or a gradient over [box]; null for none.
  Paint? paintOf(Object? r, Rect box) {
    final x = v(r);
    if (x is Map && (x['linear'] is Map || x['radial'] is Map)) {
      final g = (x['linear'] ?? x['radial']) as Map;
      final colors = <Color>[], stops = <double>[];
      for (final st in (g['stops'] as List? ?? const [])) {
        final c = color((st as List)[0]);
        if (c == null) continue;
        colors.add(_lit(c));
        stops.add(_num(st[1]));
      }
      if (colors.length < 2) return colors.isEmpty ? null : (Paint()..color = colors.first);
      if (x['linear'] is Map) {
        // CSS's angle: 0 is to the top, 90 to the right
        final a = _num(g['angle'], 180) * math.pi / 180;
        final dir = Offset(math.sin(a), -math.cos(a));
        final half = (box.width / 2 * dir.dx).abs() + (box.height / 2 * dir.dy).abs();
        return Paint()..shader = ui.Gradient.linear(box.center - dir * half, box.center + dir * half, colors, stops);
      }
      final ctr = g['center'] is List ? g['center'] as List : const [0.5, 0.5];
      final center = Offset(box.left + box.width * _num(ctr[0]), box.top + box.height * _num(ctr[1]));
      final r = _num(g['r'], 1) * math.min(box.width, box.height) / 2;
      return Paint()..shader = ui.Gradient.radial(center, math.max(r, .01), colors, stops);
    }
    final c = x is String ? _color(x) : null;
    if (c == null) return null;
    return Paint()..color = _lit(c);
  }

  /// One device pixel, in local units.
  double get _hair => 1 / (ui.PlatformDispatcher.instance.implicitView?.devicePixelRatio ?? 3) / _u;

  /// A stroke's width; 0 or less is a hairline, one device pixel.
  double _width(Object? r, double or) {
    if (r == null) return or;
    final w = _len(r, _w);
    return w <= 0 ? _hair : w;
  }

  Paint? _stroke(Map it, Object? r, Rect box, {String widthKey = 'width'}) {
    final p = paintOf(r, box);
    if (p == null) return null;
    return p
      ..style = PaintingStyle.stroke
      ..strokeWidth = _width(it[widthKey], 1)
      ..strokeCap = switch (it['cap']) { 'round' => StrokeCap.round, 'square' => StrokeCap.square, _ => StrokeCap.butt }
      ..strokeJoin = switch (it['join']) { 'round' => StrokeJoin.round, 'bevel' => StrokeJoin.bevel, _ => StrokeJoin.miter };
  }

  // -------------------------------------------------------------- items

  void item(Map it) {
    if (!whenHolds(it['when'], s)) return;
    final kind = it['kind'];
    final savedAlpha = _alpha, savedU = _u, savedK = _k;
    c.save();
    final at = it['at'];
    if (at is List && at.length >= 2) c.translate(_x(at[0]), _y(at[1]));
    final rot = it['rotate'];
    if (rot != null) c.rotate(_num(rot) * math.pi / 180);
    final sc = it['scale'];
    if (sc != null) {
      final unit = kind == 'use' ? (((s.pack.symbols[it['symbol']] as Map?)?['unit'] as num?)?.toDouble() ?? 1) : 1.0;
      final (sx, sy) = _scaleXY(sc, unit);
      c.scale(sx, sy);
      _u *= math.sqrt((sx * sy).abs());
      if (sc is Map && sc['by'] != null) _k *= sx;
    }
    if (it['alpha'] != null) _alpha *= _num(it['alpha'], 1).clamp(0.0, 1.0);
    if (_alpha > 0) _kind(kind, it);
    c.restore();
    _alpha = savedAlpha;
    _u = savedU;
    _k = savedK;
  }

  (double, double) _scaleXY(Object? sc, double unit) {
    final x = v(sc);
    if (x is num) return (x.toDouble(), x.toDouble());
    if (x is List && x.length == 2) return (_num(x[0], 1), _num(x[1], 1));
    if (x is String && (x.trim().startsWith('%max') || x.trim().startsWith('%min'))) {
      final n = double.tryParse(x.trim().substring(4).trim()) ?? 0;
      final f = n / 100 * (x.trim().startsWith('%max') ? _max : math.min(_w, _h)) / unit / _u;
      return (f, f);
    }
    if (x is Map && x['by'] != null) {
      final f = layerScale(x, s.area.size);
      return (f, f);
    }
    return (1, 1);
  }

  void _kind(Object? kind, Map it) {
    switch (kind) {
      case 'rect':
        _rect(it);
      case 'circle':
        final r = _len(it['r'], _w);
        final box = Rect.fromCircle(center: Offset.zero, radius: r);
        final f = paintOf(it['fill'], box);
        if (f != null) c.drawCircle(Offset.zero, r, f);
        final st = _stroke(it, it['stroke'], box);
        if (st != null) c.drawCircle(Offset.zero, r, st);
      case 'path':
        _path(it);
      case 'line':
        // `to` is where `at` is: the item's origin has moved to `at`
        final to = _at(it['to']) - _at(it['at']);
        final p = _stroke(it, it['color'], Rect.fromPoints(Offset.zero, to));
        if (p != null) c.drawLine(Offset.zero, to, p);
      case 'glow':
        final r = _len(it['r'], _w), col = color(it['color']);
        if (col == null || r <= 0) return;
        final lit = _lit(col);
        c.drawCircle(
            Offset.zero,
            r,
            Paint()
              ..shader = ui.Gradient.radial(Offset.zero, r, [lit, lit.withValues(alpha: lit.a * .45), lit.withValues(alpha: 0)], const [0, .4, 1]));
      case 'fill':
        final p = paintOf(it['fill'], _localArea);
        if (p != null) c.drawRect(_localArea, p);
      case 'vignette':
        _vignette(it);
      case 'grid':
        _grid(it);
      case 'lines':
        _lines(it);
      case 'dots':
        _dots(it);
      case 'grain':
        _grain(it);
      case 'image':
        _image(it);
      case 'text':
        _text(it);
      case 'group':
        if (it['clip'] == 'self' && s.self != null) c.clipPath(s.self!);
        items(it['items']);
      case 'use':
        _use(it);
      case 'scatter':
        _scatter(it);
      case 'along':
        _along(it);
      case 'ridge':
        _ridge(it);
      case 'drift':
        _drift(it);
      case 'particles':
        drawParticles(c, this, it, _localArea.size);
    }
  }

  void _rect(Map it) {
    final size = it['size'] is List ? it['size'] as List : const [0, 0];
    final w = _x(size[0]), h = _y(size[1]);
    var box = Rect.fromLTWH(0, 0, w, h);
    if (it['origin'] == 'center') box = box.shift(Offset(-w / 2, -h / 2));
    final rad = _len(it['radius'], _w);
    final rr = RRect.fromRectAndRadius(box, Radius.circular(rad));
    final f = paintOf(it['fill'], box);
    if (f != null) rad > 0 ? c.drawRRect(rr, f) : c.drawRect(box, f);
    final st = _stroke(it, it['stroke'], box);
    if (st != null) c.drawRRect(rr, st);
  }

  void _path(Map it) {
    final d = v(it['d']);
    if (d is! String) return;
    final path = svgPath(d);
    final box = path.getBounds();
    final f = paintOf(it['fill'], box);
    if (f != null) c.drawPath(path, f);
    final st = _stroke(it, it['stroke'], box);
    if (st == null) return;
    final dash = it['dash'];
    if (dash is! List || dash.length < 2) {
      c.drawPath(path, st);
      return;
    }
    final on = _num(dash[0]), off = _num(dash[1]);
    if (on + off <= 0) return c.drawPath(path, st);
    final dots = <double>[];
    for (final m in path.computeMetrics()) {
      for (var d = 0.0; d < m.length; d += on + off) {
        if (on < .01) {
          final t = m.getTangentForOffset(d);
          if (t != null) dots.addAll([t.position.dx, t.position.dy]);
        } else {
          c.drawPath(m.extractPath(d, math.min(d + on, m.length)), st);
        }
      }
    }
    if (dots.isNotEmpty) c.drawRawPoints(ui.PointMode.points, Float32List.fromList(dots), st);
  }

  void _vignette(Map it) {
    final col = color(it['color']);
    if (col == null) return;
    final r = _localArea, from = _num(it['from'], .55);
    final radius = math.sqrt(r.width * r.width + r.height * r.height) / 2;
    final lit = _lit(col);
    // a RadialGradient's radius is a share of the box's shortest side
    final shader = RadialGradient(radius: .5, colors: [lit.withValues(alpha: 0), lit], stops: [from, 1]).createShader(Rect.fromCircle(center: r.center, radius: radius));
    c.save();
    c.clipRect(r);
    c.translate(r.center.dx, r.center.dy);
    c.scale(r.width / (2 * radius) * math.sqrt2, r.height / (2 * radius) * math.sqrt2);
    c.translate(-r.center.dx, -r.center.dy);
    c.drawRect(Rect.fromCircle(center: r.center, radius: radius * 1.5), Paint()..shader = shader);
    c.restore();
  }

  void _grid(Map it) {
    final step = _len(it['step'], _w), w = _width(it['width'], _hair), col = color(it['color']);
    if (step < 1 || col == null) return;
    final major = it['major'] as Map?;
    final every = (major?['every'] as num?)?.toInt() ?? 0;
    final majorCol = major == null ? null : color(major['color']);
    final r = _localArea;
    final minor = Paint()..color = _lit(col);
    final big = majorCol == null ? minor : (Paint()..color = _lit(majorCol));
    var n = 0;
    for (var x = 0.0; x < r.width; x += step, n++) {
      c.drawRect(Rect.fromLTWH(x, 0, w, r.height), every > 0 && n % every == 0 ? big : minor);
    }
    n = 0;
    for (var y = 0.0; y < r.height; y += step, n++) {
      c.drawRect(Rect.fromLTWH(0, y, r.width, w), every > 0 && n % every == 0 ? big : minor);
    }
  }

  void _lines(Map it) {
    final step = _len(it['step'], _w), w = _width(it['width'], _hair), col = color(it['color']);
    if (step < 1 || col == null) return;
    final r = _localArea, diag = math.sqrt(r.width * r.width + r.height * r.height);
    final p = Paint()..color = _lit(col);
    c.save();
    c.clipRect(r);
    c.translate(r.center.dx, r.center.dy);
    c.rotate(_num(it['angle']) * math.pi / 180);
    final half = (it['angle'] == null || _num(it['angle']) == 0) ? r.height / 2 : diag / 2;
    final halfW = (it['angle'] == null || _num(it['angle']) == 0) ? r.width / 2 : diag / 2;
    for (var y = -half; y < half; y += step) {
      c.drawRect(Rect.fromLTWH(-halfW, y, halfW * 2, w), p);
    }
    c.restore();
  }

  /// A halftone screen: rows of dots, every other one set half a step
  /// over; with `center` and `reach`, dots shrink to nothing at that
  /// distance from the center.
  void _dots(Map it) {
    final step = _len(it['step'], _w), rad = _len(it['r'], _w), col = color(it['color']);
    if (step < 1 || col == null) return;
    final r = _localArea;
    final falloff = it['center'] is List;
    final ctr = falloff ? _at(it['center']) : Offset.zero, reach = falloff ? _len(it['reach'], _w) : 0.0;
    if (falloff && reach <= 0) return;
    final angle = _num(it['angle']);
    final turned = angle != 0;
    final diag = math.sqrt(r.width * r.width + r.height * r.height);
    // turned, the grid covers the diagonal around the center
    final x0 = turned ? r.center.dx - diag / 2 : 0.0, y0 = turned ? r.center.dy - diag / 2 : 0.0;
    final x1 = turned ? r.center.dx + diag / 2 : r.width, y1 = turned ? r.center.dy + diag / 2 : r.height;
    final bySize = <double, List<double>>{};
    var gy = 0;
    for (var y = y0; y < y1; y += step, gy++) {
      if (falloff && (y < ctr.dy - reach || y > ctr.dy + reach)) continue;
      for (var x = x0 + (gy.isOdd ? step / 2 : 0); x < x1; x += step) {
        var sz = rad;
        if (falloff) {
          final d = (Offset(x, y) - ctr).distance / reach;
          if (d >= 1) continue;
          sz = rad * (1 - d) * (1 - d);
          if (sz < .3) continue;
          sz = (sz * 4).round() / 4; // a few sizes, each one batch
        }
        bySize.putIfAbsent(sz, () => []).addAll([x, y]);
      }
    }
    c.save();
    c.clipRect(r);
    if (turned) {
      c.translate(r.center.dx, r.center.dy);
      c.rotate(angle * math.pi / 180);
      c.translate(-r.center.dx, -r.center.dy);
    }
    for (final MapEntry(key: sz, value: pts) in bySize.entries) {
      c.drawRawPoints(
          ui.PointMode.points,
          Float32List.fromList(pts),
          Paint()
            ..color = _lit(col)
            ..strokeWidth = sz * 2
            ..strokeCap = StrokeCap.round);
    }
    c.restore();
  }

  void _grain(Map it) {
    // a speck of one or two device pixels per `amount` DIP², as the Go engine
    final col = color(it['color']);
    if (col == null) return;
    final r = _localArea, seed = _num(it['seed']).toInt();
    final n = math.min(40000, (r.width * r.height / math.max(50, _num(it['amount'], 300))).floor());
    final px = _hair;
    final small = <double>[], big = <double>[];
    for (var j = 0; j < n; j++) {
      (hash(seed + j + 7) < .5 ? small : big).addAll([hash(seed + 2 * j) * r.width, hash(seed + 2 * j + 1) * r.height]);
    }
    for (final (pts, w) in [(small, px), (big, 2 * px)]) {
      c.drawRawPoints(
          ui.PointMode.points,
          Float32List.fromList(pts),
          Paint()
            ..color = _lit(col)
            ..strokeWidth = w
            ..strokeCap = StrokeCap.square);
    }
  }

  void _image(Map it) {
    final src = v(it['src']);
    if (src is! String) return;
    final img = SkinImages.instance.get(s.pack, src);
    if (img == null) return;
    final size = it['size'] is List ? it['size'] as List : null;
    final box = size == null ? _localArea : Rect.fromLTWH(0, 0, _x(size[0]), _y(size[1]));
    final anchor = v(it['anchor']);
    final align = anchor is List ? Alignment(_num(anchor[0], .5) * 2 - 1, _num(anchor[1], .5) * 2 - 1) : Alignment.center;
    img.paint(c, box, it['fit'] as String? ?? 'fill', align, _alpha);
  }

  void _text(Map it) {
    final t = v(it['text']);
    final str = t is Map ? (t[s.lang] ?? t['en'] ?? t.values.first) as String : '$t';
    final col = color(it['color']) ?? const Color(0xFF000000);
    final face = v(it['face']);
    final w = (_num(it['weight'], 400) / 100).round().clamp(1, 9);
    final tp = TextPainter(
      text: TextSpan(
        text: str,
        style: TextStyle(
          fontFamily: s.family(face),
          fontSize: _num(it['size'], 14),
          fontStyle: v(it['italic']) == true ? FontStyle.italic : FontStyle.normal,
          fontWeight: FontWeight.values[w - 1],
          color: _lit(col),
        ),
      ),
      textDirection: TextDirection.ltr,
      maxLines: 1,
      ellipsis: '…',
    )..layout(maxWidth: it['maxWidth'] == null ? double.infinity : _len(it['maxWidth'], _w));
    tp.paint(c, Offset.zero);
    tp.dispose();
  }

  void _use(Map it) {
    final name = v(it['symbol']);
    final sym = s.pack.symbols[name];
    if (sym is! Map || _depth >= 4 || _symbols.contains(name)) return;
    final frame = <String, Object?>{};
    final defaults = sym['params'];
    if (defaults is Map) frame.addAll(defaults.cast<String, Object?>());
    final given = it['params'];
    if (given is Map) {
      for (final MapEntry(:key, :value) in given.entries) {
        // a parameter is read where it is given: its picks, rands and
        // $param.s belong to the caller
        frame['$key'] = _resolveParam(value);
      }
    }
    _params.add(frame);
    _symbols.add(name as String);
    _depth++;
    items(sym['items']);
    _depth--;
    _symbols.removeLast();
    _params.removeLast();
  }

  Object? _resolveParam(Object? r) {
    final x = v(r);
    if (x is String && x.startsWith(r'$param.')) {
      // "$param.color@0.3": the caller's color, with its alpha
      final c = color(x);
      return c == null ? null : _hex(c);
    }
    return x;
  }

  static String _hex(Color c) {
    final v = c.toARGB32();
    return '#${(v & 0xFFFFFF).toRadixString(16).padLeft(6, '0')}${(v >> 24).toRadixString(16).padLeft(2, '0')}';
  }

  /// Runs [body], whose copies set the index, with [seed] in force; then
  /// puts back the index and seed of the copy it is in.
  void _copies(int seed, void Function() body) {
    final si = _i, ss = _seed, sr = _root;
    _seed = seed;
    body();
    _i = si;
    _seed = ss;
    _root = sr;
  }

  void _copy(int i, Offset at, double angle, Object? spec) {
    if (spec is! Map) return;
    _i = i;
    _root = spec;
    c.save();
    c.translate(at.dx, at.dy);
    if (angle != 0) c.rotate(angle);
    item(spec);
    c.restore();
  }

  void _scatter(Map it) {
    final n = _num(it['count']).toInt(), seed = _num(it['seed']).toInt();
    final region = it['region'] as Map? ?? const {};
    _copies(seed, () {
      if (region['rect'] is List) {
        final r = region['rect'] as List;
        final x0 = _x(r[0]), y0 = _y(r[1]), x1 = _x(r[2]), y1 = _y(r[3]);
        for (var j = 0; j < n; j++) {
          _copy(j, Offset(x0 + (x1 - x0) * hash(seed + j), y0 + (y1 - y0) * hash(seed + 40 + j)), 0, it['item']);
        }
      } else if (region['polygon'] is List) {
        final poly = [for (final p in region['polygon'] as List) Offset(_num((p as List)[0]), _num(p[1]))];
        if (poly.length < 3) return;
        final path = Path()..addPolygon(poly, true);
        final b = path.getBounds();
        for (var j = 0; j < n; j++) {
          var at = b.center;
          for (var a = 0; a < 32; a++) {
            final p = Offset(b.left + b.width * hash(seed + j + 1000 * a), b.top + b.height * hash(seed + 40 + j + 1000 * a));
            if (path.contains(p)) {
              at = p;
              break;
            }
          }
          _copy(j, at, 0, it['item']);
        }
      }
    });
  }

  void _along(Map it) {
    final curve = it['curve'] as Map? ?? const {};
    final from = _num(it['from'], 0), to = _num(it['to'], 1);
    final orient = v(it['orient']) == true;
    final spans = <(Offset Function(double), Offset Function(double), double)>[];
    final cat = curve['catenary'];
    if (cat is Map) {
      final sag = _len(cat['sag'], _h);
      final pts = cat['through'] is List ? [for (final p in cat['through'] as List) _at(p)] : [_at(cat['from']), _at(cat['to'])];
      for (var j = 0; j + 1 < pts.length; j++) {
        final a = pts[j], b = pts[j + 1];
        Offset at(double t) => Offset.lerp(a, b, t)! + Offset(0, sag * 4 * t * (1 - t));
        Offset dir(double t) => (b - a) + Offset(0, sag * 4 * (1 - 2 * t));
        var len = 0.0;
        for (var q = 0; q < 16; q++) {
          len += (at((q + 1) / 16) - at(q / 16)).distance;
        }
        spans.add((at, dir, len));
      }
    } else if (curve['d'] is String) {
      for (final m in svgPath(curve['d'] as String).computeMetrics()) {
        Offset at(double t) => m.getTangentForOffset(m.length * t)?.position ?? Offset.zero;
        Offset dir(double t) => m.getTangentForOffset(m.length * t)?.vector ?? const Offset(1, 0);
        spans.add((at, dir, m.length));
      }
    }
    final count = it['count'] == null ? null : _num(it['count']).toInt();
    final every = _len(it['every'], _w);
    _copies(_num(it['seed']).toInt(), () {
      var i = 0;
      for (final (at, dir, len) in spans) {
        final ts = <double>[];
        if (count != null) {
          for (var j = 0; j < count; j++) {
            ts.add(count == 1 ? (from + to) / 2 : from + (to - from) * j / (count - 1));
          }
        } else if (every > 0) {
          final n = math.max(1, (len * (to - from) / every).round());
          for (var j = 0; j <= n; j++) {
            ts.add(from + (to - from) * j / n);
          }
        }
        for (final t in ts) {
          _copy(i++, at(t), orient ? dir(t).direction : 0, it['item']);
        }
      }
    });
  }

  void _ridge(Map it) {
    final r = _localArea;
    final edge = it['edge'] as String? ?? 'bottom';
    final along = edge == 'left' || edge == 'right' ? r.height : r.width;
    // (distance along the edge, height off it) → local
    Offset map(double x, double h) => switch (edge) {
          'top' => Offset(x, h),
          'left' => Offset(h, x),
          'right' => Offset(r.width - h, x),
          _ => Offset(x, r.height - h),
        };
    final lift = _num(it['lift']), seed = _num(it['seed']).toInt();
    final p = Path();
    void moveTo(double x, double h) => p.moveTo(map(x, h).dx, map(x, h).dy);
    void lineTo(double x, double h) => p.lineTo(map(x, h).dx, map(x, h).dy);
    void quadTo(double cx, double ch, double x, double h) {
      final c1 = map(cx, ch), e = map(x, h);
      p.quadraticBezierTo(c1.dx, c1.dy, e.dx, e.dy);
    }

    moveTo(0, 0);
    if (it['points'] is List) {
      var px = 0.0, ph = lift;
      lineTo(0, ph);
      for (final pt in it['points'] as List) {
        final x = _num((pt as List)[0]) * along, h = _num(pt[1]) + lift;
        quadTo((px + x) / 2, math.max(ph, h) + 6, x, h);
        px = x;
        ph = h;
      }
      if (px < along) lineTo(along, ph);
    } else {
      final dv = v(it['depth']);
      final d0 = dv is List ? _num(dv[0]) : _num(dv), d1 = dv is List ? _num(dv[1]) : d0;
      final quad = it['ease'] == 'quad';
      double depth(double t) => d0 + (d1 - d0) * (quad ? t * t : t);
      final n = math.max(1, _num(it['bumps'], 8).toInt());
      final rough = it['rough'] is List ? it['rough'] as List : const [0, 0];
      final r0 = _num(rough[0]), r1 = _num(rough[1]);
      lineTo(0, depth(0) + lift);
      for (var j = 1; j <= n; j++) {
        final t = j / n, h = depth(t) + lift + r0 * hash(seed + j);
        quadTo(along * (j - .5) / n, h + r1 * hash(seed + 40 + j), along * t, h);
      }
    }
    lineTo(along, 0);
    p.close();
    final f = paintOf(it['fill'], p.getBounds());
    if (f != null) c.drawPath(p, f);
  }

  /// Snow lying on the control's top edge: capOfSnow's shape (skins.go).
  void _drift(Map it) {
    final e = _localArea;
    if (e.width < 12) return;
    final snow = paintOf(it['fill'], e), shade = paintOf(it['shade'], e);
    final seed = s.seed;
    final rad = math.max(0.0, math.min(s.vars['radius'] ?? 8, math.min(e.height / 2, e.width / 2)));
    double edge(double x) {
      var d = 0.0;
      if (rad - x > 0) {
        d = rad - x;
      } else if (x - (e.width - rad) > 0) {
        d = x - (e.width - rad);
      }
      d = math.min(d, rad);
      return rad - math.sqrt(rad * rad - d * d);
    }

    var x0 = rad * .2, x1 = e.width - rad * .2;
    if (rad < 3) {
      x0 = 1;
      x1 = e.width - 1;
    }
    final deep = math.min(_num(it['depth'], 5), e.width / 14);
    final every = _num(it['lumps'], 22);
    double lump(double x) {
      final k = (x - x0) / every;
      final i = k.floor();
      var f = k - i;
      f = f * f * (3 - 2 * f);
      return .6 + .4 * (hash(seed + i) * (1 - f) + hash(seed + i + 1) * f);
    }

    double thick(double x) {
      final u = (x - x0) / (x1 - x0);
      var end = math.min(u, 1 - u) * (x1 - x0) / math.max(rad * 1.6, 10);
      end = math.min(1, end);
      end = end * end * (3 - 2 * end);
      return deep * lump(x) * (.15 + .85 * end);
    }

    final steps = math.max(8, ((x1 - x0) / 3).floor());
    Path shape(double dy) {
      final p = Path();
      for (var j = 0; j <= steps; j++) {
        final x = x0 + (x1 - x0) * j / steps;
        if (j == 0) p.moveTo(x, edge(x) + dy);
        p.lineTo(x, edge(x) - thick(x) + dy);
      }
      for (var j = steps; j >= 0; j--) {
        final x = x0 + (x1 - x0) * j / steps;
        p.lineTo(x, edge(x) + .8 + dy);
      }
      return p..close();
    }

    if (shade != null) c.drawPath(shape(1.2), shade);
    if (snow != null) c.drawPath(shape(0), snow);
    final ic = it['icicles'];
    final straight = e.width - 2 * rad;
    if (snow == null || ic is! List || straight <= 24) return;
    final lo = _num(ic[0]).toInt(), hi = _num(ic[1]).toInt();
    final n = lo + (hash(seed + 7) * (hi - lo + 1)).floor();
    final drip = Paint()..color = snow.color.withValues(alpha: snow.color.a * .95);
    for (var j = 1; j <= n; j++) {
      final dx = rad + straight * j / (n + 1) + (hash(seed + j) - .5) * 8;
      final dl = 2.5 + hash(seed * 3 + j) * 3.5;
      c.drawPath(
          Path()
            ..moveTo(dx - 2.2, .5)
            ..quadraticBezierTo(dx - 1.4, dl, dx, dl + 1)
            ..quadraticBezierTo(dx + 1.4, dl, dx + 2.2, .5)
            ..close(),
          drip);
    }
  }

  // for particles.dart
  double number(Object? r, [double or = 0]) => _num(r, or);
  Object? value(Object? r) => v(r);
  Color? colorOf(Object? r) {
    final c = color(r);
    return c == null ? null : _lit(c);
  }

  int get depthSeed => _seed;
}
