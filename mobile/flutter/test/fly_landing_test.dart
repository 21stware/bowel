import 'package:bowel/board/fly.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';

const _rest = Rect.fromLTWH(0, 100, 200, 100);

void main() {
  testWidgets('a flight ends where the text will rest, not where its entrance starts', (tester) async {
    final enter = AnimationController(vsync: tester, duration: const Duration(seconds: 1), value: 1);
    addTearDown(enter.dispose);
    final host = GlobalKey<FlyHostState>();
    var moved = false;
    late StateSetter update;

    await tester.pumpWidget(
      Directionality(
        textDirection: TextDirection.ltr,
        child: FlyHost(
          key: host,
          child: StatefulBuilder(
            builder: (context, setState) {
              update = setState;
              return Stack(children: [
                Positioned(
                  left: 0,
                  top: moved ? _rest.top : 0,
                  width: _rest.width,
                  height: _rest.height,
                  child: CellMark(
                    child: CellScope(
                      cell: 'a',
                      shown: true,
                      child: EntranceScope(
                        notifier: enter,
                        child: Unroll(
                          child: FlyTag(
                            id: 't',
                            text: 'label',
                            style: const TextStyle(fontSize: 14),
                            build: (style) => Text('label', style: style),
                          ),
                        ),
                      ),
                    ),
                  ),
                ),
              ]);
            },
          ),
        ),
      ),
    );

    host.currentState!.morph(() {
      update(() => moved = true);
      enter.forward(from: 0);
    }, finalCell: (_) => _rest);
    await tester.pump();
    await tester.pump();
    // The entrance is over by now and the flight is a few milliseconds short of landing.
    await tester.pump(const Duration(milliseconds: 555));

    final copies = find.text('label').evaluate().toList();
    expect(copies, hasLength(2), reason: 'the resting text and the flight');
    final tops = [for (final e in copies) (e.findRenderObject() as RenderBox).localToGlobal(Offset.zero).dy];
    expect(tops[0], closeTo(tops[1], .5));

    await tester.pump(const Duration(seconds: 1));
  });

  // The flying copy is the one not under its tag's Opacity.
  Element flying(WidgetTester tester) => find.text('label').evaluate().firstWhere((e) => e.findAncestorWidgetOfExactType<Opacity>() == null);
  Offset at(Element e) => (e.findRenderObject() as RenderBox).localToGlobal(Offset.zero);
  double size(Element e) => (e.widget as Text).style!.fontSize!;

  testWidgets('turned back half way, a flight starts back from where it is drawn and at the size it reached', (tester) async {
    final host = GlobalKey<FlyHostState>();
    var open = false;
    late StateSetter update;
    const closed = Rect.fromLTWH(0, 0, 300, 100), opened = Rect.fromLTWH(0, 400, 300, 100);

    await tester.pumpWidget(
      Directionality(
        textDirection: TextDirection.ltr,
        child: FlyHost(
          key: host,
          child: StatefulBuilder(builder: (context, setState) {
            update = setState;
            final r = open ? opened : closed;
            return Stack(children: [
              Positioned.fromRect(
                rect: r,
                child: CellMark(
                  child: CellScope(
                    cell: 'a',
                    shown: true,
                    child: Align(
                      alignment: Alignment.topLeft,
                      child: FlyTag(id: 't', text: 'label', style: TextStyle(fontSize: open ? 30 : 14), build: (style) => Text('label', style: style)),
                    ),
                  ),
                ),
              ),
            ]);
          }),
        ),
      ),
    );

    void morph(bool to) => host.currentState!.morph(() => update(() => open = to), finalCell: (_) => open ? opened : closed);
    morph(true);
    await tester.pump();
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 150));
    final mid = flying(tester);
    final was = at(mid), wasSize = size(mid);
    expect(was.dy, inExclusiveRange(20, 380), reason: 'half way down');
    expect(wasSize, inExclusiveRange(15, 29));

    morph(false); // back, before it lands
    await tester.pump();
    await tester.pump();
    final back = flying(tester);
    expect(at(back).dy, closeTo(was.dy, 12), reason: 'no jump to where the open view lays it out');
    expect(size(back), closeTo(wasSize, 1.5), reason: 'nor to the open view\'s size');

    await tester.pump(const Duration(seconds: 1));
    expect(find.text('label'), findsOneWidget, reason: 'landed');

    // Another change on the way that leaves its landing where it was, as a
    // squeezed card's when a second card is tapped: it keeps its own clock.
    morph(true);
    await tester.pump();
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 200));
    host.currentState!.morph(() => update(() {}), finalCell: (_) => open ? opened : closed);
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 380));
    expect(find.text('label'), findsOneWidget, reason: 'landed with its cell, not 560 ms after the second change');
  });

  testWidgets('a list scrolled while a flight is on its way carries the landing place along', (tester) async {
    final host = GlobalKey<FlyHostState>();
    final scroll = ScrollController();
    addTearDown(scroll.dispose);
    var open = false;
    late StateSetter update;
    const closed = Rect.fromLTWH(0, 0, 300, 100), opened = Rect.fromLTWH(0, 100, 300, 500);

    await tester.pumpWidget(
      Directionality(
        textDirection: TextDirection.ltr,
        child: FlyHost(
          key: host,
          child: StatefulBuilder(builder: (context, setState) {
            update = setState;
            return Stack(children: [
              Positioned.fromRect(
                rect: open ? opened : closed,
                child: CellMark(
                  child: CellScope(
                    cell: 'a',
                    shown: true,
                    child: open
                        ? ListView(controller: scroll, children: [
                            const SizedBox(height: 200),
                            FlyTag(id: 't', text: 'label', style: const TextStyle(fontSize: 14), build: (style) => Text('label', style: style)),
                            const SizedBox(height: 1000),
                          ])
                        : Align(alignment: Alignment.topLeft, child: FlyTag(id: 't', text: 'label', style: const TextStyle(fontSize: 14), build: (style) => Text('label', style: style))),
                  ),
                ),
              ),
            ]);
          }),
        ),
      ),
    );

    host.currentState!.morph(() => update(() => open = true), finalCell: (_) => opened);
    await tester.pump();
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 200));
    scroll.jumpTo(80); // the text rests 80 higher now
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 350));
    final copies = find.text('label').evaluate().toList();
    expect(copies, hasLength(2));
    expect(at(copies[0]).dy, closeTo(at(copies[1]).dy, 1), reason: 'the flight lands where the scrolled text is');
    await tester.pump(const Duration(seconds: 1));
  });
}
