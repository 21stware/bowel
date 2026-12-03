import 'dart:async';
import 'dart:math' as math;
import 'dart:typed_data' show Float32List;
import 'dart:ui' as ui;

import 'package:flutter/widgets.dart';

import 'skin.dart';

// 圣诞, as the desktop draws it (skins.go, prototype/christmas-festive.html):
// a pine garland of C9 bulbs along the top, with red bows and glass baubles;
// snow on the controls; a snowbank with holly and three presents along the
// bottom; gold snow crystals; candlelight in the dark; falling snow. The map
// gets a decorated tree on its horizon. What moves holds still while the app
// is in the background, when the system asks for less motion and when the
// user turns 皮肤动效 off (SkinMotion).

/// A steady seed from a control's words, for where its snow's drips fall.
int seedOf(String s) => s.codeUnits.fold(7, (a, b) => (a * 31 + b) & 0xFFFFF);

/// Whether a look wears the Christmas decorations.
bool festive(Look l) => l.id == 'christmas';

/// The desktop prototype's hash: a steady number in [0, 1) for each i, so the
/// needles, drips and flakes sit in the same places every time.
double hash(int i) {
  var x = ((i * 2654435761) & 0xFFFFFFFF) ^ 0x9e3779b9;
  x = (x ^ (x >> 15)) & 0xFFFFFFFF;
  x = (x * 2246822519) & 0xFFFFFFFF;
  x = (x ^ (x >> 13)) & 0xFFFFFFFF;
  return (x % 10000) / 10000;
}

Color _snow(bool dark) => dark ? const Color(0xFFEEF4F7) : const Color(0xFFFFFFFF);
Color _snowShade(bool dark) => dark ? const Color(0x598CAFC8) : const Color(0x616E8CA5);

/// How long a C9 bulb keeps its state before the string twinkles again.
const twinkleMs = 900;

/// The skin's decorations move. It holds still with the app in the
/// background, when the system asks for reduced motion, and when the user
/// turned 皮肤动效 off ([still]).
class SkinMotion extends StatefulWidget {
  const SkinMotion({super.key, required this.still, required this.child});

  final bool still;
  final Widget child;

  /// Whether what moves in a skin may move now; false outside a SkinMotion.
  static bool of(BuildContext context) => context.dependOnInheritedWidgetOfExactType<_Moving>()?.moving ?? false;

  @override
  State<SkinMotion> createState() => _SkinMotionState();
}

class _SkinMotionState extends State<SkinMotion> {
  late final AppLifecycleListener _life;
  bool _front = true;

  @override
  void initState() {
    super.initState();
    final now = WidgetsBinding.instance.lifecycleState;
    _front = now == null || now == AppLifecycleState.resumed;
    _life = AppLifecycleListener(onStateChange: (s) {
      final front = s == AppLifecycleState.resumed;
      if (front != _front) setState(() => _front = front);
    });
  }

  @override
  void dispose() {
    _life.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final moving = _front && !widget.still && !MediaQuery.disableAnimationsOf(context);
    return _Moving(moving: moving, child: widget.child);
  }
}

class _Moving extends InheritedWidget {
  const _Moving({required this.moving, required super.child});
  final bool moving;

  @override
  bool updateShouldNotify(_Moving old) => old.moving != moving;
}

/// A clock for decorations: seconds since it started, ticking 20 times a
/// second while [moving], as the desktop's snow does. Stopped, it keeps the
/// time it had, so everything holds where it was.
class SkinClock extends ValueNotifier<double> {
  SkinClock() : super(0);

  Timer? _timer;

  /// The twinkle's step, which changes every [twinkleMs]: what only
  /// twinkles repaints on this, not 20 times a second.
  final step = ValueNotifier<int>(0);

  bool get running => _timer != null;

  set moving(bool on) {
    if (on == running) return;
    if (on) {
      // counted in ticks, so a frame the system skipped is time that stood still
      _timer = Timer.periodic(const Duration(milliseconds: 50), (_) {
        value += .05;
        step.value = (value * 1000 / twinkleMs).floor();
      });
    } else {
      _timer?.cancel();
      _timer = null;
    }
  }

  @override
  void dispose() {
    _timer?.cancel();
    step.dispose();
    super.dispose();
  }
}

// ---------------------------------------------------------------- pieces

/// A cap of snow lying on a top edge from [x] to [x] + [w] at [y], with a
/// drip or two under it. [radius] is the corner's: the cap stays on the flat.
void snowCap(Canvas c, double x, double y, double w, int i, bool dark, {double radius = 8}) {
  final inset = math.max(2.0, radius * .55);
  final x0 = x + inset, x1 = x + w - inset;
  if (x1 - x0 < 8) return;
  final n = math.max(2, ((x1 - x0) / 22).round());
  final pts = <Offset>[
    for (var j = 0; j <= n; j++) Offset(x0 + (x1 - x0) * j / n, y - (1.5 + 4.5 * math.sin(math.pi * j / n) * (.55 + .45 * hash(i * 31 + j)))),
  ];
  final p = Path()
    ..moveTo(x0 - 2, y + 1.5)
    ..lineTo(pts[0].dx, pts[0].dy + 1.5);
  for (var j = 1; j < pts.length; j++) {
    final a = pts[j - 1], b = pts[j];
    p.quadraticBezierTo((a.dx + b.dx) / 2, math.min(a.dy, b.dy) - 2.5, b.dx, b.dy);
  }
  p.lineTo(x1 + 2, y + 1.5);
  // the underside hugs the edge, with drips
  final drips = 1 + (hash(i + 7) * 2).floor();
  for (var j = drips; j >= 1; j--) {
    final dx = x0 + (x1 - x0) * (j / (drips + 1)) + (hash(i + j) - .5) * 8, dl = 2.5 + hash(i * 3 + j) * 4;
    p
      ..lineTo(dx + 3.5, y + 1.5)
      ..quadraticBezierTo(dx + 2, y + dl + 2, dx, y + dl + 1)
      ..quadraticBezierTo(dx - 2, y + dl, dx - 2.5, y + 1.5);
  }
  p
    ..lineTo(x0 - 2, y + 2)
    ..close();
  c.drawPath(p.shift(const Offset(0, 1.2)), Paint()..color = _snowShade(dark));
  c.drawPath(p, Paint()..color = _snow(dark));
}

