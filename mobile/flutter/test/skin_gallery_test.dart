import 'dart:convert';
import 'dart:io';

import 'package:bowel/app/i18n.dart';
import 'package:bowel/app/state.dart';
import 'package:bowel/pages/frame.dart';
import 'package:bowel/pages/sheet.dart';
import 'package:bowel/pages/skins.dart';
import 'package:bowel/skin/gallery.dart';
import 'package:bowel/skin/registry.dart';
import 'package:bowel/ui/skin.dart';
import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';

/// The bridge's skins.* calls (mobile/bridge/skins.go), over a folder: an
/// index of [offer], and install/remove that unpack and delete packs as
/// the bridge does, from paper's skin.json under a new id and version.
class _Bridge implements SkinBridge {
  _Bridge(this.folder);
  final String? folder;
  final calls = <String, SkinCall>{};
  List<Map<String, Object?>> offer = [];
  Object? fail;

  @override
  Future<String?> dir() async => folder;

  SkinCall _note(String method, SkinCall c) {
    calls[method] = c;
    if (fail != null) throw fail!;
    return c;
  }

  @override
  Future<List<GalleryPack>> index(SkinCall c) async {
    _note('skins.index', c);
    return [for (final p in offer) GalleryPack(p.cast<String, dynamic>())];
  }

  @override
  Future<String> install(SkinCall c) async {
    _note('skins.install', c);
    final e = offer.firstWhere((p) => p['id'] == c.id);
    final d = Directory('$folder/${c.id}')..createSync(recursive: true);
    final json = jsonDecode(File('../../skins/paper/skin.json').readAsStringSync()) as Map<String, dynamic>;
    json['id'] = c.id;
    json['version'] = e['version'];
    json['names'] = e['names'];
    File('${d.path}/skin.json').writeAsStringSync(jsonEncode(json));
    return d.path;
  }

  @override
  Future<void> remove(SkinCall c) async {
    _note('skins.remove', c);
    Directory('$folder/${c.id}').deleteSync(recursive: true);
  }
}

Map<String, Object?> _entry(String id, String version, String state, {String installed = ''}) => {
      'id': id,
      'version': version,
      'minApp': '0.1.0',
      'names': {'zh': id, 'en': id[0].toUpperCase() + id.substring(1)},
      'notes': {'en': 'A test pack'},
      'accent': '#2a7d4f',
      'light': true,
      'zipSize': 4096,
      'state': state,
      'installed': installed,
      'previewUrls': <String, String>{},
    };

Widget _host(AppState app, SkinGallery g) => Localizations(
      locale: const Locale('en'),
      delegates: const [DefaultWidgetsLocalizations.delegate],
      child: MediaQuery(
        data: const MediaQueryData(size: Size(390, 1600)),
        child: Skin(
          look: Look.of('paper', false),
          child: Frame(
            data: const FrameData(top: 0, barInset: 0, nativeBar: false, homeIndicator: 0, form: WindowForm.phone),
            child: Navigator(
              onGenerateRoute: (_) => PageRouteBuilder<void>(
                pageBuilder: (_, _, _) => AnimatedBuilder(
                  animation: app,
                  builder: (context, _) => Stack(fit: StackFit.expand, children: [SkinGalleryPage(app: app, gallery: g), SheetHost(app: app)]),
                ),
              ),
            ),
          ),
        ),
      ),
    );

/// A phone-sized test window, for taps to land where the page draws.
void _phone(WidgetTester tester) {
  tester.view
    ..physicalSize = const Size(390, 1600)
    ..devicePixelRatio = 1;
  addTearDown(tester.view.reset);
}

/// Lets real time pass (the fake bridge touches files) and pumps, until
/// [done] holds.
Future<void> _until(WidgetTester tester, bool Function() done) async {
  for (var i = 0; i < 100 && !done(); i++) {
    await tester.runAsync(() => Future<void>.delayed(const Duration(milliseconds: 10)));
    await tester.pump();
  }
  expect(done(), isTrue, reason: 'timed out');
}

