import 'package:bowel/app/i18n.dart';
import 'package:bowel/app/sample.dart';
import 'package:bowel/app/state.dart';
import 'package:bowel/board/cards.dart';
import 'package:bowel/board/fly.dart';
import 'package:bowel/pages/frame.dart';
import 'package:bowel/pages/sheet.dart';
import 'package:bowel/ui/skin.dart';
import 'package:flutter/material.dart' show DefaultMaterialLocalizations, Material, MaterialType;
import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';

Widget _hero(AppState app) => Directionality(
  textDirection: TextDirection.ltr,
  child: Localizations(locale: const Locale('en'), delegates: const [DefaultMaterialLocalizations.delegate, DefaultWidgetsLocalizations.delegate], child: Material(type: MaterialType.transparency, child: MediaQuery(
    data: const MediaQueryData(size: Size(390, 800)),
    child: Skin(
      look: Look.of('paper', false),
      child: Frame(
        data: const FrameData(
          top: 0,
          barInset: 0,
          nativeBar: false,
          homeIndicator: 0,
          form: WindowForm.phone,
        ),
        child: Stack(
          fit: StackFit.expand,
          children: [
            Align(
              alignment: Alignment.topLeft,
              child: SizedBox(
                width: 390,
                height: 800,
                child: FlyHost(
                  child: CellMark(
                    child: CellScope(
                      cell: 'hero',
                      shown: true,
                      child: AnimatedBuilder(
                        animation: app,
                        builder: (context, _) =>
                            cardView(context, app, 'hero', 'expanded', 'wide'),
                      ),
                    ),
                  ),
                ),
              ),
            ),
            AnimatedBuilder(
              animation: app,
              builder: (context, _) => SheetHost(app: app),
            ),
          ],
        ),
      ),
    ),
  ),
  )),
);

Node _n(String name) => Node(name, '', '', '', '', '', -1, const []);

Future<void> _settle(WidgetTester tester) async {
  await tester.pump();
  await tester.pump(const Duration(seconds: 1));
}

Future<void> _pump(WidgetTester tester, AppState app) async {
  tester.view.physicalSize = const Size(390, 800);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  await tester.pumpWidget(_hero(app));
  await _settle(tester);
}

Finder get _sortChip => find.byKey(const ValueKey('node-sort'));
Finder get _filterButton => find.byKey(const ValueKey('node-filter'));
Finder get _sheet => find.byType(SheetHost);
Finder _inSheet(String label) => find.descendant(of: _sheet, matching: find.text(label));

/// Picks the order from ＋ 筛选's 排序, as a first choice is made.
Future<void> _chooseSort(WidgetTester tester, String label) async {
  await tester.tap(_filterButton);
  await _settle(tester);
  await tester.tap(_inSheet('排序'));
  await _settle(tester);
  expect(_inSheet(label), findsOneWidget);
  await tester.tap(_inSheet(label));
  await _settle(tester);
}

List<Node> _listedNodes(WidgetTester tester) {
  final list = find.byWidgetPredicate(
    (w) => w is ListView && w.scrollDirection == Axis.vertical,
  );
  final rows = find.descendant(
    of: list,
    matching: find.byWidgetPredicate(
      (w) => w.runtimeType.toString() == '_PickRow',
    ),
  );
  return [for (final e in rows.evaluate()) (e.widget as dynamic).n as Node];
}

List<String> _listedNames(WidgetTester tester) => [
  for (final n in _listedNodes(tester)) n.name,
];

List<Node> _sourceNodes() => [
  Node(
    'Same',
    'hk',
    '香港',
    '实测',
    'Trojan',
    'Provider A',
    300,
    const [],
    providerId: 'a',
  ),
  Node(
    'Alpha',
    'jp',
    '东京',
    '实测',
    'Trojan',
    'Provider A',
    100,
    const [],
    providerId: 'a',
  ),
  Node(
    'Same',
    'hk',
    '香港',
    '实测',
    'Trojan',
    'Provider B',
    50,
    const [],
    providerId: 'b',
  ),
  Node(
    'Beta',
    'sg',
    '新加坡',
    '实测',
    'Trojan',
    'Provider B',
    200,
    const [],
    providerId: 'b',
  ),
];

