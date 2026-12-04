import 'dart:math' as math;
import 'dart:ui' show PlatformDispatcher;

import 'package:flutter/foundation.dart' show TargetPlatform, defaultTargetPlatform;
import 'package:flutter/widgets.dart';

import '../app/i18n.dart';
import '../skin/paint.dart' show faceFamily;
import '../skin/registry.dart';

/// The theme colors offered as swatches, the desktop's. Some need a darker or
/// lighter color on one paper: a lime that glows on graphite is all but white
/// on paper. "ink" is none, the interface in black and white.
const accentPresets = <(String, String?, String?)>[
  ('#DDFB4C', '#7A9E00', null),
  ('#4B3BF5', null, '#7B6DFF'),
  ('#FF6A3D', '#E8552A', null),
  ('#14B8A6', '#0E9F8F', null),
  ('#FF5FA2', '#E54888', null),
  ('ink', null, null),
];

bool validAccent(String a) => a == 'ink' || RegExp(r'^#[0-9a-fA-F]{6}$').hasMatch(a);

Color? _hex(String a) => RegExp(r'^#[0-9a-fA-F]{6}$').hasMatch(a) ? Color(0xFF000000 | int.parse(a.substring(1), radix: 16)) : null;

/// The color drawn for a theme color on the given paper; null for none set.
Color? accentColor(String a, bool dark) {
  for (final (hex, light, night) in accentPresets) {
    if (hex.toLowerCase() == a.toLowerCase()) return _hex((dark ? night : light) ?? hex);
  }
  return _hex(a);
}

const routeIds = ['default', 'ai', 'media', 'dev', 'direct'];

/// A skin's own theme color on the given paper, as picking it sets it.
Color skinAccent(String id, bool dark) {
  final a = SkinRegistry.instance.of(id).accent;
  return accentColor(a, dark) ?? const Color(0xFF000000);
}

/// A skin's name in the interface's language.
String skinName(String id) => SkinRegistry.instance[id]?.name(language) ?? id;

double _channel(double v) => v <= .04045 ? v / 12.92 : math.pow((v + .055) / 1.055, 2.4).toDouble();
double _lum(Color c) => .2126 * _channel(c.r) + .7152 * _channel(c.g) + .0722 * _channel(c.b);

double contrast(Color a, Color b) {
  final x = _lum(a), y = _lum(b);
  return (math.max(x, y) + .05) / (math.min(x, y) + .05);
}

/// Small text must reach 4.5:1 on a phone in daylight, so a color that doesn't
/// is mixed toward the ink until it does.
Color _legible(Color c, Color bg, Color ink) {
  var t = 0.0;
  var r = c;
  while (contrast(r, bg) < 4.5 && t < 1) {
    t += .04;
    r = Color.lerp(c, ink, t)!;
  }
  return r;
}

/// The family a skin's face is drawn in. The app bundles no font: text is in
/// the system's, as the phone's own apps are. iOS has every face a skin names;
/// Android has none of them, so a monospace or serif takes the system's of
/// that kind and the rest its sans-serif. That is named rather than left to
/// Material's Roboto, which a phone that ships its own face may still carry.
String? familyOf(String? face) {
  if (defaultTargetPlatform != TargetPlatform.android) return face;
  return switch (face) {
    'Menlo' || 'IBM Plex Mono' => 'monospace',
    'Georgia' || 'Didot' => 'serif',
    _ => 'sans-serif',
  };
}

/// The system's own face, where text names none.
String? get systemFamily => familyOf(null);

/// The locale text is set in, which picks the system's Han forms for it:
/// Simplified, Traditional or Japanese. In English, the phone's, for the
/// Chinese of node and route names.
Locale _textLocale() => switch (language) {
      'zh' => const Locale.fromSubtags(languageCode: 'zh', scriptCode: 'Hans'),
      'zh-Hant' => const Locale.fromSubtags(languageCode: 'zh', scriptCode: 'Hant'),
      'ja' => const Locale('ja'),
      _ => PlatformDispatcher.instance.locale,
    };

/// A skin resolved for one appearance: every color and font a widget reads.
class Look {
  Look._({
    required this.id,
    required this.isDark,
    required this.paper,
    required this.paper2,
    required this.card,
    required this.sheet,
    required this.ink,
    required this.ink2,
    required this.mute,
    required this.faint,
    required this.hair,
    required this.hair2,
    required this.hover,
    required this.signal,
    required this.good,
    required this.warn,
    required this.goodT,
    required this.warnT,
    required this.signalT,
    required this.accent,
    required this.onAccent,
    required this.segOn,
    required this.routes,
    required this.font,
    required this.disp,
    required this.round,
    required this.glow,
  });

