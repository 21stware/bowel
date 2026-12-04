import 'dart:convert';
import 'dart:typed_data';
import 'dart:ui';

// A skin pack: skins/<id>/skin.json, as docs/skin-format.md describes it.
// This file holds the data and the parts every engine must agree on: the
// hash, colors and references. paint.dart draws it.

/// The newest format this engine draws.
const skinFormat = 1;

int _mul32(int a, int b) {
  // the low 32 bits of a·b for a, b < 2^32, with no 64-bit overflow
  final lo = (a * (b & 0xFFFF)) & 0xFFFFFFFF;
  final hi = ((a * (b >> 16)) & 0xFFFF) << 16;
  return (lo + hi) & 0xFFFFFFFF;
}

/// The integer half of the spec's `hash`: x % 10000, the same on every
/// platform bit for bit.
int hashBits(int i) {
  var x = _mul32(i & 0xFFFFFFFF, 2654435761) ^ 0x9e3779b9;
  x ^= x >> 15;
  x = _mul32(x, 2246822519);
  x ^= x >> 13;
  return x % 10000;
}

final _f32 = Float32List(1);

/// The spec's `hash`, in [0, 1). It is a float32 as Go computes it
/// (`float32(x%10000)/10000`), so the two engines agree to the bit.
double hash(int i) {
  _f32[0] = hashBits(i) / 10000;
  return _f32[0];
}

/// A fixed color of the file: "#rrggbb", "#rrggbbaa", each with an optional
/// "@alpha" that multiplies the alpha already there. Null for anything else.
Color? hexColor(String s) {
  var alpha = 1.0;
  final at = s.indexOf('@');
  if (at >= 0) {
    alpha = double.tryParse(s.substring(at + 1)) ?? 1;
    s = s.substring(0, at);
  }
  if (!s.startsWith('#')) return null;
  final h = s.substring(1);
  if (h.length != 6 && h.length != 8) return null;
  final v = int.tryParse(h, radix: 16);
  if (v == null) return null;
  final c = h.length == 6 ? Color(0xFF000000 | v) : Color(((v & 0xFF) << 24) | (v >> 8));
  return alpha == 1 ? c : withAlpha(c, alpha);
}

/// c with its alpha multiplied by [a], rounded to a byte as Go's colors are.
Color withAlpha(Color c, double a) => c.withAlpha((c.a * a * 255).round().clamp(0, 255));

/// The palette tokens every palette has, in the file's names.
const paletteTokens = ['paper', 'paper2', 'card', 'sheet', 'ink', 'ink2', 'mute', 'faint', 'hair', 'hair2', 'hover', 'signal', 'good', 'warn'];
const routeTokens = ['default', 'ai', 'media', 'dev', 'direct'];

/// What is wrong with a pack: one line per finding, as the checker prints.
class SkinError implements Exception {
  SkinError(this.message);
  final String message;
  @override
  String toString() => 'SkinError: $message';
}

class SkinPack {
  SkinPack._(this.json, {this.dir, this.asset});

  /// The parsed skin.json.
  final Map<String, dynamic> json;

  /// The pack's folder on disk, for an installed pack; null for a built-in.
  final String? dir;

  /// The pack's id in the app's assets, for a built-in ([builtinAsset]);
  /// null otherwise.
  final String? asset;

  factory SkinPack.parse(String source, {String? dir, String? asset, String? folder}) {
    final Object? raw;
    try {
      raw = jsonDecode(source);
    } on FormatException catch (e) {
      throw SkinError('skin.json: ${e.message}');
    }
    if (raw is! Map<String, dynamic>) throw SkinError('skin.json: not an object');
    final p = SkinPack._(raw, dir: dir, asset: asset);
    p._check(folder);
    return p;
  }

