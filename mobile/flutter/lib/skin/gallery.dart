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

  /// The cover for [dark] or light, an absolute URL: `app-<appearance>`
  /// (the phone's own), else `window-<appearance>`, else either in the
  /// other appearance; null for none.
  String? cover(bool dark) {
    final m = json['previewUrls'] as Map? ?? const {};
    final want = dark ? 'dark' : 'light', other = dark ? 'light' : 'dark';
    for (final k in ['app-$want', 'window-$want', 'app-$other', 'window-$other']) {
      if (m[k] is String) return m[k] as String;
    }
    return null;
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

/// What the gallery asks of the native side: skin-gallery's `skins.*`
/// bridge calls (mobile/bridge/skins.go). Behind this so that the screen
/// builds and tests without them; [CoreSkinBridge] is the real one.
abstract class SkinBridge {
  /// `<app support>/skins`, where packs are unpacked; null for no gallery.
  Future<String?> dir();

  /// `skins.index`: the signed index, each pack with what to offer.
  Future<List<GalleryPack>> index(SkinCall c);

  /// `skins.install`: downloads, checks and unpacks [SkinCall.id]; its folder.
  Future<String> install(SkinCall c);

  /// `skins.remove`: deletes the installed [SkinCall.id].
  Future<void> remove(SkinCall c);
}

/// The arguments every `skins.*` call takes.
class SkinCall {
  const SkinCall({required this.dir, required this.appVersion, required this.builtin, this.id});
  final String dir, appVersion;

  /// Each built-in pack's id and bundled version, so the gallery offers
  /// newer versions of them.
  final Map<String, String> builtin;
  final String? id;

  Map<String, Object?> get json => {
        'dir': dir,
        'appVersion': appVersion,
        'builtin': builtin,
        'id': ?id,
        // A development gallery: the bridge honours these only in a build
        // that allows it (skinIndexOverride), never in a release.
        if (_devIndex.isNotEmpty) 'indexUrl': _devIndex,
        if (_devKey.isNotEmpty) 'key': _devKey,
      };

  static const _devIndex = String.fromEnvironment('BOWEL_SKIN_INDEX');
  static const _devKey = String.fromEnvironment('BOWEL_SKIN_KEY');
}

/// [SkinBridge] over the core channel: the host's `skinsDir` and the Go
/// bridge's `skins.*` calls.
class CoreSkinBridge implements SkinBridge {
  const CoreSkinBridge();

  static const _channel = MethodChannel('bowel/core');

  @override
  Future<String?> dir() async {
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

  @override
  Future<List<GalleryPack>> index(SkinCall c) async {
    final r = await Core.instance.call('skins.index', c.json);
    final packs = r is Map ? r['packs'] : null;
    return [for (final p in packs is List ? packs : const []) if (p is Map) GalleryPack(p.cast<String, dynamic>())];
  }

  @override
  Future<String> install(SkinCall c) async {
    final r = await Core.instance.call('skins.install', c.json);
    final dir = r is Map ? r['dir'] as String? : null;
    if (dir == null) throw StateError('skins.install gave no folder');
    return dir;
  }

  @override
  Future<void> remove(SkinCall c) => Core.instance.call('skins.remove', c.json);
}

/// The skin gallery on the phone: the bridge fetches the signed index,
/// downloads, checks, unpacks and deletes packs; this hands what it
/// unpacked to [SkinRegistry], which draws it at once.
class SkinGallery {
  SkinGallery({SkinBridge? bridge, SkinRegistry? registry})
      : bridge = bridge ?? const CoreSkinBridge(),
        reg = registry ?? SkinRegistry.instance;

  static final instance = SkinGallery();

  final SkinBridge bridge;
  final SkinRegistry reg;

  String? _dir;
  bool _asked = false;

  /// Where installed packs live; null for no gallery.
  Future<String?> dir() async {
    if (!_asked) {
      _dir = await bridge.dir();
      _asked = true;
    }
    return _dir;
  }

  /// Loads the packs installed from the gallery, at start.
  Future<void> loadInstalled() async {
    final d = await dir();
    if (d != null) await reg.loadInstalled(d);
  }

  /// Each built-in pack's bundled version.
  Map<String, String> get builtin => {
        for (final id in reg.ids.where(reg.isBuiltin)) id: (reg.builtinVersion(id) ?? ''),
      };

  Future<SkinCall> _call(String appVersion, [String? id]) async {
    final d = await dir();
    if (d == null) throw StateError('no skin gallery here');
    return SkinCall(dir: d, appVersion: appVersion, builtin: builtin, id: id);
  }

  /// The gallery's packs, fetched fresh.
  Future<List<GalleryPack>> index(String appVersion) async => bridge.index(await _call(appVersion));

  /// Downloads, checks and unpacks [id], a new pack or a newer version, and
  /// draws it. Throws what failed; a pack this app can't draw is taken off
  /// the phone again.
  Future<void> install(String appVersion, String id) async {
    final c = await _call(appVersion, id);
    final dir = await bridge.install(c);
    try {
      reg.install(dir);
    } catch (_) {
      await bridge.remove(c);
      rethrow;
    }
  }

  /// Deletes an installed pack: one from the gallery goes, and a built-in's
  /// newer version gives way to the bundled one.
  Future<void> remove(String appVersion, String id) async {
    await bridge.remove(await _call(appVersion, id));
    reg.remove(id);
  }
}