/// A red bow at (x, y), its knot there; with tails it trails two ribbons.
void bow(Canvas c, double x, double y, double s, {bool tails = false}) {
  c.save();
  c.translate(x, y);
  c.scale(s);
  if (tails) {
    c.drawPath(
        Path()
          ..moveTo(0, 0)
          ..cubicTo(-4, 8, -10, 16, -8, 26)
          ..lineTo(-3, 22)
          ..lineTo(1, 27)
          ..cubicTo(0, 16, 3, 8, 0, 0)
          ..close(),
        Paint()..color = const Color(0xFFB02219));
    c.drawPath(
        Path()
          ..moveTo(0, 0)
          ..cubicTo(5, 8, 12, 15, 12, 25)
          ..lineTo(7, 22)
          ..lineTo(4, 27)
          ..cubicTo(3, 16, 2, 8, 0, 0)
          ..close(),
        Paint()..color = const Color(0xFFC8302A));
  }
  final loop = Paint()..color = const Color(0xFFD4332B);
  c.drawPath(
      Path()
        ..moveTo(0, 0)
        ..cubicTo(-14, -12, -20, 2, -14, 6)
        ..cubicTo(-9, 9, -4, 4, 0, 0)
        ..close(),
      loop);
  c.drawPath(
      Path()
        ..moveTo(0, 0)
        ..cubicTo(14, -12, 20, 2, 14, 6)
        ..cubicTo(9, 9, 4, 4, 0, 0)
        ..close(),
      loop);
  c.drawPath(
      Path()
        ..moveTo(-3, -1)
        ..cubicTo(-9, -6, -13, -1, -11, 2),
      Paint()
        ..style = PaintingStyle.stroke
        ..strokeWidth = 1
        ..color = const Color(0xB3FF8A7A));
  c.drawCircle(Offset.zero, 3.4, Paint()..color = const Color(0xFFA8221D));
  c.restore();
}

Color _shade(Color c, double k) {
  double f(double v) => (k < 0 ? v * (1 + k) : v + (1 - v) * k).clamp(0.0, 1.0);
  return Color.from(alpha: c.a, red: f(c.r), green: f(c.g), blue: f(c.b));
}

/// A glass bauble hung from (x, y0) on a thread [len] long, turned by [angle].
void bauble(Canvas c, double x, double y0, double len, double r, Color col, double angle, bool dark) {
  c.save();
  c.translate(x, y0);
  c.rotate(angle);
  final cy = len + r + 3;
  c.drawLine(Offset.zero, Offset(0, len), Paint()
    ..color = dark ? const Color(0xFFC9A54E) : const Color(0xFFA8862E)
    ..strokeWidth = 1);
  if (dark) {
    c.drawCircle(Offset(0, cy), r * 2.4, Paint()..shader = RadialGradient(colors: [col.withValues(alpha: .35), col.withValues(alpha: 0)]).createShader(Rect.fromCircle(center: Offset(0, cy), radius: r * 2.4)));
  }
  c.drawRRect(RRect.fromRectAndRadius(Rect.fromLTWH(-r * .32, len, r * .64, 4.5), const Radius.circular(1)), Paint()..color = const Color(0xFFD6B25A));
  final ball = Rect.fromCircle(center: Offset(0, cy), radius: r);
  c.drawCircle(
      Offset(0, cy),
      r,
      Paint()
        ..shader = RadialGradient(
          center: const Alignment(-.3, -.4),
          radius: .8,
          colors: [const Color(0xD9FFFFFF), col, _shade(col, -.45)],
          stops: const [0, .18, 1],
        ).createShader(ball));
  c.drawPath(
      Path()
        ..moveTo(-r * .92, cy + 2)
        ..quadraticBezierTo(0, cy + r * .45, r * .92, cy + 2),
      Paint()
        ..style = PaintingStyle.stroke
        ..strokeWidth = 1.3
        ..color = const Color(0xCCF4D27A));
  c.drawPath(
      Path()
        ..moveTo(-r * .25, len + 2)
        ..relativeQuadraticBezierTo(r * .25, -4, r * .5, 0)
        ..close(),
      Paint()..color = _snow(dark));
  c.restore();
}