  void _check(String? folder) {
    final f = json['format'];
    if (f is! int) throw SkinError('format: missing');
    if (f > skinFormat) throw SkinError('format: $f is newer than this app draws ($skinFormat)');
    final id = json['id'];
    if (id is! String || !RegExp(r'^[a-z0-9-]{2,32}$').hasMatch(id)) throw SkinError('id: must be 2-32 of [a-z0-9-]');
    if (folder != null && folder != id) throw SkinError('id: "$id" is not its folder\'s name "$folder"');
    final names = json['names'];
    if (names is! Map || names['zh'] is! String || names['en'] is! String) throw SkinError('names: zh and en are required');
    if (json['light'] == null && json['dark'] == null) throw SkinError('light, dark: a pack needs one palette');
    for (final side in ['light', 'dark']) {
      final p = json[side];
      if (p == null) continue;
      if (p is! Map) throw SkinError('$side: not an object');
      for (final t in paletteTokens) {
        if (p[t] is! String) throw SkinError('$side.$t: missing');
      }
      final r = p['route'];
      for (final t in routeTokens) {
        if (r is! Map || r[t] is! String) throw SkinError('$side.route.$t: missing');
      }
    }
    if (hexColor(accent) == null) throw SkinError('accent: not a color');
  }

  String get id => json['id'] as String;
  String get version => json['version'] as String? ?? '0.0.0';
  String get minApp => json['minApp'] as String? ?? '0.0.0';
  String get accent => json['accent'] as String? ?? '#000000';
  List<String> get tags => [for (final t in (json['tags'] as List?) ?? const []) '$t'];

  /// The pack's name in [lang], English where it has none in that language.
  String name(String lang) => _text(json['names'], lang);
  String notes(String lang) => _text(json['notes'], lang);

  static String _text(Object? m, String lang) {
    if (m is! Map) return '';
    return (m[lang] ?? m['en'] ?? m['zh'] ?? '') as String;
  }

  Map<String, dynamic> get look => (json['look'] as Map?)?.cast<String, dynamic>() ?? const {};
  Map<String, dynamic> get colors => (json['colors'] as Map?)?.cast<String, dynamic>() ?? const {};
  Map<String, dynamic> get symbols => (json['symbols'] as Map?)?.cast<String, dynamic>() ?? const {};
  Map<String, dynamic> get surfaces => (json['surfaces'] as Map?)?.cast<String, dynamic>() ?? const {};
  Map<String, dynamic> get adorn => (json['adorn'] as Map?)?.cast<String, dynamic>() ?? const {};

  bool get hasLight => json['light'] != null;
  bool get hasDark => json['dark'] != null;

  /// Milliseconds per twinkle step.
  int get twinkleMs => ((json['motion'] as Map?)?['twinkle'] as num?)?.toInt() ?? 900;

  /// A surface, or null; `card` falls back to `window`.
  Map<String, dynamic>? surface(String name) {
    final s = surfaces[name] ?? (name == 'card' ? surfaces['window'] : null);
    return (s as Map?)?.cast<String, dynamic>();
  }

  /// Whether anything in the pack moves: a twinkle or frames layer.
  bool get moves {
    for (final s in surfaces.values) {
      for (final l in ((s as Map)['layers'] as List? ?? const [])) {
        final m = (l as Map)['motion'];
        if (m == 'twinkle' || m == 'frames') return true;
      }
    }
    return false;
  }

  /// The items drawn on a control of [target]; `primary-button` draws
  /// `round-button`'s first.
  List<Object?> adornItems(String target) => [
        if (target == 'primary-button') ...(adorn['round-button'] as List? ?? const []),
        ...(adorn[target] as List? ?? const []),
      ];

  /// How far drawings on controls may rise over them.
  double get adornRoom => (adorn['room'] as num?)?.toDouble() ?? 8;

  final _palettes = <bool, Map<String, Color?>>{};

  /// The palette for [dark] (the other one for a single-palette pack),
  /// every token and route resolved; "glow" is null for none.
  Map<String, Color?> palette(bool dark) => _palettes.putIfAbsent(dark, () {
        final raw = ((dark ? json['dark'] : json['light']) ?? json['light'] ?? json['dark']) as Map;
        Color c(Object? v) => hexColor('$v') ?? const Color(0xFFFF00FF);
        return {
          for (final t in paletteTokens) t: c(raw[t]),
          for (final t in routeTokens) 'route.$t': c((raw['route'] as Map)[t]),
          'glow': raw['glow'] == null ? null : hexColor('${raw['glow']}'),
        };
      });

  /// Whether [dark] picks the dark palette.
  bool isDark(bool dark) => dark ? hasDark : !hasLight;
}
