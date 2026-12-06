import 'dart:convert';

import 'package:bowel/app/i18n.dart';
import 'package:bowel/app/sample.dart' show providers;
import 'package:bowel/app/state.dart';
import 'package:bowel/pages/frame.dart';
import 'package:bowel/pages/providers.dart';
import 'package:bowel/pages/sheet.dart';
import 'package:bowel/ui/atoms.dart';
import 'package:bowel/ui/skin.dart';
import 'package:flutter/material.dart' show DefaultMaterialLocalizations, Material, MaterialType;
import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';

/// The Providers in the core's order, which moveProvider changes as the
/// bridge's store does.
List<(String, String)> _order = [];
final _calls = <Map>[];
bool _refuse = false;

Map _view() => {
      'vpn': 'off',
      'mode': 'rule',
      'nodes': <Map>[],
      'providers': [
        for (final (id, name) in _order) {'id': id, 'name': name, 'kind': 'file', 'nodes': 0, 'enabled': true, 'updated': 0},
      ],
      'routes': <Map>[],
    };

Future<void> _push(WidgetTester tester) async {
  final msg = const StandardMethodCodec().encodeMethodCall(MethodCall('emit', {'name': 'view', 'payload': jsonEncode(_view())}));
  await tester.binding.defaultBinaryMessenger.handlePlatformMessage('bowel/core', msg, (_) {});
}

void _fakeCore() {
  TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(const MethodChannel('bowel/core'), (call) async {
    if (call.method != 'call') return null;
    final method = call.arguments['method'] as String;
    final args = jsonDecode(call.arguments['payload'] as String) as Map;
    switch (method) {
      case 'view':
        return jsonEncode(_view());
      case 'moveProvider':
        _calls.add(args);
        if (_refuse) throw PlatformException(code: 'err', message: 'no');
        final from = _order.indexWhere((p) => p.$1 == args['id']);
        final at = _order.indexWhere((p) => p.$1 == args['to']);
        final p = _order.removeAt(from);
        _order.insert(at, p);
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
                  child: AnimatedBuilder(
                    animation: app,
                    builder: (context, _) => Stack(fit: StackFit.expand, children: [ProvidersPage(app: app), SheetHost(app: app)]),
                  ),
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

/// The 上移 or 下移 of id's row in the sheet.
Finder _arrow(String id, String label) => find.descendant(
      of: find.descendant(of: find.byType(SheetHost), matching: find.byKey(ValueKey(id))),
      matching: find.byWidgetPredicate((w) => w is Tap && w.label == label),
    );

Tap _tap(WidgetTester tester, Finder f) => tester.widget<Tap>(f);

List<String> _shown() => [for (final p in providers) p.id];

/// Opens 服务商 B and, from its 更多, 调整顺序.
Future<AppState> _openSheet(WidgetTester tester) async {
  final app = AppState();
  await app.attachCore();
  await tester.pumpWidget(_host(app));
  await _settle(tester);
  await tester.tap(find.text('服务商 B').first);
  await _settle(tester);
  expect(app.openProvider, 1);
  await tester.tap(find.text(tr('更多', 'More')));
  await _settle(tester);
  await tester.tap(find.text(tr('调整顺序', 'Reorder')).first);
  await _settle(tester);
  return app;
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  setUp(() {
    _order = [('p1', '服务商 A'), ('p2', '服务商 B'), ('p3', '服务商 C')];
    _calls.clear();
    _refuse = false;
    language = 'zh';
    _fakeCore();
  });

  testWidgets('a Provider moves up and down from 调整顺序, and the open one stays open', (tester) async {
    tester.view.physicalSize = const Size(360, 760);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    final app = await _openSheet(tester);

    expect(_tap(tester, _arrow('p1', '上移')).onTap, isNull, reason: 'the first has no place above');
    expect(_tap(tester, _arrow('p3', '下移')).onTap, isNull, reason: 'the last has none below');

    await tester.tap(_arrow('p2', '上移'));
    await _settle(tester);
    expect(_calls.single, {'id': 'p2', 'to': 'p1'});
    expect(_shown(), ['p2', 'p1', 'p3'], reason: 'the list moves at once');
    expect(app.openProvider, 0, reason: '服务商 B is still the open one');
    expect(app.sheet, isNotNull, reason: 'the sheet stays for another move');

    await _push(tester);
    await _settle(tester);
    expect(_shown(), ['p2', 'p1', 'p3']);
    expect(app.openProvider, 0);

    await tester.tap(_arrow('p2', '下移'));
    await _settle(tester);
    await tester.tap(_arrow('p2', '下移'));
    await _settle(tester);
    expect(_calls.skip(1), [
      {'id': 'p2', 'to': 'p1'},
      {'id': 'p2', 'to': 'p3'},
    ]);
    expect(_shown(), ['p1', 'p3', 'p2']);
    expect(app.openProvider, 2);
  });

  testWidgets('a move the core refuses puts the list back', (tester) async {
    tester.view.physicalSize = const Size(360, 760);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    final app = await _openSheet(tester);
    _refuse = true;
    await tester.tap(_arrow('p3', '上移'));
    await _settle(tester);
    expect(_calls.single, {'id': 'p3', 'to': 'p2'});
    expect(_shown(), ['p1', 'p2', 'p3']);
    expect(app.openProvider, 1);
    await tester.pump(const Duration(seconds: 6)); // let the toast's timer end
  });

  testWidgets('with one Provider there is nothing to reorder', (tester) async {
    _order = [('p1', '服务商 A')];
    final app = AppState();
    await app.attachCore();
    await tester.pumpWidget(_host(app));
    await _settle(tester);
    await tester.tap(find.text('服务商 A').first);
    await _settle(tester);
    await tester.tap(find.text('更多'));
    await _settle(tester);
    expect(find.text('调整顺序'), findsNothing);
  });

  for (final lang in ['zh', 'en', 'ja', 'zh-Hant']) {
    testWidgets('$lang: the order sheet fits a narrow phone', (tester) async {
      tester.view.physicalSize = const Size(320, 640);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      addTearDown(() => language = 'zh');
      _order = [for (var i = 0; i < 12; i++) ('p$i', '一个名字特别特别长的服务商 · 第 $i 个订阅 · 美国 洛杉矶 CN2 GIA')];
      _order[1] = ('p1', '服务商 B');
      language = lang;
      await _openSheet(tester);
      expect(_arrow('p0', tr('上移', 'Move up')), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  }
}
