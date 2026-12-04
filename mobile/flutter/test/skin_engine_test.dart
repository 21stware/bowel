import 'dart:convert';
import 'dart:io';
import 'dart:ui' as ui;

import 'package:bowel/app/state.dart';
import 'package:bowel/pages/frame.dart';
import 'package:bowel/skin/pack.dart';
import 'package:bowel/skin/paint.dart';
import 'package:bowel/skin/registry.dart';
import 'package:bowel/skin/view.dart';
import 'package:bowel/ui/atoms.dart';
import 'package:bowel/ui/skin.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';

/// What SkinMotion says, with a skin's window and map and its adorned
/// controls under it.
class _Probe extends StatelessWidget {
  const _Probe(this.seen);
  final List<bool> seen;

  @override
  Widget build(BuildContext context) {
    seen.add(SkinMotion.of(context));
    return Stack(children: [
      const Positioned.fill(child: SkinSurface(name: 'window', insets: EdgeInsets.only(top: 44, bottom: 34))),
      const Positioned(left: 0, right: 0, top: 300, height: 260, child: SkinSurface(name: 'map')),
      Positioned(left: 20, top: 120, child: Btn('换节点', kind: BtnKind.accent, onTap: () {})),
      Positioned(left: 20, top: 200, child: IconBox('search', onTap: () {})),
    ]);
  }
}

Widget _app(Look look, List<bool> seen, {bool still = false, bool reduced = false}) => MediaQuery(
      data: MediaQueryData(size: const Size(402, 874), disableAnimations: reduced),
      child: Directionality(
        textDirection: TextDirection.ltr,
        child: Skin(look: look, child: SkinMotion(still: still, child: _Probe(seen))),
      ),
    );

/// Draws [layers] of a pack and says how many pixels it painted.
Future<int> _painted(SkinPack p, String surface, {bool dark = false, Size size = const Size(402, 874), String? only, int phase = 0, double time = 0}) async {
  final rec = ui.PictureRecorder();
  final layers = [
    for (final l in p.surface(surface)!['layers'] as List)
      if (only == null || (l as Map)['id'] == only) l,
  ];
  SkinDraw(SkinScene(pack: p, dark: dark, area: Offset.zero & size, motion: true, phase: phase, time: time), Canvas(rec)).layers(layers);
  final img = await rec.endRecording().toImage(size.width.toInt(), size.height.toInt());
  final bytes = (await img.toByteData())!.buffer.asUint8List();
  var n = 0;
  for (var i = 3; i < bytes.length; i += 4) {
    if (bytes[i] != 0) n++;
  }
  return n;
}