/// A sprig of holly, three leaves and three berries, at (x, y).
void holly(Canvas c, double x, double y, double s, bool dark) {
  c.save();
  c.translate(x, y);
  c.rotate(-18 * math.pi / 180);
  c.scale(s);
  final leaf = Path()
    ..moveTo(0, 0)
    ..cubicTo(-8, -6, -10, -16, -6, -22)
    ..cubicTo(-12, -24, -12, -32, -6, -36)
    ..cubicTo(-12, -40, -10, -50, -2, -54)
    ..cubicTo(2, -46, 10, -46, 12, -40)
    ..cubicTo(8, -36, 10, -28, 14, -26)
    ..cubicTo(10, -20, 8, -10, 0, 0)
    ..close();
  for (final (deg, col) in [
    (-40.0, dark ? const Color(0xFF2F7A4C) : const Color(0xFF24603F)),
    (25.0, dark ? const Color(0xFF3C8F5C) : const Color(0xFF2E7350)),
    (-5.0, dark ? const Color(0xFF2A6B44) : const Color(0xFF1F5538)),
  ]) {
    c.save();
    c.rotate(deg * math.pi / 180);
    c.drawPath(leaf, Paint()..color = col);
    c.restore();
  }
  for (final (cx, cy, r) in [(-4.0, 2.0, 7.0), (6.0, 6.0, 6.0), (-10.0, 9.0, 5.5)]) {
    c.drawCircle(Offset(cx, cy), r, Paint()..color = const Color(0xFFD42C25));
    c.drawCircle(Offset(cx - r * .35, cy - r * .35), r * .3, Paint()..color = const Color(0x8CFFFFFF));
  }
  c.restore();
}

/// A present [w] by [h] with its top left at (x, y), a ribbon and bow on it
/// and snow on the lid.
void gift(Canvas c, double x, double y, double w, double h, Color box, Color ribbon, bool dark) {
  c.drawRRect(RRect.fromRectAndRadius(Rect.fromLTWH(x, y, w, h), const Radius.circular(2)), Paint()..color = box);
  c.drawRRect(RRect.fromRectAndRadius(Rect.fromLTWH(x + w * .62, y, w * .38, h), const Radius.circular(2)), Paint()..color = const Color(0x24000000));
  final k = w / 26, lid = 6 * k, o = 2 * k;
  c.drawRRect(RRect.fromRectAndRadius(Rect.fromLTWH(x - o, y - lid * .7, w + 2 * o, lid), const Radius.circular(1.5)), Paint()..color = _shade(box, .08));
  c.drawRect(Rect.fromLTWH(x + w / 2 - 2.5 * k, y - lid * .7, 5 * k, h + lid * .7), Paint()..color = ribbon);
  final bx = x + w / 2, by = y - lid * .7;
  c.drawPath(
      Path()
        ..moveTo(bx, by)
        ..cubicTo(bx - 12 * k, by - 11 * k, bx - 14 * k, by + 2 * k, bx, by)
        ..close()
        ..moveTo(bx, by)
        ..cubicTo(bx + 12 * k, by - 11 * k, bx + 14 * k, by + 2 * k, bx, by)
        ..close(),
      Paint()..color = ribbon);
  c.drawCircle(Offset(bx, by), 2 * k, Paint()..color = _shade(ribbon, -.25));
  c.drawPath(
      Path()
        ..moveTo(x - o, by)
        ..relativeQuadraticBezierTo(w * .25, -3 * k, w * .5, -k)
        ..relativeQuadraticBezierTo(w * .3, -3 * k, w * .5 + 2 * o, k)
        ..close(),
      Paint()..color = _snow(dark).withValues(alpha: .95));
}

/// A six-armed snow crystal.
void crystal(Canvas c, Offset at, double r, Color col, double sw) {
  final p = Paint()
    ..style = PaintingStyle.stroke
    ..strokeWidth = sw
    ..strokeCap = StrokeCap.round
    ..color = col;
  c.save();
  c.translate(at.dx, at.dy);
  for (var k = 0; k < 6; k++) {
    c.drawLine(Offset.zero, Offset(0, -r), p);
    for (final (a, len) in [(.38, .26), (.62, .22), (.84, .13)]) {
      c.drawPath(
          Path()
            ..moveTo(-r * len, -r * a - r * len * .8)
            ..lineTo(0, -r * a)
            ..lineTo(r * len, -r * a - r * len * .8),
          p);
    }
    c.rotate(math.pi / 3);
  }
  c.drawCircle(Offset.zero, r * .1, Paint()..color = col);
  c.restore();
}

/// A five-pointed star, the tree's.
Path _star5(Offset at, double outer, double inner) {
  final p = Path();
  for (var k = 0; k < 10; k++) {
    final a = -math.pi / 2 + k * math.pi / 5, rr = k.isOdd ? inner : outer;
    final o = at + Offset(math.cos(a) * rr, math.sin(a) * rr);
    k == 0 ? p.moveTo(o.dx, o.dy) : p.lineTo(o.dx, o.dy);
  }
  return p..close();
}

/// A four-pointed twinkle of a star in the night sky.
Path _sparkle(Offset at, double s) => Path()
  ..moveTo(at.dx, at.dy - s * 2)
  ..lineTo(at.dx + s * .35, at.dy - s * .35)
  ..lineTo(at.dx + s * 2, at.dy)
  ..lineTo(at.dx + s * .35, at.dy + s * .35)
  ..lineTo(at.dx, at.dy + s * 2)
  ..lineTo(at.dx - s * .35, at.dy + s * .35)
  ..lineTo(at.dx - s * 2, at.dy)
  ..lineTo(at.dx - s * .35, at.dy - s * .35)
  ..close();

