import 'dart:async';
import 'dart:convert';

import 'package:bowel/app/i18n.dart';
import 'package:bowel/app/state.dart';
import 'package:bowel/pages/frame.dart';
import 'package:bowel/pages/lan.dart';
import 'package:bowel/pages/sheet.dart';
import 'package:bowel/ui/atoms.dart';
import 'package:bowel/ui/skin.dart';
import 'package:flutter/material.dart' show DefaultMaterialLocalizations, Material, MaterialType;
import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';

final _calls = <(String, Map)>[];
List<String> _auth = [];
String? _refuse;
Completer<void>? _pendingSave;

void _fakeCore() {
  TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(const MethodChannel('bowel/core'), (call) async {
    if (call.method != 'call') return null;
    final method = call.arguments['method'] as String;
    final args = jsonDecode(call.arguments['payload'] as String) as Map;
    switch (method) {
      case 'view':
        return jsonEncode({'vpn': 'on', 'mode': 'rule', 'nodes': <Map>[], 'providers': <Map>[], 'routes': <Map>[]});
      case 'settings':
        return jsonEncode({
          'allowLan': true,
          'mixedPort': 7899,
          'authentication': _auth,
          'lanAllowedIps': ['192.168.0.0/16'],
        });
      case 'setLanLogin':
        _calls.add((method, args));
        if (_pendingSave != null) await _pendingSave!.future;
        if (_refuse != null) throw PlatformException(code: 'go', message: _refuse);
        _auth[0] = '${args['user']}:${args['password']}';
        return 'null';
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
                    builder: (context, _) => Stack(fit: StackFit.expand, children: [LanPage(app: app), SheetHost(app: app)]),
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );

Finder get _sheetFields => find.descendant(of: find.byType(SheetHost), matching: find.byType(EditableText));
Finder _inSheet(String text) => find.descendant(of: find.byType(SheetHost), matching: find.text(text));

Future<void> _settle(WidgetTester tester) async {
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 600));
  await tester.pump(const Duration(milliseconds: 600));
}

Future<AppState> _open(WidgetTester tester) async {
  tester.view.physicalSize = const Size(360, 760);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  final app = AppState();
  await app.attachCore();
  await tester.pumpWidget(_host(app));
  await _settle(tester);
  return app;
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  setUp(() {
    _calls.clear();
    _auth = ['bowel:abcdefghij', 'guest:guestpw'];
    _refuse = null;
    _pendingSave = null;
    language = 'zh';
    _fakeCore();
  });
  test('interfaces are named for the network a computer reaches the phone on', () {
    expect(lanKind('wlan0', '192.168.1.23'), 'wifi');
    expect(lanKind('wlan0', '192.168.43.1'), 'hotspot'); // the classic hotspot network on the one radio
    expect(lanKind('wlan1', '10.75.120.1'), 'hotspot');
    expect(lanKind('ap0', '192.168.225.1'), 'hotspot');
    expect(lanKind('swlan0', '192.168.43.1'), 'hotspot');
    expect(lanKind('rndis0', '192.168.42.129'), 'usb');
    expect(lanKind('bt-pan', '192.168.44.1'), 'bluetooth');
    expect(lanKind('eth0', '192.168.0.5'), 'ethernet');
    for (final none in ['tun0', 'rmnet_data0', 'ccmni1', 'lo', 'dummy0', 'p2p0', 'v4-rmnet_data0']) {
      expect(lanKind(none, '10.0.0.2'), isNull, reason: none);
    }
  });

  test('only a LAN\'s addresses are offered', () {
    for (final ip in ['10.1.2.3', '172.16.0.1', '172.31.255.1', '192.168.43.1']) {
      expect(lanPrivate(ip), isTrue, reason: ip);
    }
    for (final ip in ['172.32.0.1', '198.18.0.1', '100.64.1.2', '8.8.8.8', 'fe80::1', '']) {
      expect(lanPrivate(ip), isFalse, reason: ip);
    }
  });

  test('lanLogin reads the first account and preserves colons in the password', () {
    expect(lanLogin(const []), (user: '', pass: ''));
    expect(lanLogin(const ['bowel:abc1234567']), (user: 'bowel', pass: 'abc1234567'));
    expect(lanLogin(const ['alice:my:pass:123', 'guest:other']), (user: 'alice', pass: 'my:pass:123'));
  });

  testWidgets('LAN login sheet masks password and saves user name and password together', (tester) async {
    final app = await _open(tester);
    expect(find.byType(Toggle), findsOneWidget);
    expect(find.text('bowel'), findsOneWidget);
    expect(find.text('abcdefghij'), findsOneWidget);

    await tester.ensureVisible(find.text('修改用户名和密码'));
    await tester.tap(find.text('修改用户名和密码'));
    await _settle(tester);
    expect(_sheetFields, findsNWidgets(2));
    expect(tester.widget<EditableText>(_sheetFields.at(0)).obscureText, isFalse);
    expect(tester.widget<EditableText>(_sheetFields.at(1)).obscureText, isTrue);

    await tester.enterText(_sheetFields.at(0), 'alice');
    await tester.enterText(_sheetFields.at(1), 'my:secret');
    final password = tester.widget<EditableText>(_sheetFields.last);
    final selection = password.controller.selection;
    for (final show in [true, false]) {
      await tester.tap(find.bySemanticsLabel(show ? '显示密码' : '隐藏密码'));
      await tester.pump();
      final field = tester.widget<EditableText>(_sheetFields.last);
      expect(field.obscureText, !show);
      expect(field.focusNode.hasFocus, isTrue);
      expect(field.controller.text, 'my:secret');
      expect(field.controller.selection, selection);
    }
    await tester.tap(_inSheet('保存'));
    await _settle(tester);

    expect(_calls.single.$1, 'setLanLogin');
    expect(_calls.single.$2, {'user': 'alice', 'password': 'my:secret'});
    expect(app.sheet, isNull);
    expect(find.text('alice'), findsOneWidget);
    expect(find.text('my:secret'), findsOneWidget);
    expect(_auth, ['alice:my:secret', 'guest:guestpw']);
    await tester.pump(const Duration(seconds: 3));
  });

  testWidgets('a refused LAN login stays in the sheet and succeeds after fixing and retrying', (tester) async {
    _refuse = '用户名不能包含冒号';
    final app = await _open(tester);
    await tester.ensureVisible(find.text('修改用户名和密码'));
    await tester.tap(find.text('修改用户名和密码'));
    await _settle(tester);

    await tester.enterText(_sheetFields.at(0), 'a:b');
    await tester.enterText(_sheetFields.at(1), 'secret');
    await tester.tap(_inSheet('保存'));
    await _settle(tester);

    expect(_calls.length, 1);
    expect(_calls.last.$1, 'setLanLogin');
    expect(app.sheet, isNotNull);
    expect(_inSheet('用户名不能包含冒号'), findsOneWidget);
    expect(find.text('bowel'), findsOneWidget);
    expect(find.text('abcdefghij'), findsOneWidget);

    _refuse = null;
    await tester.enterText(_sheetFields.at(0), 'alice');
    await tester.tap(_inSheet('保存'));
    await _settle(tester);

    expect(_calls.length, 2);
    expect(_calls.last.$2, {'user': 'alice', 'password': 'secret'});
    expect(app.sheet, isNull);
    expect(find.text('alice'), findsOneWidget);
    expect(find.text('secret'), findsOneWidget);
    expect(_auth, ['alice:secret', 'guest:guestpw']);
    await tester.pump(const Duration(seconds: 3));
  });

  testWidgets('closing the sheet or page during an in-flight save does not close a newer sheet or throw', (tester) async {
    final firstSave = Completer<void>();
    _pendingSave = firstSave;
    final app = await _open(tester);
    await tester.ensureVisible(find.text('修改用户名和密码'));
    await tester.tap(find.text('修改用户名和密码'));
    await _settle(tester);

    await tester.enterText(_sheetFields.at(0), 'alice');
    await tester.enterText(_sheetFields.at(1), 'secret');
    await tester.tap(_inSheet('保存'));
    await tester.pump();

    // Dismiss the saving sheet and open a new sheet while the old sheet is still fading out.
    app.closeSheet();
    confirmSheet(app, '换一个密码', '换', () {});
    await tester.pump(const Duration(milliseconds: 50));

    firstSave.complete();
    await _settle(tester);

    expect(tester.takeException(), isNull);
    expect(app.sheet, isNotNull);
    expect(_inSheet('换一个密码'), findsOneWidget);
    expect(find.text('alice'), findsOneWidget);
    expect(find.text('secret'), findsOneWidget);

    // Dismiss the page and sheet while another save is in flight.
    app.closeSheet();
    await _settle(tester);
    final secondSave = Completer<void>();
    _pendingSave = secondSave;
    await tester.ensureVisible(find.text('修改用户名和密码'));
    await tester.tap(find.text('修改用户名和密码'));
    await _settle(tester);

    await tester.enterText(_sheetFields.at(0), 'bob');
    await tester.enterText(_sheetFields.at(1), 'secret2');
    await tester.tap(_inSheet('保存'));
    await tester.pump();

    app.closeSheet();
    await tester.pumpWidget(const SizedBox.shrink());
    secondSave.complete();
    await tester.pump();
    await tester.pump(const Duration(seconds: 3));

    expect(tester.takeException(), isNull);
  });
}
