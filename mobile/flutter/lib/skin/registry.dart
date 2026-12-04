import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';

import 'pack.dart';

/// Where the built-in packs are in the app's assets: one folder per pack,
/// each listed in pubspec.yaml (assets/skins is the repository's skins/).
const builtinRoot = 'assets/skins';

/// The skin a missing or broken one falls back to.
const fallbackSkin = 'paper';

/// The skins the app has: the built-in packs, then the installed ones.
/// Built-ins load once at start ([loadBuiltin]); the gallery adds and takes
/// away installed packs with [install] and [remove], and everything that
/// draws a skin listens.
class SkinRegistry extends ChangeNotifier {
  SkinRegistry._();
  static final instance = SkinRegistry._();

  final _builtin = <String, SkinPack>{};
  final _installed = <String, SkinPack>{};

  /// Why a pack didn't load, by its folder: for the gallery to show.
  final errors = <String, String>{};

  /// Every skin's id: the built-ins in their own order (paper first), then
  /// the installed ones that don't replace a built-in.
  List<String> get ids => [
        ..._builtin.keys,
        for (final id in _installed.keys)
          if (!_builtin.containsKey(id)) id,
      ];

  /// The pack for [id]: an installed one over a built-in of the same id,
  /// a newer version of it from the gallery. Null for none.
  SkinPack? operator [](String id) => _installed[id] ?? _builtin[id];

  /// [id]'s pack, or the fallback's.
  SkinPack of(String id) {
    final p = this[id] ?? this[fallbackSkin] ?? (_builtin.isEmpty ? null : _builtin.values.first);
    if (p == null) throw StateError('no skin packs loaded (SkinRegistry.loadBuiltin)');
    return p;
  }

  bool isBuiltin(String id) => _builtin.containsKey(id);
  bool isInstalled(String id) => _installed.containsKey(id);

  /// Loads the packs bundled with the app.
  Future<void> loadBuiltin({AssetBundle? bundle}) async {
    bundle ??= rootBundle;
    final manifest = await AssetManifest.loadFromAssetBundle(bundle);
    final files = manifest.listAssets().where((a) => a.startsWith('$builtinRoot/') && a.endsWith('/skin.json')).toList();
    final loaded = <String, SkinPack>{};
    for (final f in files) {
      final folder = f.substring(builtinRoot.length + 1, f.length - '/skin.json'.length);
      if (folder.contains('/')) continue;
      try {
        loaded[folder] = SkinPack.parse(await bundle.loadString(f, cache: false), asset: '$builtinRoot/$folder', folder: folder);
      } on SkinError catch (e) {
        errors[folder] = e.message;
      }
    }
    final order = [fallbackSkin, ...(loaded.keys.toList()..sort())];
    _builtin
      ..clear()
      ..addAll({for (final id in order) if (loaded[id] != null) id: loaded[id]!});
    notifyListeners();
  }

  /// Loads every pack under [root], `<root>/<id>/skin.json`: the folder the
  /// gallery unpacks into. A folder that isn't a good pack is skipped and
  /// its reason kept in [errors].
  Future<void> loadInstalled(String root) async {
    final d = Directory(root);
    if (!d.existsSync()) return;
    for (final e in d.listSync().whereType<Directory>()) {
      try {
        final p = _read(e.path);
        _installed[p.id] = p;
      } on SkinError catch (err) {
        errors[e.path] = err.message;
      } on FileSystemException catch (err) {
        errors[e.path] = err.message;
      }
    }
    notifyListeners();
  }

  static SkinPack _read(String dir) {
    final folder = dir.split(Platform.pathSeparator).where((s) => s.isNotEmpty).last;
    return SkinPack.parse(File('$dir/skin.json').readAsStringSync(), dir: dir, folder: folder);
  }

  /// Adds the pack unpacked in [dir] (`<dir>/skin.json`, the folder named by
  /// its id), replacing one of that id already installed. Throws a
  /// [SkinError] and changes nothing when it isn't a pack this app draws.
  SkinPack install(String dir) {
    final p = _read(dir);
    _installed[p.id] = p;
    errors.remove(dir);
    notifyListeners();
    return p;
  }

  /// Forgets an installed pack; its files are the caller's to delete. A
  /// built-in can't be removed: false, and nothing changes. A built-in that
  /// had a newer version installed goes back to the bundled one.
  bool remove(String id) {
    if (_installed.remove(id) == null) return false;
    notifyListeners();
    return true;
  }

  /// Empties it, for tests.
  @visibleForTesting
  void reset() {
    _builtin.clear();
    _installed.clear();
    errors.clear();
  }

  /// Adds packs from source, for tests.
  @visibleForTesting
  void addForTest(SkinPack p, {bool builtin = true}) {
    (builtin ? _builtin : _installed)[p.id] = p;
    notifyListeners();
  }
}