/// Whether light [k] of a string is lit in the given 900 ms step: most are,
/// a few dim, and which changes each step.
bool _lit(int k, int step) => hash(k * 13 + step * 7 + 1) > .3;

// ---------------------------------------------------------------- garland

class _Bulb {
  _Bulb(this.at, this.hang, this.color, this.k);
  final Offset at, hang;
  final Color color;
  final int k;
}

/// The garland along the top of the window, from its geometry. It hangs
/// from the status bar's lower edge across the right of the window, as the
/// desktop's across the middle: a page's title and the status pill are on
/// the left, under nothing.
class _Garland {
  _Garland(double w, this.y0, this.dark) {
    xs = [w * .4, w * .6, w * .8, w + 6];
    const sag = 9.0, per = 5;
    Offset at(int i, double t) => Offset(xs[i] + (xs[i + 1] - xs[i]) * t, y0 + sag * 4 * t * (1 - t));
    var k = 0;
    for (var i = 0; i + 1 < xs.length; i++) {
      final steps = ((xs[i + 1] - xs[i]) / 3.6).round();
      for (var j = 0; j <= steps; j++) {
        final p = at(i, j / steps);
        for (var m = 0; m < 4; m++) {
          final a = hash(i * 400 + j * 3 + m) * math.pi * 2, l = 5.5 + hash(j + m * 9) * 4.4;
          needles.add((p, p + Offset(math.cos(a) * l, math.sin(a) * l * .7), m));
        }
      }
      for (var j = 1; j < 10; j++) {
        final p = at(i, j / 10);
        lumps.add(Rect.fromCenter(center: Offset(p.dx + (hash(j + i * 7) - .5) * 6, p.dy - 3.6), width: 2 * (4 + hash(j + i) * 5), height: 4.4));
      }
      for (var j = 1; j < per; j++) {
        final p = at(i, j / per);
        bulbs.add(_Bulb(p, p + const Offset(0, 5), _colors[k % _colors.length], k));
        k++;
      }
    }
    // the baubles hang at the joins, under the bows, and in a swag's middle
    baubles = [
      (Offset(xs[1], y0 + 4), 6.0, 6.0, const Color(0xFFD8322B)),
      (Offset(xs[2], y0 + 4), 11.0, 5.5, dark ? const Color(0xFFE2B13C) : const Color(0xFFC99A2A)),
      (Offset(xs[0] + 5, y0 + 3), 3.0, 4.5, const Color(0xFF2F8F5B)),
      (at(2, .5) + const Offset(0, 3), 3.0, 5.0, const Color(0xFF3D7FD6)),
    ];
  }

  static const _colors = [Color(0xFFFF4A3D), Color(0xFFFFC94A), Color(0xFF4FD08B), Color(0xFF5AA9FF), Color(0xFFFFF1D0), Color(0xFFFF7AD1)];
  final bool dark;
  final double y0;
  late final List<double> xs;
  final needles = <(Offset, Offset, int)>[];
  final lumps = <Rect>[];
  final bulbs = <_Bulb>[];
  late final List<(Offset, double, double, Color)> baubles;

  /// The boughs, snow and sockets: what never moves.
  void paintStill(Canvas c) {
    final greens = dark ? const [Color(0xFF1F4A35), Color(0xFF2C6247), Color(0xFF173A2A), Color(0xFF24563D)] : const [Color(0xFF2F6B4C), Color(0xFF3F7F5B), Color(0xFF24553C), Color(0xFF356E50)];
    final pens = [
      for (final g in greens)
        Paint()
          ..color = g
          ..strokeWidth = 1.8
          ..strokeCap = StrokeCap.round,
    ];
    for (final (a, b, m) in needles) {
      c.drawLine(a, b, pens[m % 4]);
    }
    final snow = Paint()..color = _snow(dark).withValues(alpha: .92);
    for (final r in lumps) {
      c.drawOval(r, snow);
    }
    final wire = Paint()
      ..color = const Color(0xFF5F5435)
      ..strokeWidth = 1;
    final socket = Paint()..color = const Color(0xFF8A7A50);
    for (final b in bulbs) {
      c.drawLine(b.at + const Offset(0, 1), b.hang, wire);
      c.drawRRect(RRect.fromRectAndRadius(Rect.fromLTWH(b.hang.dx - 1.8, b.hang.dy - 1, 3.6, 3), const Radius.circular(1)), socket);
    }
  }

