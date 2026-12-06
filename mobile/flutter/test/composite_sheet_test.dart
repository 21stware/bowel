import 'dart:convert';

import 'package:bowel/app/i18n.dart';
import 'package:bowel/app/state.dart';
import 'package:bowel/pages/composite.dart';
import 'package:bowel/pages/frame.dart';
import 'package:bowel/pages/providers.dart';
import 'package:bowel/pages/sheet.dart';
import 'package:bowel/ui/skin.dart';
import 'package:flutter/material.dart' show DefaultMaterialLocalizations, Material, MaterialType;
import 'package:flutter/rendering.dart' show RenderClipRect, RenderViewportBase;
import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';

// The core's separator between a node's name and its Provider's id (core.NodeSep).
const _sep = '​‹';

Map _node(String name, String provider, String providerName) => {
      'name': '$name$_sep$provider',
      'display': name,
      'provider': provider,
      'providerName': providerName,
      'type': 'ss',
      'delay': 120,
      'tested': true,
      'where': {'country': 'JP', 'city': ''},
      'source': '按名称',
      'h': [120],
    };

final _calls = <(String, Map)>[];

/// Whether the view has the composite node c1, landing 家宽 through 服务商 A.
bool _withComposite = false;

/// What addComposite answers: null for done, or why not.
String? _refuse;

Map _view() => {
      'vpn': 'on',
      'mode': 'rule',
      'nodes': [
        _node('东京 01', 'p1', '服务商 A'),
        _node('香港 02', 'p1', '服务商 A'),
        if (_withComposite) _node('家宽', 'c1', '家宽'),
      ],
      'providers': [
        {'id': 'p1', 'name': '服务商 A', 'kind': 'subscription', 'nodes': 2, 'enabled': true, 'updated': 0},
        if (_withComposite)
          {
            'id': 'c1',
            'name': '家宽',
            'kind': 'composite',
            'nodes': 1,
            'enabled': true,
            'updated': 0,
            'chain': {'landing': '家宽', 'landingKind': 'ss', 'entryFrom': 'p1', 'entryName': '服务商 A', 'now': '东京 01'},
          },
      ],
      'routes': <Map>[],
    };

const _segments = [
  {
    'id': 'p1',
    'name': '服务商 A',
    'subscription': true,
    'nodes': [
      {'name': '东京 01', 'display': '东京 01', 'type': 'ss', 'udp': true},
      {'name': '香港 02', 'display': '香港 02', 'type': 'ss', 'udp': false},
    ],
  },
];

void _fakeCore() {
  TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(const MethodChannel('bowel/core'), (call) async {
    if (call.method != 'call') return null;
    final method = call.arguments['method'] as String;
    final args = jsonDecode(call.arguments['payload'] as String) as Map;
    switch (method) {
      case 'view':
        return jsonEncode(_view());
      case 'segments':
        return jsonEncode(_segments);
      case 'addComposite':
        _calls.add((method, args));
        if (_refuse != null) throw PlatformException(code: 'go', message: _refuse);
        return jsonEncode({'id': 'c1'});
      case 'editComposite':
        _calls.add((method, args));
        return 'null';
    }
    return 'null';
  });
}

Widget _host(AppState app, {double keyboard = 0}) => Localizations(
      locale: const Locale('en'),
      delegates: const [DefaultMaterialLocalizations.delegate, DefaultWidgetsLocalizations.delegate],
      child: MediaQuery(
        data: MediaQueryData(size: const Size(360, 760), viewInsets: EdgeInsets.only(bottom: keyboard)),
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

/// The text field in the sheet, not the add bar's.
Finder get _field => find.descendant(of: find.byType(SheetHost), matching: find.byType(EditableText));

/// Taps the sheet's row that says text, scrolled to first: on a narrow
/// phone the form scrolls.
Future<void> _tapRow(WidgetTester tester, String text) async {
  await tester.scrollUntilVisible(find.text(text), 80, scrollable: find.descendant(of: find.byType(SheetHost), matching: find.byType(Scrollable)).first);
  await tester.ensureVisible(find.text(text));
  await _settle(tester);
  await tester.tap(find.text(text));
  await _settle(tester);
}

/// What the sheet says text in, not the page under it.
Finder _inSheet(String text) => find.descendant(of: find.byType(SheetHost), matching: find.text(text));

Future<void> _settle(WidgetTester tester) async {
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 600));
  await tester.pump(const Duration(milliseconds: 600));
}

