import 'dart:convert';
import 'dart:io';
import 'dart:ui' as ui;

import 'package:bowel/app/i18n.dart';
import 'package:bowel/app/nearby.dart';
import 'package:bowel/app/shell.dart';
import 'package:bowel/app/state.dart';
import 'package:bowel/pages/frame.dart';
import 'package:bowel/pages/nearby.dart';
import 'package:bowel/pages/sheet.dart';
import 'package:bowel/ui/skin.dart';
import 'package:flutter/material.dart' show DefaultMaterialLocalizations, Material, MaterialType;
import 'package:flutter/rendering.dart';
import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';

import 'real_font.dart';

// 附近的 Bowel on a phone and on a TV, and the sheet an offer brings up.

final _calls = <(String, Map)>[];

void _mock() {
  _calls.clear();
  final m = TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
  m.setMockMethodCallHandler(const MethodChannel('bowel/core'), (call) async {
    if (call.method != 'call') return null;
    final a = call.arguments as Map;
    final method = a['method'] as String;
    final args = jsonDecode(a['payload'] as String) as Map;
    _calls.add((method, args));
    if (method == 'qr') {
      // a stand-in pattern: the page only lays the code out
      return jsonEncode({'rows': [for (var y = 0; y < 29; y++) List.generate(29, (x) => (x * 7 + y * 3) % 5 < 2 || (x < 7 && y < 7) ? '1' : '0').join()]});
    }
    return 'null';
  });
  m.setMockMethodCallHandler(const MethodChannel('bowel/nearby'), (call) async => call.method == 'wifi' ? 'Home-5G' : null);
  addTearDown(() {
    m.setMockMethodCallHandler(const MethodChannel('bowel/core'), null);
    m.setMockMethodCallHandler(const MethodChannel('bowel/nearby'), null);
  });
}

void _fixture() {
  final n = Nearby.instance
    ..started = false
    ..id = 'me'
    ..name = '客厅电视'
    ..port = 7901
    ..wifi = 'Home-5G'
    ..lan = '192.168.1.x'
    ..addr = '192.168.1.23:7901'
    ..searched = true
    ..searching = false
    ..sending = null
    ..offer = null
    ..found = const [
      NearbyDevice(id: 'mac', name: "oboo's MacBook Pro", kind: 'mac', addr: '192.168.1.20:7901'),
      NearbyDevice(id: 'ph', name: 'Pixel 9', kind: 'android', addr: '192.168.1.31:7901'),
    ];
  n.onSay = null;
}

final _shot = GlobalKey();