  /// The bulbs, lit or dim for this [step] of the twinkle, and the baubles
  /// swaying at time [t].
  void paintMoving(Canvas c, int step, double t) {
    const r = 3.4;
    for (final b in bulbs) {
      final x = b.hang.dx, y = b.hang.dy, lit = _lit(b.k, step);
      if (lit) {
        final glow = Offset(x, y + r * 1.3), a = dark ? .75 : .34;
        c.drawCircle(
            glow,
            r * 4.5,
            Paint()
              ..shader = RadialGradient(
                colors: [b.color.withValues(alpha: a), b.color.withValues(alpha: a * (dark ? .35 : .3)), b.color.withValues(alpha: 0)],
                stops: const [0, .45, 1],
              ).createShader(Rect.fromCircle(center: glow, radius: r * 4.5)));
      }
      final drop = Path()
        ..moveTo(x - r * .5, y + r * .3)
        ..cubicTo(x - r * 1.05, y + r * 1.2, x - r * .9, y + r * 2.4, x, y + r * 2.7)
        ..cubicTo(x + r * .9, y + r * 2.4, x + r * 1.05, y + r * 1.2, x + r * .5, y + r * .3)
        ..close();
      c.drawPath(drop, Paint()..color = lit ? b.color : Color.lerp(b.color, dark ? const Color(0xFF0A1C14) : const Color(0xFF6B5A40), .55)!);
      if (lit) c.drawOval(Rect.fromCenter(center: Offset(x - r * .32, y + r * 1.3), width: r * .36, height: r), Paint()..color = const Color(0xA6FFFFFF));
    }
    for (final (i, (at, len, r, col)) in baubles.indexed) {
      final swing = 3 * math.pi / 180 * math.sin(2 * math.pi * t / 4.5 - i * 1.3 * 2 * math.pi / 4.5);
      bauble(c, at.dx, at.dy, len, r, col, swing, dark);
    }
    // the bows where it's hung, over the baubles' threads
    for (final (i, x) in xs.take(3).indexed) {
      bow(c, x, y0 + 2, i == 0 ? .6 : .72, tails: i > 0);
    }
  }
}

// ---------------------------------------------------------------- the bank

/// A snowbank along a bottom edge at [y] from 0 to [w], deeper at the right,
/// with holly and three presents in its right end. [lift] is how far it may
/// rise above that edge at its deepest.
void snowbank(Canvas c, double w, double y, bool dark, {double sink = 6}) {
  const depthL = 3.0, depthR = 9.0;
  void layer(double lift, Color col) {
    final p = Path()
      ..moveTo(0, y + sink)
      ..lineTo(0, y - depthL - lift);
    const n = 12;
    for (var j = 1; j <= n; j++) {
      final t = j / n, base = depthL + (depthR - depthL) * t * t;
      final x = w * t, yy = y - base - lift - 4 * hash(300 + j);
      final px = w * (j - .5) / n;
      p.quadraticBezierTo(px, yy - 6 * hash(340 + j), x, yy);
    }
    p
      ..lineTo(w, y + sink)
      ..close();
    c.drawPath(p, Paint()..color = col);
  }

  layer(3, _snowShade(dark));
  layer(0, _snow(dark));
  // presents half sunk in the drift at its right end, holly beside them: small,
  // so they keep to the margin over the bar and off what's above it
  final gx = w - 76, gy = y + 4;
  gift(c, gx + 15, gy - 14, 17, 14, const Color(0xFFC4261F), const Color(0xFFF4C95D), dark);
  gift(c, gx + 35, gy - 10, 13, 10, dark ? const Color(0xFF1F6B43) : const Color(0xFF24704A), const Color(0xFFE8473C), dark);
  gift(c, gx + 2, gy - 8, 11, 8, dark ? const Color(0xFFE9E1CF) : const Color(0xFFFFFFFF), const Color(0xFFC4261F), dark);
  holly(c, w - 12, y + 3, .34, dark);
  // a drift over the presents' feet
  c.drawOval(Rect.fromCenter(center: Offset(gx + 26, gy), width: 64, height: 6), Paint()..color = _snow(dark));
  final spark = Paint()..color = dark ? const Color(0xFFFFFFFF) : const Color(0xFF9FC0D8);
  for (var i = 0; i < 18; i++) {
    final x = hash(i + 500) * w, t = x / w;
    c.drawCircle(Offset(x, y - (depthL + (depthR - depthL) * t * t) * (.25 + .5 * hash(i + 600))), .7 + hash(i + 700) * .8, spark);
  }
}

// ---------------------------------------------------------------- the deco

/// The Christmas overlay: the garland under the status bar, glows and
/// crystals, the snowbank when Flutter draws no bar of its own to lie on
/// ([bank]), and falling snow over all of it.
class ChristmasDeco extends StatefulWidget {
  const ChristmasDeco({super.key, required this.look, required this.top, required this.bank, required this.bottom});

  final Look look;

  /// Where the window's content starts, under the status bar.
  final double top;

  /// Whether the snowbank lies along the bottom, [bottom] up from it.
  final bool bank;
  final double bottom;

  @override
  State<ChristmasDeco> createState() => _ChristmasDecoState();
}

class _ChristmasDecoState extends State<ChristmasDeco> {
  final _clock = SkinClock();

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _clock.moving = SkinMotion.of(context);
  }

  @override
  void dispose() {
    _clock.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final l = widget.look;
    return Stack(fit: StackFit.expand, children: [
      RepaintBoundary(child: CustomPaint(painter: _StillPainter(l, widget.top, widget.bank, widget.bottom))),
      RepaintBoundary(child: CustomPaint(painter: _MovingPainter(l, widget.top, _clock))),
    ]);
  }
}

class _StillPainter extends CustomPainter {
  _StillPainter(this.look, this.top, this.bank, this.bottom);
  final Look look;
  final double top, bottom;
  final bool bank;

