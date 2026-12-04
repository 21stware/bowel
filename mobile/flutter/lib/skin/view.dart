import 'dart:async';
import 'dart:math' as math;
import 'dart:ui' as ui;

import 'package:flutter/scheduler.dart';
import 'package:flutter/widgets.dart';

import '../app/i18n.dart';
import '../ui/skin.dart';
import 'images.dart';
import 'pack.dart';
import 'paint.dart';
import 'registry.dart';

// The widgets that put a pack on screen: a surface's layers over an area
// (SkinSurface), the drawings on a control (Adorn), and whether anything
// may move (SkinMotion).

/// Whether a skin's drawings may move. They hold still with the app in the
/// background, when the system asks for reduced motion, and when the user
/// turned 皮肤动效 off ([still]): `when.motion` in a pack.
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

/// The pack a look draws.
SkinPack packOf(Look l) => SkinRegistry.instance.of(l.id);

/// Where the app is: desktop or mobile, for `when.platform`.
const skinPlatform = 'mobile';

/// A surface of the look's pack (`window`, `map`, `card`) drawn over the
/// whole of this widget. Positions are laid out in the rectangle inside
/// [insets]: on the window, the safe area under the status bar and over the
/// home indicator. Drawing isn't clipped to it, so light and snow reach the
/// screen's edges. It takes no input and is hidden from accessibility.
class SkinSurface extends StatefulWidget {
  const SkinSurface({super.key, required this.name, this.insets = EdgeInsets.zero, this.tabBar = false, this.look});

  final String name;
  final EdgeInsets insets;

  /// Whether Flutter draws a tab bar along the area's bottom (`when.tabBar`).
  final bool tabBar;

  /// The look to draw; the one around it when null.
  final Look? look;

  @override
  State<SkinSurface> createState() => _SkinSurfaceState();
}

class _SkinSurfaceState extends State<SkinSurface> with SingleTickerProviderStateMixin {
  final _phase = ValueNotifier<int>(0);
  Timer? _twinkle;
  Ticker? _ticker;
  Duration _last = Duration.zero;
  double _time = 0;

  /// One clock per frames layer, ticked at its fps.
  final _frames = <ValueNotifier<double>>[];
  final _fps = <double>[];

  bool _moving = false;
  SkinPack? _pack;

  @override
  void dispose() {
    _twinkle?.cancel();
    _ticker?.dispose();
    _phase.dispose();
    for (final f in _frames) {
      f.dispose();
    }
    super.dispose();
  }

  List<Map> _layers(SkinPack p) => [for (final l in (p.surface(widget.name)?['layers'] as List? ?? const [])) if (l is Map) l];

  void _sync(SkinPack pack, List<Map> layers, bool moving) {
    final frames = layers.where((l) => l['motion'] == 'frames').toList();
    if (!identical(pack, _pack) || _frames.length != frames.length) {
      _pack = pack;
      for (final f in _frames) {
        f.dispose();
      }
      _frames
        ..clear()
        ..addAll([for (final _ in frames) ValueNotifier<double>(0)]);
      _fps
        ..clear()
        ..addAll([for (final l in frames) _fpsOf(l)]);
    }
    if (moving == _moving && (_twinkle != null) == (moving && layers.any((l) => l['motion'] == 'twinkle'))) return;
    _moving = moving;
    _twinkle?.cancel();
    _twinkle = null;
    _ticker?.stop();
    if (!moving) {
      // still: a frames layer at time 0, a twinkle layer at phase 0
      _phase.value = 0;
      _time = 0;
      for (final f in _frames) {
        f.value = 0;
      }
      return;
    }
    if (layers.any((l) => l['motion'] == 'twinkle')) {
      _twinkle = Timer.periodic(Duration(milliseconds: math.max(50, pack.twinkleMs)), (_) => _phase.value++);
    }
    if (_frames.isNotEmpty) {
      _ticker ??= createTicker(_tick);
      _last = Duration.zero;
      _ticker!.start();
    }
  }

  static double _fpsOf(Map layer) {
    var fps = 20.0;
    void look(Object? items) {
      for (final it in (items as List? ?? const [])) {
        if (it is! Map) continue;
        if (it['fps'] is num) fps = (it['fps'] as num).toDouble();
        look(it['items']);
      }
    }

    look(layer['items']);
    return fps.clamp(1, 30);
  }

  void _tick(Duration elapsed) {
    // counted in time the app was moving: a skipped frame is time that stood still
    final dt = ((elapsed - _last).inMicroseconds / 1e6).clamp(0.0, .1);
    _last = elapsed;
    _time += dt;
    for (var j = 0; j < _frames.length; j++) {
      final step = 1 / _fps[j];
      if (_time - _frames[j].value >= step - 1e-6) _frames[j].value = (_time / step).floor() * step;
    }
  }

  @override
  Widget build(BuildContext context) {
    final look = widget.look ?? Skin.of(context);
    final pack = packOf(look);
    final layers = _layers(pack);
    // a card is a preview: it holds still (docs/skin-format.md, Motion)
    final moving = SkinMotion.of(context) && widget.name != 'card';
    _sync(pack, layers, moving);
    if (layers.isEmpty) return const SizedBox.shrink();
    // consecutive layers that move alike paint together
    final groups = <(String, List<Map>)>[];
    for (final l in layers) {
      final m = l['motion'] as String? ?? 'static';
      if (groups.isNotEmpty && groups.last.$1 == m && m != 'frames') {
        groups.last.$2.add(l);
      } else {
        groups.add((m, [l]));
      }
    }
    var f = 0;
    final scene = _SceneSpec(pack, look, widget.insets, widget.tabBar, moving, language);
    return IgnorePointer(
      child: ExcludeSemantics(
        child: Stack(fit: StackFit.expand, children: [
          for (final (m, ls) in groups)
            RepaintBoundary(
              child: CustomPaint(
                painter: _LayersPainter(
                  scene,
                  ls,
                  m,
                  phase: m == 'static' ? null : _phase,
                  time: m == 'frames' ? _frames[f++] : null,
                ),
              ),
            ),
        ]),
      ),
    );
  }
}