  /// [custom] is the user's theme color, as [accentPresets] names one or as
  /// #RRGGBB; "" keeps the skin's own.
  factory Look.of(String skin, bool dark, {String custom = ''}) {
    final k = SkinRegistry.instance.of(skin);
    final isDark = k.isDark(dark);
    final p = k.palette(dark);
    Color t(String name) => p[name]!;
    final ink = t('ink'), sheet = t('sheet'), paper = t('paper');
    final accent = custom == 'ink' ? ink : (accentColor(custom, isDark) ?? skinAccent(k.id, isDark));
    const darkInk = Color(0xFF171615), white = Color(0xFFFFFFFF);
    return Look._(
      id: k.id,
      isDark: isDark,
      paper: paper,
      // on the phone a dark palette's paper2 is its sheet, as
      // prototype/mobile.html made it when the app was drawn
      paper2: isDark ? sheet : t('paper2'),
      card: t('card'),
      sheet: sheet,
      ink: ink,
      ink2: t('ink2'),
      mute: _legible(t('mute'), sheet, ink),
      faint: t('faint'),
      hair: t('hair'),
      hair2: t('hair2'),
      hover: t('hover'),
      signal: t('signal'),
      good: t('good'),
      warn: t('warn'),
      goodT: _legible(t('good'), sheet, ink),
      warnT: _legible(t('warn'), sheet, ink),
      signalT: _legible(t('signal'), sheet, ink),
      accent: accent,
      onAccent: custom == 'ink' ? paper : (contrast(darkInk, accent) >= contrast(white, accent) ? darkInk : white),
      segOn: isDark ? Color.lerp(sheet, ink, .2)! : sheet,
      routes: [for (final r in routeIds) t('route.$r')],
      font: familyOf(faceFamily(k.look['font'])),
      disp: familyOf(faceFamily(k.look['display'] ?? k.look['font'])),
      round: (k.look['round'] as num?)?.toDouble() ?? 1,
      glow: p['glow'],
    );
  }

  final String id;
  final String? font, disp;
  final bool isDark;
  final Color paper, paper2, card, sheet, ink, ink2, mute, faint, hair, hair2, hover;
  final Color signal, good, warn, goodT, warnT, signalT, accent, onAccent, segOn;
  final List<Color> routes;
  final double round;
  final Color? glow;

  /// The glass follows the skin's paper, not the system's appearance.
  bool get darkGlass => paper.r * .3 + paper.g * .59 + paper.b * .11 < .5;

  /// An opened card sits on `sheet`, so its quiet controls are mixed from it.
  Look get expanded => Look._(
        id: id,
        isDark: isDark,
        paper: paper,
        paper2: Color.lerp(sheet, ink, .09)!,
        card: card,
        sheet: sheet,
        ink: ink,
        ink2: ink2,
        mute: mute,
        faint: faint,
        hair: hair,
        hair2: hair2,
        hover: hover,
        signal: signal,
        good: good,
        warn: warn,
        goodT: goodT,
        warnT: warnT,
        signalT: signalT,
        accent: accent,
        onAccent: onAccent,
        segOn: segOn,
        routes: routes,
        font: font,
        disp: disp,
        round: round,
        glow: glow,
      );

  /// A route's colour. A group the user made has none of its own: it takes
  /// a steady one from its id.
  Color route(String id) {
    final i = routeIds.indexOf(id);
    if (i >= 0) return routes[i];
    return routes[1 + id.codeUnits.fold(0, (a, b) => a + b) % math.max(1, routes.length - 2)];
  }

  double r(double px) => px * round;
  BorderRadius br(double px) => BorderRadius.circular(px * round);

  List<BoxShadow> get lit => glow == null ? const [] : [BoxShadow(color: accent.withValues(alpha: .5), blurRadius: 14)];
  List<Shadow>? get textGlow => glow == null ? null : [Shadow(color: glow!, blurRadius: 12)];

  /// `lh` is CSS's line height in pixels, `ls` its letter spacing in em.
  TextStyle text(double size, {int weight = 400, Color? color, bool display = false, double? lh, double ls = 0, bool glowing = false}) {
    final family = display ? disp : font;
    return TextStyle(
      fontFamily: family,
      locale: _textLocale(),
      fontSize: size,
      fontWeight: FontWeight.values[(weight / 100).round() - 1],
      color: color ?? ink,
      height: (lh ?? size * 1.5) / size,
      leadingDistribution: TextLeadingDistribution.even,
      letterSpacing: ls * size,
      shadows: glowing || display ? textGlow : null,
      decoration: TextDecoration.none,
    );
  }
}

class Skin extends InheritedWidget {
  const Skin({super.key, required this.look, required super.child});

  final Look look;

  static Look of(BuildContext context) => context.dependOnInheritedWidgetOfExactType<Skin>()!.look;

  @override
  bool updateShouldNotify(Skin oldWidget) => !identical(look, oldWidget.look);
}

/// A strut that holds each line of `style` to its line height. A line in the
/// system's faces can mix two fonts, the sans-serif's Latin and another's
/// Chinese, each with its own height and depth; on its own such a line is as
/// tall as both together, a pixel or two over, which a card measured in line
/// heights has no room for. Null for a style that takes its size or height
/// from around it.
StrutStyle? strutOf(TextStyle style) => style.fontSize == null || style.height == null ? null : StrutStyle.fromTextStyle(style, forceStrutHeight: true);