  void _glow(Canvas c, Size s, Offset at, double radius, Color col, double a) {
    final rect = Rect.fromCircle(center: at, radius: radius);
    c.drawRect(Offset.zero & s, Paint()..shader = RadialGradient(colors: [col.withValues(alpha: a), col.withValues(alpha: a * .35), col.withValues(alpha: 0)], stops: const [0, .45, 1]).createShader(rect));
  }

  @override
  void paint(Canvas c, Size size) {
    final w = size.width, h = size.height, dark = look.isDark;
    // The overlay lies over the content, so its light is half the desktop's.
    if (dark) {
      _glow(c, size, Offset(w * .05, h * .95), w * 1.1, const Color(0xFFFF9A3C), .1);
      _glow(c, size, Offset(w * .5, top), w * .6, const Color(0xFFFFC45A), .07);
      _glow(c, size, Offset(w, h), w * .9, const Color(0xFF2F8A5A), .08);
    } else {
      _glow(c, size, Offset(w * .5, top), w * .75, const Color(0xFFFFD88A), .16);
      _glow(c, size, Offset(0, h * .97), w * .9, const Color(0xFFE8746A), .06);
      _glow(c, size, Offset(w, h), w * .8, const Color(0xFF7FB38F), .08);
    }
    final cc = dark ? const Color(0xFFF6E2A8).withValues(alpha: .06) : const Color(0xFFC9A24A).withValues(alpha: .12);
    crystal(c, Offset(w * .86, h * .46), 34, cc, 1.2);
    crystal(c, Offset(w * .06, h * .66), 26, cc, 1.1);
    crystal(c, Offset(w * .42, h * .84), 44, cc, 1.3);
    _Garland(w, top - 6, dark).paintStill(c);
    if (bank) snowbank(c, w, h - bottom, dark);
  }

  @override
  bool shouldRepaint(_StillPainter old) => !identical(old.look, look) || old.top != top || old.bank != bank || old.bottom != bottom;
}

class _MovingPainter extends CustomPainter {
  _MovingPainter(this.look, this.top, this.clock) : super(repaint: clock);
  final Look look;
  final double top;
  final SkinClock clock;
  _Garland? _g;
  Size? _gSize;

  @override
  void paint(Canvas c, Size size) {
    final t = clock.value, dark = look.isDark;
    if (_gSize != size) {
      _g = _Garland(size.width, top - 6, dark);
      _gSize = size;
    }
    _g!.paintMoving(c, (t * 1000 / twinkleMs).floor(), t);
    snowfall(c, size, t, dark);
  }

  @override
  bool shouldRepaint(_MovingPainter old) => !identical(old.look, look) || old.top != top || !identical(old.clock, clock);
}

/// Snow falling over [size] at time [t], in three sizes of flake.
void snowfall(Canvas c, Size size, double t, bool dark, {int count = 64}) {
  final w = size.width, h = size.height + 12;
  final groups = [<double>[], <double>[], <double>[]];
  for (var i = 0; i < count; i++) {
    final s = hash(i * 3 + 2), v = 16 + hash(i + 7) * 34;
    final y = (hash(i * 3 + 1) * h + v * t) % h - 6;
    final x = (hash(i * 3) * w + math.sin(t / 1.1 + hash(i + 99) * 6.28) * 7) % w;
    groups[(s * 3).floor().clamp(0, 2)].addAll([x, y]);
  }
  final base = dark ? const Color(0xFFFFFFFF) : const Color(0xFF96AFC3);
  for (final (k, pts) in groups.indexed) {
    final r = 1.0 + k * .9;
    c.drawRawPoints(
        ui.PointMode.points,
        Float32List.fromList(pts),
        Paint()
          ..strokeCap = StrokeCap.round
          ..strokeWidth = r * 2
          ..color = base.withValues(alpha: .3 + r / 7));
  }
}

// ---------------------------------------------------------------- controls

/// Snow on a control's top edge, as the desktop lays it on tabs, pills and
/// round buttons. [seed] keeps its drips where they were.
class SnowCapped extends StatelessWidget {
  const SnowCapped({super.key, required this.seed, required this.radius, this.show = true, required this.child});

  final int seed;
  final double radius;

  /// False lays none, keeping the child where it is in the tree.
  final bool show;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final l = Skin.of(context);
    return CustomPaint(foregroundPainter: festive(l) && show ? _CapPainter(seed, radius, l.isDark) : null, child: child);
  }
}

class _CapPainter extends CustomPainter {
  _CapPainter(this.seed, this.radius, this.dark);
  final int seed;
  final double radius;
  final bool dark;

  @override
  void paint(Canvas c, Size size) => snowCap(c, 0, 0, size.width, seed, dark, radius: math.min(radius, size.height / 2));

  @override
  bool shouldRepaint(_CapPainter old) => old.seed != seed || old.radius != radius || old.dark != dark;
}

/// The primary button wrapped as a present: its fill with a gold ribbon
/// across it, under the label, and a small bow on top.
class Wrapped extends StatelessWidget {
  const Wrapped({super.key, required this.fill, required this.radius, required this.seed, required this.child});

  /// The button's fill, which this paints in place of the button.
  final Color fill;
  final double radius;
  final int seed;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final dark = Skin.of(context).isDark;
    return CustomPaint(painter: _RibbonPainter(fill, radius), foregroundPainter: _BowPainter(seed, radius, dark), child: child);
  }
}

class _RibbonPainter extends CustomPainter {
  _RibbonPainter(this.fill, this.radius);
  final Color fill;
  final double radius;

