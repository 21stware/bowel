import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';

import '../app/core.dart';
import 'registry.dart';

/// A pack in the gallery's signed index, as the bridge's `skins.index`
/// gives it (mobile/bridge/skins.go, galleryPack).
class GalleryPack {
  GalleryPack(this.json);
  final Map<String, dynamic> json;

  String get id => json['id'] as String? ?? '';
  String get version => json['version'] as String? ?? '';
  String get minApp => json['minApp'] as String? ?? '';
  String get author => json['author'] as String? ?? '';
  String get accent => json['accent'] as String? ?? '';
  bool get dark => json['dark'] == true;
  bool get light => json['light'] == true;
  int get zipSize => (json['zipSize'] as num?)?.toInt() ?? 0;
  List<String> get tags => [for (final t in json['tags'] as List? ?? const []) '$t'];

  /// What the screen offers: install, update, installed, builtin or tooNew.
  String get state => json['state'] as String? ?? 'install';

  /// The version on the phone, for one installed from the gallery.
  String get installed => json['installed'] as String? ?? '';

  String name(String lang) => _pick(json['names'], lang);
  String notes(String lang) => _pick(json['notes'], lang);

  /// The preview of [surface] in [dark] or light, an absolute URL, falling
  /// back to the other appearance; null for none.
  String? preview(String surface, bool dark) {
    final m = json['previewUrls'] as Map? ?? const {};
    return (m['$surface-${dark ? 'dark' : 'light'}'] ?? m['$surface-${dark ? 'light' : 'dark'}']) as String?;
  }

  static String _pick(Object? m, String lang) {
    if (m is! Map) return '';
    for (final k in [lang, 'en', 'zh']) {
      final s = m[k];
      if (s is String && s.isNotEmpty) return s;
    }
    return '';
  }
}

/// The skin gallery on the phone: the bridge fetches the signed index,
/// downloads, checks, unpacks and deletes packs (`skins.*` calls); this
/// hands what it unpacked to [SkinRegistry], which draws them.
class SkinGallery {
  SkinGallery({Future<Object?> Function(String, Map<String, Object?>)? call, Future<String?> Function()? dir, SkinRegistry? registry})
      : _call = call ?? Core.instance.call,
        _dirOf = dir ?? _hostDir,
        reg = registry ?? SkinRegistry.instance;

  static final instance = SkinGallery();

  final Future<Object?> Function(String, Map<String, Object?>) _call;
  final Future<String?> Function() _dirOf;
  final SkinRegistry reg;

  static const _channel = MethodChannel('bowel/core');

  /// `<app support>/skins` from the host; null where there is none (sample
  /// mode, tests), and then there is no gallery.
  static Future<String?> _hostDir() async {
    if (const bool.fromEnvironment('BOWEL_SAMPLE')) return null;
    try {
      return await _channel.invokeMethod<String>('skinsDir');
    } on MissingPluginException {
      return null;
    } on PlatformException catch (e) {
      debugPrint('skins: ${e.message}');
      return null;
    }
  }

  String? _dir;
  bool _asked = false;

  /// Where installed packs live; null for no gallery.
  Future<String?> dir() async {
    if (!_asked) {
      _dir = await _dirOf();
      _asked = true;
    }
    return _dir;
  }

  /// Loads the packs installed from the gallery, at start.
  Future<void> loadInstalled() async {
    final d = await dir();
    if (d != null) await reg.loadInstalled(d);
  }

  /// Each built-in pack's version, so the gallery offers newer ones.
  Map<String, String> get builtin => {
        for (final id in reg.ids.where(reg.isBuiltin)) id: (reg.builtinVersion(id) ?? ''),
      };

  Future<Map<String, Object?>> _args(String appVersion, [String? id]) async {
    final d = await dir();
    if (d == null) throw StateError('no skin gallery here');
    return {'dir': d, 'appVersion': appVersion, 'builtin': builtin, 'id': ?id};
  }

  /// The gallery's packs, fetched fresh.
  Future<List<GalleryPack>> index(String appVersion) async {
    final r = await _call('skins.index', await _args(appVersion));
    final packs = r is Map ? r['packs'] : null;
    return [for (final p in packs is List ? packs : const []) if (p is Map) GalleryPack(p.cast<String, dynamic>())];
  }

  /// Downloads, checks and unpacks [id], a new pack or a newer version, and
  /// draws it. Throws what failed; a pack this app can't draw is taken off
  /// the phone again.
  Future<void> install(String appVersion, String id) async {
    final r = await _call('skins.install', await _args(appVersion, id));
    final dir = r is Map ? r['dir'] as String? : null;
    if (dir == null) throw StateError('skins.install gave no folder');
    try {
      reg.install(dir);
    } catch (_) {
      await _call('skins.remove', await _args(appVersion, id));
      rethrow;
    }
  }

  /// Deletes an installed pack: one from the gallery goes, and a built-in's
  /// newer version gives way to the bundled one.
  Future<void> remove(String appVersion, String id) async {
    await _call('skins.remove', await _args(appVersion, id));
    reg.remove(id);
  }
}