void main() {
  final reg = SkinRegistry.instance;

  group('packs', () {
    test('the built-ins load, paper first', () {
      expect(reg.ids.first, 'paper');
      expect(reg.ids, containsAll(['paper', 'christmas']));
      expect(reg.errors, isEmpty);
    });

    test('Christmas reads as the desktop palettes', () {
      final k = reg.of('christmas');
      expect(skinName('christmas'), anyOf('圣诞', 'Christmas'));
      final light = k.palette(false), dark = k.palette(true);
      expect(light['paper'], const Color(0xFFF8F1E4));
      expect(light['ink'], const Color(0xFF1C2A20));
      expect(light['hair'], const Color(0x24783C14));
      expect(light['route.media'], const Color(0xFFC4261F));
      expect(dark['paper'], const Color(0xFF0A1C14));
      expect(dark['hover'], const Color(0x0DF4C95D));
      expect(skinAccent('christmas', false), const Color(0xFFC8302A));
      // gold glows only at night
      expect(Look.of('christmas', true).glow, const Color(0x8CFFC45A));
      expect(Look.of('christmas', false).glow, isNull);
      // on the phone a dark palette's paper2 is its sheet
      expect(Look.of('christmas', true).paper2, const Color(0xFF173524));
      expect(Look.of('christmas', true).disp, anyOf('Didot', 'serif'));
    });

    test('paper takes its theme color darker on light paper', () {
      expect(Look.of('paper', false).accent, const Color(0xFF7A9E00));
      expect(Look.of('paper', true).accent, const Color(0xFFDDFB4C));
      expect(Look.of('nothing-here', false).id, 'paper');
    });

    test('colors: hex, alpha, and alpha rounded to a byte', () {
      expect(hexColor('#c4261f'), const Color(0xFFC4261F));
      expect(hexColor('#c4261f80'), const Color(0x80C4261F));
      expect(hexColor('#783c14@0.14'), const Color(0x24783C14));
      expect(hexColor('#ffffff80@0.5'), const Color(0x40FFFFFF));
      expect(hexColor('red'), isNull);
    });

    test('every reference in a built-in pack resolves', () {
      for (final id in reg.ids) {
        final p = reg.of(id);
        final names = {...p.colors.keys, ...paletteTokens, for (final r in routeTokens) 'route.$r', 'glow', 'accent', 'radius', 'w', 'h'};
        void walk(Object? v, String at, Set<String> params) {
          if (v is Map) {
            if (v['kind'] == 'use') expect(p.symbols.containsKey(v['symbol']), isTrue, reason: '$id $at: symbol ${v['symbol']}');
            for (final MapEntry(:key, :value) in v.entries) {
              walk(value, '$at.$key', params);
            }
          } else if (v is List) {
            for (final (i, x) in v.indexed) {
              walk(x, '$at[$i]', params);
            }
          } else if (v is String && v.startsWith(r'$')) {
            final name = v.substring(1).split('@').first;
            if (name.startsWith('param.')) {
              expect(params, contains(name.substring(6)), reason: '$id $at: $v');
            } else {
              expect(names, contains(name), reason: '$id $at: $v');
            }
          }
        }

        for (final MapEntry(:key, :value) in p.symbols.entries) {
          walk(value, 'symbols.$key', {...(((value as Map)['params'] as Map?)?.keys.cast<String>() ?? const <String>[])});
        }
        walk(p.surfaces, 'surfaces', const {});
        walk(p.adorn, 'adorn', const {});
      }
    });
  });

  group('registry', () {
    late Directory tmp;
    setUp(() => tmp = Directory.systemTemp.createTempSync('skins'));
    tearDown(() {
      reg.remove('mint');
      reg.remove('christmas');
      tmp.deleteSync(recursive: true);
    });

    String pack(String id, {String version = '1.0.0', int format = 1}) {
      final paper = File('../../skins/paper/skin.json').readAsStringSync();
      return paper.replaceFirst('"id": "paper"', '"id": "$id"').replaceFirst('"version": "1.0.0"', '"version": "$version"').replaceFirst('"format": 1', '"format": $format');
    }

    test('install adds a pack, remove takes it away', () {
      final d = Directory('${tmp.path}/mint')..createSync();
      File('${d.path}/skin.json').writeAsStringSync(pack('mint'));
      var told = 0;
      void heard() => told++;
      reg.addListener(heard);
      final p = reg.install(d.path);
      expect(p.id, 'mint');
      expect(reg.ids.last, 'mint');
      expect(reg.isInstalled('mint'), isTrue);
      expect(reg.remove('mint'), isTrue);
      expect(reg.ids, isNot(contains('mint')));
      expect(reg.remove('paper'), isFalse, reason: 'a built-in stays');
      reg.removeListener(heard);
      expect(told, 2);
    });

    test('a newer installed version stands in for a built-in, and removing it brings the built-in back', () {
      final d = Directory('${tmp.path}/christmas')..createSync();
      File('${d.path}/skin.json').writeAsStringSync(pack('christmas', version: '9.0.0'));
      reg.install(d.path);
      expect(reg.of('christmas').version, '9.0.0');
      expect(reg.ids.where((i) => i == 'christmas').length, 1);
      reg.remove('christmas');
      expect(reg.of('christmas').version, '1.0.0');
    });

    test('a pack it can\'t draw is refused, and nothing changes', () {
      final before = reg.ids;
      final newer = Directory('${tmp.path}/newer')..createSync();
      File('${newer.path}/skin.json').writeAsStringSync(pack('newer', format: 2));
      expect(() => reg.install(newer.path), throwsA(isA<SkinError>()));
      final misnamed = Directory('${tmp.path}/other')..createSync();
      File('${misnamed.path}/skin.json').writeAsStringSync(pack('mint'));
      expect(() => reg.install(misnamed.path), throwsA(isA<SkinError>()));
      final broken = Directory('${tmp.path}/broken')..createSync();
      File('${broken.path}/skin.json').writeAsStringSync('{"format": 1, ');
      expect(() => reg.install(broken.path), throwsA(isA<SkinError>()));
      expect(reg.ids, before);
    });

    test('loadInstalled reads every pack under a folder and keeps why the rest failed', () async {
      for (final id in ['mint', 'bad']) {
        final d = Directory('${tmp.path}/$id')..createSync();
        File('${d.path}/skin.json').writeAsStringSync(id == 'bad' ? '[]' : pack(id));
      }
      await reg.loadInstalled(tmp.path);
      expect(reg.isInstalled('mint'), isTrue);
      expect(reg.errors.keys.any((k) => k.endsWith('bad')), isTrue);
      reg.errors.clear();
    });
  });

  group('drawing', () {
    test('every Christmas layer draws something where it should', () async {
      final k = reg.of('christmas');
      for (final dark in [false, true]) {
        for (final id in ['light', 'crystals', 'bank', 'snowfall']) {
          expect(await _painted(k, 'window', dark: dark, only: id), greaterThan(100), reason: '$id dark=$dark');
        }
        expect(await _painted(k, 'map', dark: dark, size: const Size(402, 270)), greaterThan(1000), reason: 'map dark=$dark');
      }
      // stars come out at night only, and the garland is the desktop's
      expect(await _painted(k, 'window', only: 'stars'), 0);
      expect(await _painted(k, 'window', dark: true, only: 'stars'), greaterThan(10));
      expect(await _painted(k, 'window', only: 'garland'), 0);
    });

    test('a twinkle layer changes with the phase, a static one does not', () async {
      final k = reg.of('christmas');
      final a = await _painted(k, 'map', size: const Size(402, 270), only: 'tree-lights', dark: true, phase: 0);
      final b = await _painted(k, 'map', size: const Size(402, 270), only: 'tree-lights', dark: true, phase: 0);
      expect(a, b);
      final pics = <String>{};
      for (var ph = 0; ph < 4; ph++) {
        pics.add('${await _painted(k, 'map', size: const Size(402, 270), only: 'tree-lights', dark: true, phase: ph)}');
      }
      expect(pics.length, greaterThan(1));
    });

    test('rand, pick and twinkle follow the copy, the same every time', () {
      final k = reg.of('christmas');
      final rec = ui.PictureRecorder();
      final d = SkinDraw(SkinScene(pack: k, dark: false, area: const Rect.fromLTWH(0, 0, 400, 800)), Canvas(rec));
      final r = {'rand': [0, 10]};
      expect(d.value(r), d.value(r), reason: 'the same in every frame');
      expect(d.value({'blink': [0.1, 0.9]}), .1, reason: 'phase 0 is the first value');
      expect(d.value({'light': 1, 'dark': 2, 'id': 'x'}), isA<Map>(), reason: 'a map with more keys is not a theme value');
      expect(d.value({'pick': ['a', 'b']}), 'a');
      expect(d.value({'light': 1, 'dark': 2}), 1);
      expect(d.value({'twinkle': [0.2, 0.2]}), closeTo(.2, 1e-9));
      rec.endRecording();
    });

    test('when: dark, platform, tabBar, minWidth, motion', () {
      final k = reg.of('christmas');
      SkinScene s({bool dark = false, bool tabBar = false, bool motion = false}) =>
          SkinScene(pack: k, dark: dark, area: const Rect.fromLTWH(0, 0, 400, 800), tabBar: tabBar, motion: motion);
      expect(whenHolds({'dark': true}, s(dark: true)), isTrue);
      expect(whenHolds({'dark': true}, s()), isFalse);
      expect(whenHolds({'platform': 'mobile'}, s()), isTrue);
      expect(whenHolds({'platform': 'desktop'}, s()), isFalse);
      expect(whenHolds({'tabBar': false}, s(tabBar: true)), isFalse);
      expect(whenHolds({'minWidth': 700}, s()), isFalse);
      expect(whenHolds({'motion': true}, s(motion: true)), isTrue);
    });

    test('a layer\'s scale follows the width, within its bounds', () {
      expect(layerScale({'by': 'width', 'ref': 1000, 'max': 1}, const Size(402, 874)), closeTo(.402, 1e-9));
      expect(layerScale({'by': 'width', 'ref': 1000, 'max': 1}, const Size(1400, 874)), 1);
      expect(layerScale(null, const Size(10, 10)), 1);
    });

    test('faces: presets and family lists', () {
      expect(faceFamily('sans'), isNull);
      expect(faceFamily('didot'), 'Didot');
      expect(faceFamily('mono'), 'Menlo');
      expect(faceFamily('"SF Mono", Menlo, monospace'), 'Menlo');
      expect(faceFamily('Raise Sans, sans-serif'), isNull);
    });
  });

  for (final dark in [false, true]) {
    testWidgets('Christmas draws in ${dark ? 'dark' : 'light'}, and moves only while allowed', (tester) async {
      final look = Look.of('christmas', dark);
      final seen = <bool>[];
      await tester.pumpWidget(_app(look, seen));
      await tester.pump(const Duration(milliseconds: 1000));
      expect(tester.takeException(), isNull);
      expect(seen.last, isTrue);

      // the app in the background: everything holds still
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.hidden);
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.paused);
      await tester.pump();
      expect(seen.last, isFalse);
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.hidden);
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
      await tester.pump();
      expect(seen.last, isTrue);

      // the system asks for less motion, or the user turned 皮肤动效 off
      await tester.pumpWidget(_app(look, seen, reduced: true));
      expect(seen.last, isFalse);
      await tester.pumpWidget(_app(look, seen, still: true));
      expect(seen.last, isFalse);
      await tester.pump(const Duration(seconds: 1));
      expect(tester.takeException(), isNull);
      // still, no timer or ticker is left running (the test would fail on one)
    });
  }

  test('every built-in pack draws every surface and adorn target, light and dark', () async {
    for (final id in reg.ids.where(reg.isBuiltin)) {
      final k = reg.of(id);
      for (final dark in [if (k.hasLight) false, if (k.hasDark) true]) {
        for (final name in k.surfaces.keys) {
          for (final phase in [0, 1]) {
            for (final tabBar in [false, true]) {
              final rec = ui.PictureRecorder();
              final s = SkinScene(pack: k, dark: dark, area: const Rect.fromLTWH(0, 59, 402, 781), motion: true, phase: phase, time: 1.5, tabBar: tabBar);
              SkinDraw(s, Canvas(rec)).layers(k.surface(name)!['layers'] as List);
              rec.endRecording().dispose();
            }
          }
        }
        for (final target in k.adorn.keys.where((t) => k.adorn[t] is List)) {
          final rec = ui.PictureRecorder();
          const box = Rect.fromLTWH(0, 0, 160, 44);
          final s = SkinScene(pack: k, dark: dark, area: box, vars: const {'radius': 12.0, 'w': 160.0, 'h': 44.0}, self: Path()..addRRect(RRect.fromRectAndRadius(box, const Radius.circular(12))), seed: 7);
          SkinDraw(s, Canvas(rec)).adorn(k.adornItems(target));
          rec.endRecording().dispose();
        }
      }
    }
  });

  testWidgets('a static layer shows its picture once the picture has loaded', (tester) async {
    final tmp = Directory.systemTemp.createTempSync('skins');
    addTearDown(() {
      reg.remove('pic');
      tmp.deleteSync(recursive: true);
    });
    final d = Directory('${tmp.path}/pic')..createSync();
    await tester.runAsync(() async {
      final rec = ui.PictureRecorder();
      Canvas(rec).drawColor(const Color(0xffff0000), BlendMode.src);
      final img = await rec.endRecording().toImage(8, 8);
      File('${d.path}/red.png').writeAsBytesSync((await img.toByteData(format: ui.ImageByteFormat.png))!.buffer.asUint8List());
    });
    final json = jsonDecode(File('../../skins/paper/skin.json').readAsStringSync()) as Map<String, dynamic>;
    json['id'] = 'pic';
    json['surfaces'] = {
      'window': {
        'layers': [
          {'id': 'red', 'motion': 'static', 'items': [{'kind': 'image', 'src': 'red.png', 'size': ['100%', '100%'], 'fit': 'fill'}]},
        ],
      },
    };
    File('${d.path}/skin.json').writeAsStringSync(jsonEncode(json));
    reg.install(d.path);
    final key = GlobalKey();
    Widget app() => MediaQuery(
          data: const MediaQueryData(size: Size(100, 100)),
          child: Directionality(
            textDirection: TextDirection.ltr,
            child: Skin(look: Look.of('pic', false), child: RepaintBoundary(key: key, child: const SizedBox(width: 100, height: 100, child: SkinSurface(name: 'window')))),
          ),
        );
    Future<int> red() async {
      final boundary = key.currentContext!.findRenderObject()! as RenderRepaintBoundary;
      final img = await boundary.toImage();
      final bytes = (await img.toByteData())!.buffer.asUint8List();
      var n = 0;
      for (var i = 0; i < bytes.length; i += 4) {
        if (bytes[i] > 200 && bytes[i + 1] < 50) n++;
      }
      return n;
    }

    await tester.pumpWidget(app());
    expect(await tester.runAsync(red), 0, reason: 'nothing to draw before the picture is there');
    // the load runs in real time; its callbacks run as the test pumps. Wait
    // for this picture, not any: another test's may arrive first.
    var n = 0;
    for (var i = 0; i < 150 && n == 0; i++) {
      await tester.runAsync(() => Future<void>.delayed(const Duration(milliseconds: 20)));
      await tester.pump();
      n = (await tester.runAsync(red))!;
    }
    expect(n, greaterThan(5000));
  });

  testWidgets('Android\'s own tab bar takes a pack\'s tab-bar drawings, along its top edge', (tester) async {
    final json = jsonDecode(File('../../skins/christmas/skin.json').readAsStringSync()) as Map<String, dynamic>;
    json['id'] = 'bank';
    (json['adorn'] as Map)['tab-bar'] = [
      {'kind': 'ridge', 'edge': 'top', 'depth': 6, 'fill': '#ffffff'},
    ];
    reg.addForTest(SkinPack.parse(jsonEncode(json), folder: 'bank'), builtin: false);
    addTearDown(() => reg.remove('bank'));
    final app = AppState();
    Widget bar(String skin) => MediaQuery(
          data: const MediaQueryData(size: Size(400, 200)),
          child: Directionality(
            textDirection: TextDirection.ltr,
            child: Skin(look: Look.of(skin, false), child: Align(alignment: Alignment.bottomCenter, child: AndroidBar(app: app))),
          ),
        );
    Iterable<CustomPaint> drawn() => tester.widgetList<CustomPaint>(find.descendant(of: find.byWidgetPredicate((w) => w is Adorn && w.target == 'tab-bar'), matching: find.byType(CustomPaint))).where((c) => c.foregroundPainter != null);
    await tester.pumpWidget(bar('bank'));
    expect(Adorn.has(Look.of('bank', false), 'tab-bar'), isTrue);
    expect(drawn(), isNotEmpty);
    await tester.pumpWidget(bar('paper'));
    expect(find.byWidgetPredicate((w) => w is Adorn && w.target == 'tab-bar'), findsOneWidget);
    expect(Adorn.has(Look.of('paper', false), 'tab-bar'), isFalse, reason: 'nothing drawn for a pack without it');
  });

  test('a bank for the tab bar: the window\'s ridges in a group raised by the bar\'s height', () async {
    // what Christmas could put under adorn["tab-bar"]: it lies on the bar's top edge and sinks 5 into it
    const bank = {
      'kind': 'group',
      'at': [0, '-100% + 5'],
      'items': [
        {'kind': 'ridge', 'edge': 'bottom', 'seed': 300, 'depth': [6, 16], 'ease': 'quad', 'bumps': 14, 'rough': [3, 4], 'lift': 2, 'fill': '\$shade'},
        {'kind': 'ridge', 'edge': 'bottom', 'seed': 300, 'depth': [6, 16], 'ease': 'quad', 'bumps': 14, 'rough': [3, 4], 'fill': '\$snow'},
      ],
    };
    final rec = ui.PictureRecorder();
    final c = Canvas(rec)..translate(0, 60);
    SkinDraw(SkinScene(pack: reg.of('christmas'), dark: false, area: const Rect.fromLTWH(0, 0, 400, 64), vars: const {'radius': 0, 'w': 400, 'h': 64}), c).adorn([bank]);
    final img = await rec.endRecording().toImage(400, 140);
    final px = (await img.toByteData())!.buffer.asUint8List();
    int row(int y) => [for (var x = 0; x < 400; x++) px[(y * 400 + x) * 4 + 3]].where((a) => a > 0).length;
    expect(row(58), 400, reason: 'snow all along, just above the bar');
    expect(row(63), 400, reason: 'sinking into its top');
    expect(row(70), 0, reason: 'clear of the tabs');
    expect(row(30), 0, reason: 'the bank is low: 6 to 16 DIPs');
  });

  testWidgets('paper draws nothing over the window and adorns nothing', (tester) async {
    final look = Look.of('paper', false);
    expect(Adorn.has(look, 'primary-button'), isFalse);
    await tester.pumpWidget(_app(look, []));
    expect(find.byType(CustomPaint).evaluate().where((e) => (e.widget as CustomPaint).foregroundPainter != null), isEmpty);
    expect(Adorn.has(Look.of('christmas', false), 'primary-button'), isTrue);
    expect(Adorn.has(Look.of('christmas', false), 'tab-track'), isTrue);
  });
}