  @override
  void paint(Canvas c, Size size) {
    final rr = RRect.fromRectAndRadius(Offset.zero & size, Radius.circular(math.min(radius, size.height / 2)));
    c.drawRRect(rr, Paint()..color = fill);
    final x = size.width * .78;
    c.save();
    c.clipRRect(rr);
    c.drawRect(
        Rect.fromLTWH(x - 3, 0, 6, size.height),
        Paint()
          ..shader = const LinearGradient(colors: [Color(0xFFC9952C), Color(0xFFF7DC86), Color(0xFFC9952C)]).createShader(Rect.fromLTWH(x - 3, 0, 6, size.height)));
    c.restore();
  }

  @override
  bool shouldRepaint(_RibbonPainter old) => old.fill != fill || old.radius != radius;
}

class _BowPainter extends CustomPainter {
  _BowPainter(this.seed, this.radius, this.dark);
  final int seed;
  final double radius;
  final bool dark;

  @override
  void paint(Canvas c, Size size) {
    final r = math.min(radius, size.height / 2);
    // the snow keeps to the left of the bow
    final x = size.width * .78;
    snowCap(c, 0, 0, x - 6 + r * .55, seed, dark, radius: r);
    bow(c, x, 1, .5);
  }

  @override
  bool shouldRepaint(_BowPainter old) => old.seed != seed || old.radius != radius || old.dark != dark;
}

/// The snowbank lying on the top of the tab bar Flutter draws.
class BarSnow extends StatelessWidget {
  const BarSnow({super.key, required this.child});
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final l = Skin.of(context);
    if (!festive(l)) return child;
    return CustomPaint(foregroundPainter: _BarSnowPainter(l.isDark), child: child);
  }
}

class _BarSnowPainter extends CustomPainter {
  _BarSnowPainter(this.dark);
  final bool dark;

  @override
  void paint(Canvas c, Size size) => snowbank(c, size.width, 0, dark, sink: 5);

  @override
  bool shouldRepaint(_BarSnowPainter old) => old.dark != dark;
}

// ---------------------------------------------------------------- the map

/// The map's horizon at Christmas: snowy hills, small pines, a decorated tree
/// with a star, a faint "Merry Christmas", and in the dark a few stars that
/// twinkle. It lies under the map's land and lines.
class Horizon extends CustomPainter {
  Horizon(this.look, this.clock) : super(repaint: clock.step);
  final Look look;
  final SkinClock clock;

  ui.Picture? _still;
  Size? _stillSize;

  double _treeH(Size s) => math.min(62.0, s.height * .34);

  ui.Picture _paintStill(Size s) {
    final rec = ui.PictureRecorder();
    final c = Canvas(rec);
    final w = s.width, h = s.height, dark = look.isDark;
    final floor = h;
    c.drawPath(
        Path()
          ..moveTo(0, floor)
          ..quadraticBezierTo(w * .2, floor - 22, w * .42, floor - 12)
          ..quadraticBezierTo(w * .64, floor - 2, w * .78, floor - 18)
          ..quadraticBezierTo(w * .9, floor - 28, w, floor - 24)
          ..lineTo(w, floor)
          ..close(),
        Paint()..color = dark ? const Color(0xFF173528) : const Color(0xFFE8DDC6));
    c.drawPath(
        Path()
          ..moveTo(0, floor)
          ..quadraticBezierTo(w * .25, floor - 10, w * .5, floor - 5)
          ..quadraticBezierTo(w * .75, floor - 1, w, floor - 9)
          ..lineTo(w, floor)
          ..close(),
        Paint()..color = _snow(dark).withValues(alpha: dark ? .2 : 1));
    for (final (x, ph, a) in [(.64, 20.0, .7), (.69, 15.0, .6), (.92, 24.0, .75), (.97, 17.0, .65), (.08, 14.0, .5)]) {
      _pine(c, w * x, floor - 6, ph, a, dark);
    }
    final th = _treeH(s);
    _tree(c, w * .81, floor - 10, th, dark);
    final mc = TextPainter(
      text: TextSpan(
        text: 'Merry Christmas',
        style: TextStyle(fontFamily: look.disp, fontStyle: FontStyle.italic, fontSize: 13, color: (dark ? const Color(0xFFF4C95D) : const Color(0xFFC08F22)).withValues(alpha: dark ? .55 : .7)),
      ),
      textDirection: TextDirection.ltr,
    )..layout();
    mc.paint(c, Offset(w * .81 - th * .55 - 10 - mc.width, floor - 14 - mc.height));
    return rec.endRecording();
  }

  void _pine(Canvas c, double x, double base, double h, double a, bool dark) {
    final green = (dark ? const Color(0xFF123526) : const Color(0xFF2C5A44)).withValues(alpha: a);
    final snow = _snow(dark).withValues(alpha: .95 * a);
    for (var k = 0; k < 3; k++) {
      final top = base - h + k * h * .26, wid = h * (.2 + k * .1), bot = top + h * .42;
      c.drawPath(
          Path()
            ..moveTo(x, top)
            ..lineTo(x + wid, bot)
            ..lineTo(x - wid, bot)
            ..close(),
          Paint()..color = green);
      c.drawPath(
          Path()
            ..moveTo(x, top)
            ..lineTo(x + wid * .55, top + h * .22)
            ..quadraticBezierTo(x, top + h * .17, x - wid * .55, top + h * .22)
            ..close(),
          Paint()..color = snow);
    }
  }

