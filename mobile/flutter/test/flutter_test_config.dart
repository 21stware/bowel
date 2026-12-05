import 'dart:async';

import 'package:bowel/skin/registry.dart';
import 'package:flutter_test/flutter_test.dart';

/// Every test draws with the built-in skin packs, as the app does: the ones
/// in the repository's skins/, which the app's build bundles
/// (tool/bundle_skins.sh; test/skin_assets_test.dart loads them that way).
Future<void> testExecutable(FutureOr<void> Function() testMain) async {
  TestWidgetsFlutterBinding.ensureInitialized();
  SkinRegistry.instance.loadBuiltinFrom('../../skins');
  await testMain();
}