void main() {
  final reg = SkinRegistry.instance;
  late Directory tmp;
  late _Bridge bridge;
  late SkinGallery g;

  setUp(() {
    language = 'en';
    tmp = Directory.systemTemp.createTempSync('skins');
    bridge = _Bridge(tmp.path);
    g = SkinGallery(bridge: bridge);
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(const MethodChannel('bowel/shell'), (_) async => null);
  });
  tearDown(() {
    for (final id in reg.ids.where(reg.isInstalled).toList()) {
      reg.remove(id);
    }
    reg.remove('christmas');
    reg.errors.clear();
    tmp.deleteSync(recursive: true);
    language = 'zh';
  });

  group('SkinGallery', () {
    test('asks the bridge with the folder, the app version and each built-in\'s version', () async {
      bridge.offer = [_entry('mint', '1.0.0', 'install')];
      final packs = await g.index('1.2.3');
      expect(packs.single.id, 'mint');
      expect(packs.single.name('en'), 'Mint');
      expect(packs.single.state, 'install');
      final a = bridge.calls['skins.index']!.json;
      expect(a['dir'], tmp.path);
      expect(a['appVersion'], '1.2.3');
      expect((a['builtin'] as Map)['paper'], reg.builtinVersion('paper'));
      expect((a['builtin'] as Map).keys, containsAll(['paper', 'christmas']));
      expect(a.containsKey('id'), isFalse);
      expect(a.containsKey('indexUrl'), isFalse, reason: 'only a development build names another gallery');
    });

    test('install draws the unpacked pack, remove takes it away, and start finds what was installed', () async {
      bridge.offer = [_entry('mint', '1.0.0', 'install')];
      await g.install('1.2.3', 'mint');
      expect(bridge.calls['skins.install']!.id, 'mint');
      expect(reg.isInstalled('mint'), isTrue);
      expect(reg.ids, contains('mint'));

      reg.remove('mint');
      await g.loadInstalled();
      expect(reg.isInstalled('mint'), isTrue, reason: 'loadInstalled reads the same folder');

      await g.remove('1.2.3', 'mint');
      expect(reg.ids, isNot(contains('mint')));
      expect(Directory('${tmp.path}/mint').existsSync(), isFalse);
    });

    test('a built-in\'s update stands in for it, and removing it brings the bundled one back', () async {
      final bundled = reg.of('christmas').version;
      bridge.offer = [_entry('christmas', '9.0.0', 'update')];
      await g.install('1.2.3', 'christmas');
      expect(reg.of('christmas').version, '9.0.0');
      expect(g.builtin['christmas'], bundled, reason: 'the gallery is told the bundled version');
      await g.remove('1.2.3', 'christmas');
      expect(reg.of('christmas').version, bundled);
    });

    test('a pack the app can\'t draw is taken off the phone again', () async {
      bridge.offer = [_entry('Bad_ID', '1.0.0', 'install')];
      await expectLater(g.install('1.2.3', 'Bad_ID'), throwsA(anything));
      expect(bridge.calls.containsKey('skins.remove'), isTrue);
      expect(reg.ids, isNot(contains('Bad_ID')));
    });

    test('a cover follows the appearance: the phone\'s own first, then the window\'s', () {
      final p = GalleryPack({
        'previewUrls': {'window-light': 'w-l', 'window-dark': 'w-d', 'app-light': 'a-l'},
      });
      expect(p.cover(false), 'a-l');
      expect(p.cover(true), 'w-d');
      expect(GalleryPack({'previewUrls': {'window-light': 'w-l'}}).cover(true), 'w-l');
      expect(GalleryPack(const {}).cover(false), isNull);
    });

    test('no host, no gallery', () async {
      final none = SkinGallery(bridge: _Bridge(null));
      await none.loadInstalled();
      await expectLater(none.index('1.0.0'), throwsStateError);
      expect(bridge.calls, isEmpty);
    });
  });

  group('SkinGalleryPage', () {
    testWidgets('lists the phone\'s skins and the gallery\'s, and downloads one', (tester) async {
      _phone(tester);
      final app = AppState();
      bridge.offer = [_entry('mint', '1.0.0', 'install'), _entry('paper', '1.0.0', 'builtin'), _entry('future', '1.0.0', 'tooNew')];
      app.setSkin('paper');
      await tester.pumpWidget(_host(app, g));
      await _until(tester, () => find.text('Mint').evaluate().isNotEmpty);
      expect(find.text('On this phone'), findsOneWidget);
      expect(find.text('Paper'), findsWidgets);
      expect(find.textContaining('Built in ·'), findsWidgets);
      expect(find.text('Mint'), findsOneWidget);
      expect(find.text('Download'), findsOneWidget);
      expect(find.text('Needs a newer app'), findsOneWidget);
      expect(find.text('Delete'), findsNothing, reason: 'built-ins can\'t be deleted');

      bridge.offer = [_entry('mint', '1.0.0', 'installed', installed: '1.0.0'), _entry('paper', '1.0.0', 'builtin'), _entry('future', '1.0.0', 'tooNew')];
      await tester.tap(find.text('Download'));
      await _until(tester, () => find.text('Downloaded · 1.0.0').evaluate().isNotEmpty);
      expect(reg.isInstalled('mint'), isTrue);
      expect(find.text('Downloaded · 1.0.0'), findsOneWidget);
      expect(find.text('Delete'), findsOneWidget);
      expect(find.text('In use'), findsNWidgets(2), reason: 'paper, on the phone and in the gallery');

      // use it from its card: it draws at once
      await tester.tap(find.text('Use').last);
      await tester.pump();
      expect(app.skin, 'mint');
      expect(find.text('In use'), findsNWidgets(2), reason: 'mint now, on the phone and in the gallery');
      await tester.pump(const Duration(seconds: 5));
    });

    testWidgets('deleting the skin in use goes back to paper', (tester) async {
      _phone(tester);
      final app = AppState();
      bridge.offer = [_entry('mint', '1.0.0', 'install')];
      await tester.runAsync(() => g.install('1.0.0', 'mint'));
      app.setSkin('mint');
      await tester.pumpWidget(_host(app, g));
      await _until(tester, () => find.text('Delete').evaluate().isNotEmpty);
      await tester.tap(find.text('Delete'));
      await tester.pumpAndSettle();
      // the confirm sheet's button
      await tester.tap(find.text('Delete').last);
      await _until(tester, () => !reg.ids.contains('mint'));
      expect(app.skin, 'paper');
      await tester.pump(const Duration(seconds: 5));
    });

    testWidgets('a download that fails says why on its card, and tries again', (tester) async {
      _phone(tester);
      final app = AppState();
      bridge.offer = [_entry('mint', '1.0.0', 'install')];
      await tester.pumpWidget(_host(app, g));
      await _until(tester, () => find.text('Download').evaluate().isNotEmpty);
      bridge.fail = PlatformException(code: 'core', message: 'skins: mint: the zip does not match the index');
      await tester.tap(find.text('Download'));
      await _until(tester, () => find.textContaining('does not match').evaluate().isNotEmpty);
      expect(find.text('Download failed: skins: mint: the zip does not match the index'), findsOneWidget);
      expect(reg.ids, isNot(contains('mint')));
      bridge.fail = null;
      bridge.offer = [_entry('mint', '1.0.0', 'installed', installed: '1.0.0')];
      await tester.tap(find.text('Try again'));
      await _until(tester, () => reg.isInstalled('mint') && find.textContaining('does not match').evaluate().isEmpty);
      await tester.pump(const Duration(seconds: 5));
    });

    testWidgets('a gallery that fails says why, and tries again', (tester) async {
      _phone(tester);
      final app = AppState();
      bridge.fail = PlatformException(code: 'core', message: 'skins: index: no network');
      await tester.pumpWidget(_host(app, g));
      await _until(tester, () => find.textContaining('no network').evaluate().isNotEmpty);
      bridge.fail = null;
      bridge.offer = [_entry('mint', '1.0.0', 'install')];
      await tester.tap(find.text('Try again'));
      await _until(tester, () => find.text('Mint').evaluate().isNotEmpty);
    });

    testWidgets('without a host there is no gallery, only the phone\'s skins', (tester) async {
      _phone(tester);
      final app = AppState();
      await tester.pumpWidget(_host(app, SkinGallery(bridge: _Bridge(null))));
      await _until(tester, () => find.text('There is no gallery here.').evaluate().isNotEmpty);
      expect(find.text('Paper'), findsWidgets);
    });
  });
}
