import 'dart:io';

import 'package:bowel/skin/registry.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';

/// Files in a folder as an asset bundle, keyed as the app's are.
class _Folder extends CachingAssetBundle {
  _Folder(this.root);
  final String root;

  @override
  Future<ByteData> load(String key) async => ByteData.sublistView(File('$root/${key.substring(builtinRoot.length + 1)}').readAsBytesSync());
}

/// Runs tool/bundle_skins.sh from [skins] into a new folder; its asset keys.
Future<(String, List<String>)> _bundle({String? skins}) async {
  final out = Directory.systemTemp.createTempSync('bundle').path;
  final r = await Process.run('sh', ['tool/bundle_skins.sh', out], environment: {'SKINS': ?skins});
  expect(r.exitCode, 0, reason: '${r.stderr}');
  return (out, [for (final f in Directory(out).listSync().whereType<File>()) '$builtinRoot/${f.path.split('/').last}']);
}

void main() {
  test('the build bundles every pack in skins/, and the app loads each from its assets', () async {
    final packs = [
      for (final d in Directory('../../skins').listSync().whereType<Directory>())
        if (File('${d.path}/skin.json').existsSync()) d.path.split('/').last,
    ];
    expect(packs, containsAll(['christmas', 'paper']));
    final (out, assets) = await _bundle();
    addTearDown(() => Directory(out).deleteSync(recursive: true));
    final reg = SkinRegistry.instance;
    addTearDown(() => reg.loadBuiltinFrom('../../skins'));
    reg.errors.clear();
    await reg.loadBuiltin(bundle: _Folder(out), assets: assets);
    expect(reg.errors, isEmpty);
    expect(reg.ids.toSet(), packs.toSet());
    expect(reg.ids.first, 'paper');
    for (final id in packs) {
      expect(reg[id]!.asset, id);
    }
  });

  test('a pack\'s files keep their place, folders and all, and nothing stale stays', () async {
    final skins = Directory.systemTemp.createTempSync('skins');
    addTearDown(() => skins.deleteSync(recursive: true));
    Directory('${skins.path}/mint/img').createSync(recursive: true);
    File('${skins.path}/mint/skin.json').writeAsStringSync('{}');
    File('${skins.path}/mint/img/leaf.png').writeAsStringSync('png');
    File('${skins.path}/mint/.DS_Store').writeAsStringSync('');
    Directory('${skins.path}/notes').createSync();
    File('${skins.path}/notes/README.md').writeAsStringSync('not a pack');
    File('${skins.path}/schema.json').writeAsStringSync('{}');
    final (out, assets) = await _bundle(skins: skins.path);
    addTearDown(() => Directory(out).deleteSync(recursive: true));
    expect(assets.toSet(), {builtinAsset('mint', 'skin.json'), builtinAsset('mint', 'img/leaf.png')});
    expect(builtinAsset('mint', 'img/leaf.png'), '$builtinRoot/mint~img~leaf.png');
    File('${skins.path}/mint/img/leaf.png').deleteSync();
    final r = await Process.run('sh', ['tool/bundle_skins.sh', out], environment: {'SKINS': skins.path});
    expect(r.exitCode, 0);
    expect(File('$out/mint~img~leaf.png').existsSync(), isFalse, reason: 'a removed file goes');
  });

  test('pubspec lists the one flat folder', () {
    expect(File('pubspec.yaml').readAsStringSync(), contains('    - $builtinRoot/\n'));
  });
}
