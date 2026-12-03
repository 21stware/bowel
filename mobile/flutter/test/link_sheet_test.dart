import 'dart:convert';

import 'package:bowel/app/i18n.dart';
import 'package:bowel/app/state.dart';
import 'package:bowel/pages/frame.dart';
import 'package:bowel/pages/providers.dart';
import 'package:bowel/pages/sheet.dart';
import 'package:bowel/ui/skin.dart';
import 'package:flutter/material.dart' show DefaultMaterialLocalizations, Material, MaterialType;
import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';

/// What addProvider was called with.
final _added = <String>[];

void _fakeCore() {
  TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(const MethodChannel('bowel/core'), (call) async {
    if (call.method != 'call') return null;
    final method = call.arguments['method'] as String;
    final args = jsonDecode(call.arguments['payload'] as String) as Map;
    switch (method) {
      case 'view':
        return jsonEncode({'vpn': 'off', 'mode': 'rule', 'nodes': <Map>[], 'providers': <Map>[], 'routes': <Map>[]});
      case 'addProvider':
        _added.add(args['input'] as String);
    }
    return 'null';
  });
}

Widget _host(AppState app) => Localizations(
      locale: const Locale('en'),
      delegates: const [DefaultMaterialLocalizations.delegate, DefaultWidgetsLocalizations.delegate],
      child: MediaQuery(
        data: const MediaQueryData(size: Size(360, 760)),
        child: Skin(
          look: Look.of('paper', false),
          child: Frame(
            data: const FrameData(top: 0, barInset: 0, nativeBar: false, homeIndicator: 0, form: WindowForm.phone),
            child: Navigator(
              onGenerateRoute: (_) => PageRouteBuilder<void>(
                pageBuilder: (_, _, _) => Material(
                  type: MaterialType.transparency,
                  child: AnimatedBuilder(animation: app, builder: (context, _) => SheetHost(app: app)),
                ),
              ),
            ),
          ),
        ),
      ),
    );

Future<void> _settle(WidgetTester tester) async {
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 600));
  await tester.pump(const Duration(milliseconds: 600));
}

Finder _inSheet(String text) => find.descendant(of: find.byType(SheetHost), matching: find.text(text));

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  const url = 'https://sub.example.com/api/v1/client/subscribe?token=secret';

  setUp(() {
    _added.clear();
    language = 'zh';
    _fakeCore();
  });

  testWidgets('a bowel:// link names its source and adds only once confirmed', (tester) async {
    tester.view.physicalSize = const Size(360, 760);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    final app = AppState();
    await app.attachCore();
    await tester.pumpWidget(_host(app));

    linkSheet(app, url, 'sub.example.com');
    await _settle(tester);
    expect(find.textContaining('sub.example.com'), findsOneWidget);
    expect(find.textContaining('secret'), findsNothing, reason: 'the token stays out of the sheet');
    await tester.tap(_inSheet('取消'));
    await _settle(tester);
    expect(app.sheet, isNull);
    expect(_added, isEmpty, reason: '取消 adds nothing');

    linkSheet(app, url, 'sub.example.com');
    await _settle(tester);
    expect(_added, isEmpty, reason: 'nothing is added before it is confirmed');
    await tester.tap(_inSheet(tr('添加', 'Add')));
    await _settle(tester);
    expect(_added, [url]);
    expect(app.tab, 2, reason: 'Provider shows what was added');
    await tester.pump(const Duration(seconds: 10)); // the 已添加 toast
  });
}
