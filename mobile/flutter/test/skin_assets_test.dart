import 'dart:io';

import 'package:bowel/skin/registry.dart';
import 'package:flutter_test/flutter_test.dart';

/// Flutter bundles only the folders pubspec.yaml lists, not what's under
/// them; every pack in skins/ must be listed to ship with the app.
void main() {
  test('every pack in skins/ is a built-in the app bundles', () {
    final pubspec = File('pubspec.yaml').readAsStringSync();
    final packs = [
      for (final d in Directory(builtinRoot).listSync().whereType<Directory>())
        if (File('${d.path}/skin.json').existsSync()) d.path.split('/').last,
    ];
    expect(packs, isNotEmpty);
    for (final id in packs) {
      expect(pubspec, contains('    - $builtinRoot/$id/\n'), reason: 'pubspec.yaml lists no $builtinRoot/$id/');
      expect(SkinRegistry.instance.ids, contains(id), reason: '$id did not load: ${SkinRegistry.instance.errors}');
    }
  });
}
