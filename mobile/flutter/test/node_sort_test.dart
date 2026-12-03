import 'package:bowel/app/sample.dart';
import 'package:bowel/app/state.dart';
import 'package:bowel/board/cards.dart';
import 'package:bowel/board/fly.dart';
import 'package:bowel/ui/skin.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';

Widget _hero(AppState app) => Directionality(
      textDirection: TextDirection.ltr,
      child: Skin(
        look: Look.of('paper', false),
        child: Align(
          alignment: Alignment.topLeft,
          child: SizedBox(
            width: 390,
            height: 800,
            child: FlyHost(
              child: CellMark(
                child: CellScope(
                  cell: 'hero',
                  shown: true,
                  child: AnimatedBuilder(animation: app, builder: (context, _) => cardView(context, app, 'hero', 'expanded', 'wide')),
                ),
              ),
            ),
          ),
        ),
      ),
    );

Node _n(String name) => Node(name, '', '', '', '', '', -1, const []);

void main() {
  test('names sort as people read their numbers, without case', () {
    final names = ['香港 10', 'node-B', '香港 2', 'Node-a', '香港 02x', 'jp1'];
    final sorted = (names.map(_n).toList()..sort(byName)).map((n) => n.name).toList();
    expect(sorted, ['jp1', 'Node-a', 'node-B', '香港 2', '香港 02x', '香港 10']);
    expect(naturalCompare('a01', 'a1'), 0);
  });

  testWidgets('the picker switches between delay and name order', (tester) async {
    final app = AppState()..x = 'hero';
    await tester.pumpWidget(_hero(app));
    await tester.pump(const Duration(seconds: 1));
    expect(find.text('按延迟'), findsOneWidget);

    // The node names the list shows, top to bottom.
    List<String> listed() {
      final list = find.byWidgetPredicate((w) => w is ListView && w.scrollDirection == Axis.vertical);
      final names = {for (final n in nodes) n.name};
      return [
        for (final e in find.descendant(of: list, matching: find.byType(Text)).evaluate())
          if (names.contains((e.widget as Text).data)) (e.widget as Text).data!,
      ];
    }

    final before = listed();
    expect(before.length, greaterThan(2));
    expect(before, (before.map(node).toList()..sort(byLatencyOn('default'))).map((n) => n.name).toList());

    await tester.tap(find.byKey(const ValueKey('node-sort')));
    await tester.pump(const Duration(seconds: 1));
    expect(app.nodeSort, 'name');
    expect(find.text('按名字'), findsOneWidget);
    final after = listed();
    expect(after.length, greaterThan(2));
    expect(after, (after.toList()..sort(naturalCompare)));
    expect(after, isNot(before));

    await tester.tap(find.byKey(const ValueKey('node-sort')));
    await tester.pump(const Duration(seconds: 1));
    expect(app.nodeSort, 'delay');
  });
}