void main() {
  late List<Node> originalNodes;
  late String originalLanguage;

  setUp(() {
    originalNodes = nodes;
    originalLanguage = language;
    language = 'zh';
  });

  tearDown(() {
    nodes = originalNodes;
    language = originalLanguage;
  });

  test('names sort as people read their numbers, without case', () {
    final names = ['香港 10', 'node-B', '香港 2', 'Node-a', '香港 02x', 'jp1'];
    final sorted = (names.map(_n).toList()..sort(byName))
        .map((n) => n.name)
        .toList();
    expect(sorted, ['jp1', 'Node-a', 'node-B', '香港 2', '香港 02x', '香港 10']);
    expect(naturalCompare('a01', 'a1'), 0);
  });

  testWidgets('the order is one of ＋ 筛选\'s conditions: a chip once changed, which changes it, and × takes it back', (tester) async {
    final app = AppState()..x = 'hero';
    expect(app.nodeSort, 'delay');
    await _pump(tester, app);
    // by delay, as it starts, is no condition
    expect(_sortChip, findsNothing);

    await tester.tap(_filterButton);
    await _settle(tester);
    expect(_inSheet('筛选'), findsOneWidget);
    expect(_inSheet('按延迟'), findsOneWidget, reason: '排序 says what it is set to');
    await tester.tap(_inSheet('排序'));
    await _settle(tester);
    expect(_inSheet('节点排序'), findsOneWidget);
    for (final label in ['按延迟', '按名字', '按来源']) {
      expect(_inSheet(label), findsOneWidget);
    }
    await tester.tap(_inSheet('按名字'));
    await _settle(tester);
    expect(app.nodeSort, 'name');
    expect(find.descendant(of: _sortChip, matching: find.text('按名字')), findsOneWidget);

    // the chip asks again
    await tester.tap(find.descendant(of: _sortChip, matching: find.text('按名字')));
    await _settle(tester);
    await tester.tap(_inSheet('按来源'));
    await _settle(tester);
    expect(app.nodeSort, 'source');

    // and × is back to by delay
    await tester.tap(find.descendant(of: _sortChip, matching: find.bySemanticsLabel('去掉这个条件')));
    await _settle(tester);
    expect(app.nodeSort, 'delay');
    expect(_sortChip, findsNothing);
  });

  testWidgets(
    'source order is the original node order, unlike delay and name',
    (tester) async {
      final original = _sourceNodes();
      nodes = [...original];
      final app = AppState()..x = 'hero';
      await _pump(tester, app);

      expect(
        _listedNames(tester),
        isNot(orderedEquals(original.map((n) => n.name))),
      );
      expect(_listedNodes(tester).map((n) => n.name), [
        'Same',
        'Alpha',
        'Beta',
        'Same',
      ]);

      await _chooseSort(tester, '按名字');
      expect(_listedNames(tester), ['Alpha', 'Beta', 'Same', 'Same']);
      expect(
        _listedNames(tester),
        isNot(orderedEquals(original.map((n) => n.name))),
      );

      await _chooseSort(tester, '按来源');
      expect(_listedNodes(tester), orderedEquals(original));
      expect(
        nodes,
        orderedEquals(original),
        reason: 'sorting must not rearrange the shared source list',
      );
    },
  );

  testWidgets(
    'region and search keep source order and duplicate names distinct',
    (tester) async {
      final original = _sourceNodes();
      nodes = [...original];
      final app = AppState()..x = 'hero';
      await _pump(tester, app);
      await _chooseSort(tester, '按来源');

      app.set(() {
        app.region = 'hk';
        app.nodeQuery = 'same';
      });
      await _settle(tester);
      final duplicates = _listedNodes(tester);
      expect(duplicates, orderedEquals([original[0], original[2]]));
      expect(duplicates.map((n) => n.name), ['Same', 'Same']);
      expect(duplicates.map((n) => n.providerId), ['a', 'b']);
      expect(find.text('Same'), findsNWidgets(2));

      app.set(() {
        app.region = 'all';
        app.nodeQuery = 'a';
      });
      await _settle(tester);
      expect(
        _listedNodes(tester),
        orderedEquals([original[0], original[1], original[2], original[3]]),
      );

      app.set(() {
        app.region = 'jp';
        app.nodeQuery = 'alpha';
      });
      await _settle(tester);
      expect(_listedNodes(tester), orderedEquals([original[1]]));

      app.set(() {
        app.region = 'jp';
        app.nodeQuery = 'same';
      });
      await _settle(tester);
      expect(_listedNodes(tester), isEmpty);
      expect(find.text('没有匹配的节点'), findsOneWidget);
    },
  );
}