Widget _host(AppState app, Size size, Widget page) => Localizations(
      locale: const Locale('en'),
      delegates: const [DefaultMaterialLocalizations.delegate, DefaultWidgetsLocalizations.delegate],
      child: MediaQuery(
        data: MediaQueryData(size: size),
        child: Skin(
          look: Look.of('paper', false),
          child: RepaintBoundary(
            key: _shot,
            child: Frame(
              data: FrameData(top: 0, barInset: 0, nativeBar: false, homeIndicator: 0, form: windowFormOf(size)),
              child: Navigator(
                onGenerateRoute: (_) => PageRouteBuilder<void>(
                  pageBuilder: (_, _, _) => Material(
                    type: MaterialType.transparency,
                    child: AnimatedBuilder(animation: app, builder: (context, _) => Stack(fit: StackFit.expand, children: [page, SheetHost(app: app)])),
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );

Future<void> _settle(WidgetTester t) async {
  for (var i = 0; i < 8; i++) {
    await t.pump(const Duration(milliseconds: 100));
  }
}

/// Saves the frame when BOWEL_SHOTS names a folder.
Future<void> _save(WidgetTester t, String name) async {
  final dir = Platform.environment['BOWEL_SHOTS'];
  if (dir == null || dir.isEmpty) return;
  await t.runAsync(() async {
    final b = _shot.currentContext!.findRenderObject()! as RenderRepaintBoundary;
    final img = await b.toImage();
    final png = await img.toByteData(format: ui.ImageByteFormat.png);
    File('$dir/$name.png').writeAsBytesSync(png!.buffer.asUint8List());
  });
}

void main() {
  setUpAll(loadSystemFont);
  tearDown(() {
    Shell.instance.resetDevice();
    language = 'zh';
  });

  for (final lang in ['zh', 'en']) {
    testWidgets('a phone sends, by the list or a scan ($lang)', (t) async {
      language = lang;
      _mock();
      _fixture();
      Nearby.instance.name = 'Pixel 9 Pro';
      const size = Size(400, 860);
      t.view.physicalSize = size;
      t.view.devicePixelRatio = 1;
      addTearDown(t.view.reset);
      final app = AppState();
      await t.pumpWidget(_host(app, size, NearbyPage(app: app)));
      await _settle(t);
      for (final w in ["oboo's MacBook Pro", 'Pixel 9', tr('扫码发送', 'Scan to send'), tr('直接输入地址', 'Send to an address'), 'Pixel 9 Pro', 'Home-5G']) {
        expect(find.text(w), findsWidgets, reason: w);
      }
      await _save(t, 'nearby-phone-$lang');
      await t.tap(find.text("oboo's MacBook Pro"));
      await _settle(t);
      expect(_calls.where((c) => c.$1 == 'nearbySend').single.$2, {'host': '192.168.1.20:7901', 'via': 'list', 'name': "oboo's MacBook Pro"});
      expect(find.text(tr('已发给 {0}，等对方确认', 'Sent to {0}, waiting for them to confirm', ["oboo's MacBook Pro"])), findsOneWidget);
      await _save(t, 'nearby-phone-waiting-$lang');
      // what came of it ends the wait
      Nearby.instance.event('nearbySent', {'to': "oboo's MacBook Pro", 'answer': 'merge'});
      await _settle(t);
      expect(Nearby.instance.sending, isNull);
      await t.pumpWidget(const SizedBox());
    });

    testWidgets('a TV shows its code first, who to share with below ($lang)', (t) async {
      language = lang;
      _mock();
      _fixture();
      Shell.instance.tv = true;
      const size = Size(960, 540);
      t.view.physicalSize = size;
      t.view.devicePixelRatio = 1;
      addTearDown(t.view.reset);
      final app = AppState();
      await t.pumpWidget(_host(app, size, NearbyPage(app: app)));
      await _settle(t);
      expect(find.text(tr('用装了 Bowel、连着同一 Wi-Fi 的手机扫码', 'Scan with a phone that has Bowel, on the same Wi-Fi')), findsOneWidget);
      expect(find.text(tr('分享给别人', 'Share with others')), findsOneWidget);
      expect(find.text('Home-5G'), findsOneWidget);
      // the code is for this TV's own address
      expect(_calls.where((c) => c.$1 == 'qr').last.$2['input'], startsWith('https://bowel.dev/s#'));
      await _save(t, 'nearby-tv-$lang');
      await t.pumpWidget(const SizedBox());
    });
  }

  testWidgets('an offer: overwrite, merge, or turned down by closing', (t) async {
    for (final (pick, want) in [('覆盖', 'overwrite'), ('', 'merge'), ('close', 'reject')]) {
      _mock();
      _fixture();
      Shell.instance.tv = true;
      const size = Size(960, 540);
      t.view.physicalSize = size;
      t.view.devicePixelRatio = 1;
      addTearDown(t.view.reset);
      final app = AppState();
      await t.pumpWidget(_host(app, size, const SizedBox.expand()));
      Nearby.instance.event('nearbyOffer', {
        'id': 'o1',
        'via': 'qr',
        'from': {'name': 'oboo 的 iPhone', 'kind': 'ios', 'addr': '192.168.1.31'},
        'summary': {'providers': ['A', 'B', 'C'], 'new': 2, 'rules': 14, 'ruleSets': 3},
      });
      nearbyOfferSheet(app, Nearby.instance.offer!);
      await _settle(t);
      expect(find.text('oboo 的 iPhone'), findsOneWidget);
      expect(find.text('3 个 · 2 个你没有'), findsOneWidget);
      if (pick == '') await _save(t, 'nearby-tv-offer');
      if (pick == 'close') {
        app.closeSheet();
      } else {
        if (pick.isNotEmpty) await t.tap(find.text(pick));
        await t.pump();
        await t.tap(find.text('接收'));
      }
      await _settle(t);
      expect(_calls.where((c) => c.$1 == 'nearbyAnswer').single.$2, {'id': 'o1', 'op': want}, reason: pick);
      expect(app.sheet, isNull);
      await t.pumpWidget(const SizedBox());
    }
  });
}