  void _tree(Canvas c, double x, double base, double h, bool dark) {
    if (dark) {
      final at = Offset(x, base - h * .45);
      c.drawOval(
          Rect.fromCenter(center: at, width: h * 1.8, height: h * 1.6),
          Paint()
            ..shader = RadialGradient(colors: const [Color(0x38FFC760), Color(0x14FFC760), Color(0x00FFC760)], stops: const [0, .45, 1])
                .createShader(Rect.fromCenter(center: at, width: h * 1.8, height: h * 1.6)));
    }
    c.drawRect(Rect.fromLTWH(x - 3, base - 8, 6, 8), Paint()..color = dark ? const Color(0xFF4A2F1E) : const Color(0xFF6B4128));
    final greens = dark ? const [Color(0xFF164A30), Color(0xFF1C5A3A), Color(0xFF226A44)] : const [Color(0xFF1F5C3C), Color(0xFF28704A), Color(0xFF2F8255)];
    for (var k = 0; k < 4; k++) {
      final top = base - 6 - h + k * h * .2, bot = top + h * .38 + k * 3, wid = h * (.17 + k * .085);
      c.drawPath(
          Path()
            ..moveTo(x, top)
            ..lineTo(x + wid, bot)
            ..quadraticBezierTo(x, bot + 4, x - wid, bot)
            ..close(),
          Paint()..color = greens[k % 3]);
      c.drawPath(
          Path()
            ..moveTo(x - wid, bot)
            ..quadraticBezierTo(x - wid * .5, bot - 3, x, bot + 1)
            ..quadraticBezierTo(x + wid * .5, bot - 3, x + wid, bot)
            ..quadraticBezierTo(x, bot + 4, x - wid, bot)
            ..close(),
          Paint()..color = _snow(dark).withValues(alpha: .9));
    }
    final gold = dark ? const Color(0xFFF4C95D) : const Color(0xFFC89A2E);
    final tinsel = Paint()
      ..style = PaintingStyle.stroke
      ..strokeWidth = 1.2
      ..strokeCap = StrokeCap.round
      ..color = gold;
    for (var k = 0; k < 3; k++) {
      final y = base - h * (.72 - k * .22), tw = h * (.13 + k * .1);
      final m = (Path()
            ..moveTo(x - tw, y)
            ..quadraticBezierTo(x, y + 7, x + tw, y - 3))
          .computeMetrics()
          .first;
      for (var d = 0.0; d < m.length; d += 3) {
        c.drawPath(m.extractPath(d, d + 1), tinsel);
      }
    }
  }

  @override
  void paint(Canvas c, Size size) {
    if (size.width <= 0 || size.height < 120) return;
    if (_stillSize != size) {
      _still?.dispose();
      _still = _paintStill(size);
      _stillSize = size;
    }
    final step = clock.step.value, dark = look.isDark;
    final w = size.width, h = size.height, th = _treeH(size), x = w * .81, base = h - 10;
    if (dark) {
      // the night sky over the map, its stars twinkling
      for (var i = 0; i < 12; i++) {
        final at = Offset(w * (.3 + hash(i + 40) * .68), h * (.08 + hash(i + 80) * .4)), s = 1.2 + hash(i + 3) * 1.8;
        final a = (.4 + hash(i) * .4) * (_lit(i + 50, step) ? 1 : .4);
        c.drawPath(_sparkle(at, s), Paint()..color = const Color(0xFFFFF1C2).withValues(alpha: a));
      }
    }
    c.drawPicture(_still!);
    // the tree's ornaments, twinkling with the garland
    const oc = [Color(0xFFE23B30), Color(0xFFF4C95D), Color(0xFF7FC8FF), Color(0xFFFFFFFF), Color(0xFFC58BFF)];
    for (var i = 0; i < 12; i++) {
      final f = .2 + hash(i + 70) * .74, wid = th * (.06 + f * .33);
      final at = Offset(x + (hash(i + 90) * 2 - 1) * wid * .8, base - 6 - th + f * th * .98);
      c.drawCircle(at, 1.5 + hash(i) * 1, Paint()..color = oc[i % oc.length].withValues(alpha: _lit(i + 20, step) ? 1 : .4));
    }
    final sy = base - 8 - th;
    if (dark) {
      final a = _lit(99, step) ? .8 : .5;
      c.drawCircle(Offset(x, sy), 16, Paint()..shader = RadialGradient(colors: [const Color(0xFFFFD77A).withValues(alpha: a), const Color(0xFFFFD77A).withValues(alpha: a * .3), const Color(0x00FFD77A)], stops: const [0, .45, 1]).createShader(Rect.fromCircle(center: Offset(x, sy), radius: 16)));
    }
    final star = _star5(Offset(x, sy), 6.5, 2.8);
    c.drawPath(star, Paint()..color = dark ? const Color(0xFFFFD86B) : const Color(0xFFD9A52A));
    c.drawPath(
        star,
        Paint()
          ..style = PaintingStyle.stroke
          ..strokeWidth = .8
          ..color = dark ? const Color(0xFFFFF2B8) : const Color(0xFFB5841B));
  }

  @override
  bool shouldRepaint(Horizon old) => !identical(old.look, look) || !identical(old.clock, clock);
}