Future<AppState> _open(WidgetTester tester, {Size size = const Size(360, 760), double keyboard = 0}) async {
  tester.view.physicalSize = size;
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  final app = AppState();
  await app.attachCore();
  await tester.pumpWidget(_host(app, keyboard: keyboard));
  await _settle(tester);
  return app;
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  setUp(() {
    _calls.clear();
    _withComposite = false;
    _refuse = null;
    language = 'zh';
    _fakeCore();
  });

  testWidgets('a composite node is made of a pasted landing and a fixed entry', (tester) async {
    final app = await _open(tester);
    compositeSheet(app);
    await _settle(tester);
    expect(find.text('新建复合节点'), findsOneWidget);
    expect(find.text('服务商 A'), findsWidgets, reason: 'the first subscription is the entry');
    expect(find.text('自动选最快的节点（推荐）'), findsOneWidget);

    await tester.enterText(_field, 'ss://YWVzLTEyOC1nY206eA==@192.0.2.9:8388#家宽');
    await _tapRow(tester, '入口节点');
    await tester.tap(_inSheet('香港 02'));
    await _settle(tester);
    expect(find.text('这个入口不支持 UDP：游戏、语音通话这类 UDP 流量会走不通'), findsOneWidget);
    expect(find.text('ss://YWVzLTEyOC1nY206eA==@192.0.2.9:8388#家宽'), findsOneWidget, reason: 'what was typed survives a pick');

    await tester.tap(find.text('创建'));
    await _settle(tester);
    expect(_calls.single.$1, 'addComposite');
    expect(_calls.single.$2, {
      'chain': {'landingFrom': '', 'landing': '', 'entryFrom': 'p1', 'entry': '香港 02'},
      'input': 'ss://YWVzLTEyOC1nY206eA==@192.0.2.9:8388#家宽',
    });
    expect(app.sheet, isNull);
    await tester.pump(const Duration(seconds: 6)); // let the toast's timer end
  });

  testWidgets('a landing from a provider takes its node, and a refusal stays in the form', (tester) async {
    _refuse = '入口和落地不能是同一个节点';
    final app = await _open(tester);
    compositeSheet(app);
    await _settle(tester);
    await _tapRow(tester, '落地从哪来');
    await tester.tap(_inSheet('服务商 A'));
    await _settle(tester);
    expect(find.text('落地节点'), findsOneWidget);
    expect(_field, findsNothing);

    await tester.tap(find.text('创建'));
    await _settle(tester);
    expect(_calls.single.$2['chain'], {'landingFrom': 'p1', 'landing': '东京 01', 'entryFrom': 'p1', 'entry': ''});
    expect(find.text('入口和落地不能是同一个节点'), findsOneWidget);
    expect(app.sheet, isNotNull);
  });

  testWidgets("a composite node's row says what it is made of, and its node changes it", (tester) async {
    _withComposite = true;
    final app = await _open(tester);
    await tester.tap(find.text('家宽').first);
    await _settle(tester);
    expect(find.text('入口 服务商 A · 自动最快 → 落地 家宽'), findsOneWidget);
    expect(find.text('当前入口 · 东京 01'), findsOneWidget);

    await tester.tap(find.text('家宽').last);
    await _settle(tester);
    expect(find.text('修改复合节点'), findsOneWidget);
    expect(find.text('移除这个节点'), findsNothing);
    expect(find.text('留空就用原来的链接'), findsOneWidget);

    await tester.tap(find.text('保存'));
    await _settle(tester);
    expect(_calls.single.$1, 'editComposite');
    expect(_calls.single.$2, {
      'id': 'c1',
      'chain': {'landingFrom': '', 'landing': '', 'entryFrom': 'p1', 'entry': ''},
      'input': '',
    });
    expect(app.sheet, isNull);
    await tester.pump(const Duration(seconds: 6));
  });

  testWidgets('with the keyboard up, what scrolls goes under the title, not over it', (tester) async {
    final app = await _open(tester, keyboard: 330);
    compositeSheet(app);
    await _settle(tester);
    final title = tester.getRect(find.text('新建复合节点'));
    final about = find.textContaining('先连上入口');
    await tester.drag(find.descendant(of: find.byType(SheetHost), matching: find.byType(Scrollable)).first, const Offset(0, -60));
    await _settle(tester);
    expect(tester.getRect(about).top, lessThan(title.bottom), reason: 'the description has scrolled up to the title');

    // What paints the description is cut off where the list begins.
    Rect? clip;
    RenderObject? r = tester.renderObject(about);
    while (r != null && clip == null) {
      if (r is RenderClipRect) {
        final box = r;
        final local = box.clipper?.getClip(box.size) ?? Offset.zero & box.size;
        clip = local.shift(box.localToGlobal(Offset.zero));
      } else if (r is RenderViewportBase && r.clipBehavior != Clip.none) {
        clip = r.localToGlobal(Offset.zero) & r.size;
      }
      r = r.parent;
    }
    expect(clip, isNotNull, reason: 'nothing clips the scrolled form');
    expect(clip!.top, greaterThanOrEqualTo(title.bottom - .5));
    expect(tester.takeException(), isNull);
  });

  for (final lang in ['zh', 'en', 'ja', 'zh-Hant']) {
    testWidgets('$lang: the form and its picks fit a narrow phone', (tester) async {
      addTearDown(() => language = 'zh');
      final app = await _open(tester, size: const Size(320, 640));
      language = lang;
      compositeSheet(app);
      await _settle(tester);
      expect(find.text(tr('新建复合节点', 'New composite node')), findsOneWidget);
      await _tapRow(tester, tr('入口节点', 'Entry node'));
      expect(_inSheet('香港 02'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  }
}
