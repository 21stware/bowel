import 'package:bowel/app/i18n.dart';
import 'package:bowel/app/state.dart';
import 'package:bowel/pages/frame.dart';
import 'package:bowel/pages/keep_alive.dart';
import 'package:bowel/pages/sheet.dart';
import 'package:bowel/ui/skin.dart';
import 'package:flutter/material.dart' show DefaultMaterialLocalizations, Material, MaterialType;
import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';

/// What the host says of the phone, and what the page asked of it.
Map _status = {};
final _calls = <String>[];
final _prefs = <Map>[];

void _fake() {
  final m = TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
  m.setMockMethodCallHandler(const MethodChannel('bowel/keepalive'), (call) async {
    _calls.add(call.method);
    return call.method == 'status' ? _status : true;
  });
  m.setMockMethodCallHandler(const MethodChannel('bowel/shell'), (call) async {
    if (call.method == 'setPref') _prefs.add(call.arguments as Map);
    return null;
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
                    builder: (context, _) => Stack(fit: StackFit.expand, children: [KeepAlivePage(app: app), SheetHost(app: app)]),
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
  await tester.pump(const Duration(milliseconds: 500));
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  setUp(() {
    language = 'zh';
    _status = {'batteryExempt': false, 'alwaysOn': null, 'autostart': true, 'vendor': 'xiaomi'};
    _calls.clear();
    _prefs.clear();
    _fake();
  });

  testWidgets('battery optimization not exempt reads as restricted, and a tap asks', (tester) async {
    await tester.pumpWidget(_host(AppState()));
    await _settle(tester);
    expect(_calls, contains('status'));
    expect(find.text('受限制'), findsOneWidget);
    expect(find.text('自启动与后台管理'), findsOneWidget);
    // Always-on is unknown until the VPN has run.
    expect(find.text('系统设置'), findsOneWidget);
    await tester.tap(find.text('电池优化'));
    await _settle(tester);
    expect(_calls, contains('requestBatteryExempt'));
    await tester.tap(find.text('自启动与后台管理'));
    await _settle(tester);
    expect(_calls, contains('openAutostart'));
  });

  testWidgets('exempt, always-on, and no autostart screen known', (tester) async {
    _status = {'batteryExempt': true, 'alwaysOn': true, 'autostart': false, 'vendor': 'google'};
    await tester.pumpWidget(_host(AppState()));
    await _settle(tester);
    expect(find.text('已允许后台运行'), findsOneWidget);
    expect(find.text('受限制'), findsNothing);
    expect(find.text('自启动与后台管理'), findsNothing);
    expect(find.text('已开启'), findsOneWidget);
  });

  testWidgets('the status is asked again when the app comes back', (tester) async {
    await tester.pumpWidget(_host(AppState()));
    await _settle(tester);
    expect(find.text('受限制'), findsOneWidget);
    _status = {..._status, 'batteryExempt': true};
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await _settle(tester);
    expect(find.text('已允许后台运行'), findsOneWidget);
  });

  testWidgets('restore after restart is on by default and saved as a preference', (tester) async {
    final app = AppState();
    await tester.pumpWidget(_host(app));
    await _settle(tester);
    expect(app.restoreOnBoot, isTrue);
    await tester.tap(find.bySemanticsLabel('开机后恢复 VPN'));
    await _settle(tester);
    expect(app.restoreOnBoot, isFalse);
    expect(_prefs, [
      {'key': 'restoreOnBoot', 'value': '0'},
    ]);
    expect(find.text('从最近任务中隐藏'), findsOneWidget);
  });
}
