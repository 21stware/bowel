import 'dart:async';

import 'package:bowel/skin/registry.dart';
import 'package:flutter_test/flutter_test.dart';

/// Every test draws with the built-in skin packs, as the app does.
Future<void> testExecutable(FutureOr<void> Function() testMain) async {
  TestWidgetsFlutterBinding.ensureInitialized();
  await SkinRegistry.instance.loadBuiltin();
  await testMain();
}