class _SceneSpec {
  _SceneSpec(this.pack, this.look, this.insets, this.tabBar, this.moving, this.lang);
  final SkinPack pack;
  final Look look;
  final EdgeInsets insets;
  final bool tabBar, moving;
  final String lang;

  SkinScene at(Size size, {int phase = 0, double time = 0}) => SkinScene(
        pack: pack,
        dark: look.isDark,
        area: insets.deflateRect(Offset.zero & size),
        platform: skinPlatform,
        tabBar: tabBar,
        motion: moving,
        phase: phase,
        time: time,
        accent: look.accent,
        lang: lang,
        family: (face) => familyOf(faceFamily(face)),
      );

  bool same(_SceneSpec o) =>
      identical(pack, o.pack) && look.isDark == o.look.isDark && look.accent == o.look.accent && insets == o.insets && tabBar == o.tabBar && moving == o.moving && lang == o.lang;
}

class _LayersPainter extends CustomPainter {
  _LayersPainter(this.spec, this.layers, this.motion, {this.phase, this.time})
      : super(repaint: Listenable.merge([phase, time, SkinImages.instance]));

  final _SceneSpec spec;
  final List<Map> layers;
  final String motion;
  final ValueNotifier<int>? phase;
  final ValueNotifier<double>? time;

  ui.Picture? _still;
  Size? _stillSize;
  int _stillImages = -1;

  @override
  void paint(Canvas canvas, Size size) {
    if (size.isEmpty) return;
    final scene = spec.at(size, phase: phase?.value ?? 0, time: time?.value ?? 0);
    if (motion != 'static') {
      SkinDraw(scene, canvas).layers(layers);
      return;
    }
    // a static layer is drawn once per size, and again when a picture it
    // may name arrives; the boundary keeps its pixels
    final images = SkinImages.instance.loaded;
    if (_still == null || _stillSize != size || _stillImages != images) {
      _still?.dispose();
      final rec = ui.PictureRecorder();
      SkinDraw(scene, Canvas(rec)).layers(layers);
      _still = rec.endRecording();
      _stillSize = size;
      _stillImages = images;
    }
    canvas.drawPicture(_still!);
  }

  @override
  bool shouldRepaint(_LayersPainter old) => !spec.same(old.spec) || !identical(layers.first, old.layers.first) || layers.length != old.layers.length;
}

/// Draws a pack's `adorn` items for [target] on the control it wraps: snow
/// on a button's top edge, a ribbon round the primary one. A control that
/// hands over its [fill] has it painted here, under the drawings, so they
/// sit between its face and its label; otherwise they draw over it.
/// Nothing is added where the pack has nothing for the target, or when
/// [show] is false (the child stays where it is in the tree).
class Adorn extends StatelessWidget {
  const Adorn({super.key, required this.target, required this.radius, required this.seed, this.fill, this.show = true, required this.child});

  /// tab-track, status-pill, round-button or primary-button.
  final String target;

  /// The control's corner radius.
  final double radius;

  /// A steady seed for its lumps and drips: from the control's words.
  final int seed;
  final Color? fill;
  final bool show;
  final Widget child;

  /// Whether the look's pack draws anything on [target].
  static bool has(Look l, String target) => packOf(l).adornItems(target).isNotEmpty;

  @override
  Widget build(BuildContext context) {
    final l = Skin.of(context);
    final pack = packOf(l);
    final items = show ? pack.adornItems(target) : const [];
    if (items.isEmpty) {
      return fill == null ? child : CustomPaint(painter: _AdornPainter(pack, l, const [], radius, seed, fill), child: child);
    }
    final p = _AdornPainter(pack, l, items, radius, seed, fill);
    return fill == null ? CustomPaint(foregroundPainter: p, child: child) : CustomPaint(painter: p, child: child);
  }
}

class _AdornPainter extends CustomPainter {
  _AdornPainter(this.pack, this.look, this.items, this.radius, this.seed, this.fill) : super(repaint: SkinImages.instance);
  final SkinPack pack;
  final Look look;
  final List<Object?> items;
  final double radius;
  final int seed;
  final Color? fill;

  @override
  void paint(Canvas c, Size size) {
    final r = math.min(radius, size.shortestSide / 2);
    final shape = Path()..addRRect(RRect.fromRectAndRadius(Offset.zero & size, Radius.circular(r)));
    if (fill != null) c.drawPath(shape, Paint()..color = fill!);
    if (items.isEmpty) return;
    SkinDraw(
      SkinScene(
        pack: pack,
        dark: look.isDark,
        area: Offset.zero & size,
        platform: skinPlatform,
        vars: {'radius': r, 'w': size.width, 'h': size.height},
        self: shape,
        seed: seed,
        accent: look.accent,
        lang: language,
      ),
      c,
    ).adorn(items);
  }

  @override
  bool shouldRepaint(_AdornPainter old) =>
      !identical(old.pack, pack) || old.look.isDark != look.isDark || old.radius != radius || old.seed != seed || old.fill != fill || old.items.length != items.length;
}

/// A steady seed from a control's words, for where its snow's lumps fall.
int seedOf(String s) => s.codeUnits.fold(7, (a, b) => (a * 31 + b) & 0xFFFFF);
