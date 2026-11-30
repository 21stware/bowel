import 'package:bowel/app/state.dart';
import 'package:bowel/board/cards.dart';
import 'package:bowel/board/fly.dart';
import 'package:bowel/ui/skin.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';

Widget _normal(AppState app, double width, double height) => Directionality(
      textDirection: TextDirection.ltr,
      child: Skin(
        look: Look.of('paper', false),
        child: Align(
          alignment: Alignment.topLeft,
          child: SizedBox(
            width: width,
            height: height,
            child: FlyHost(
              child: CellMark(
                child: CellScope(
                  cell: 'hero',
                  shown: true,
                  child: AnimatedBuilder(animation: app, builder: (context, _) => cardView(context, app, 'hero', 'normal', 'wide')),
                ),
              ),
            ),
          ),
        ),
      ),
    );

void main() {
  // The exit card's reading and bars give way before its buttons: on a narrow
  // phone the 换节点 button stays on screen instead of being pushed past the
  // card's edge.
  testWidgets('the exit card keeps 换节点 on screen on a narrow phone', (tester) async {
    final app = AppState()..x = 'hero';
    await tester.pumpWidget(_normal(app, 300, 400));
    await tester.pump(const Duration(seconds: 1));
    expect(tester.takeException(), isNull);
    expect(find.text('换节点'), findsOneWidget);
  });
}
