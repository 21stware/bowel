import 'package:bowel/ui/atoms.dart';
import 'package:bowel/ui/christmas.dart';
import 'package:bowel/ui/skin.dart';
import 'package:bowel/ui/skin_data.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';

/// What SkinMotion says, and the Christmas decorations under it.
class _Probe extends StatelessWidget {
  const _Probe(this.seen, this.look);
  final List<bool> seen;
  final Look look;

  @override
  Widget build(BuildContext context) {
    seen.add(SkinMotion.of(context));
    return Stack(children: [
      Positioned(left: 20, top: 120, child: Btn('换节点', kind: BtnKind.accent, onTap: () {})),
      Positioned(left: 20, top: 200, child: IconBox('search', onTap: () {})),
      Positioned.fill(child: ChristmasDeco(look: look, top: 24, bank: true, bottom: 0)),
      Positioned(left: 0, right: 0, top: 300, height: 200, child: CustomPaint(painter: Horizon(look, SkinClock()))),
    ]);
  }
}

Widget _app(Look look, List<bool> seen, {bool still = false, bool reduced = false}) => MediaQuery(
      data: MediaQueryData(size: const Size(400, 800), disableAnimations: reduced),
      child: Directionality(
        textDirection: TextDirection.ltr,
        child: Skin(look: look, child: SkinMotion(still: still, child: _Probe(seen, look))),
      ),
    );

void main() {
  test('Christmas is offered in light and dark, in the desktop palettes', () {
    final k = skinDefs['christmas']!;
    expect(skinName('christmas'), '圣诞');
    expect(k.light!.paper, const Color(0xFFF8F1E4));
    expect(k.light!.ink, const Color(0xFF1C2A20));
    expect(k.light!.signal, const Color(0xFFC4261F));
    expect(k.light!.routes, const [Color(0xFF1F6B43), Color(0xFF6A4FA6), Color(0xFFC4261F), Color(0xFFB5821F), Color(0xFFA99B84)]);
    expect(k.dark!.paper, const Color(0xFF0A1C14));
    expect(k.dark!.ink, const Color(0xFFFBF2DF));
    expect(k.dark!.routes.first, const Color(0xFFF4C95D));
    expect(k.accentL, const Color(0xFFC8302A));
    // gold glows only at night
    expect(Look.of('christmas', true).glow, const Color(0x8CFFC45A));
    expect(Look.of('christmas', false).glow, isNull);
  });

  for (final dark in [false, true]) {
    testWidgets('the decorations draw in ${dark ? 'dark' : 'light'}, and move only while allowed', (tester) async {
      final look = Look.of('christmas', dark);
      final seen = <bool>[];
      await tester.pumpWidget(_app(look, seen));
      await tester.pump(const Duration(milliseconds: 500));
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
      // still, no timer is left running (the test would fail on one)
    });
  }

  testWidgets('a still clock keeps its time, a moving one advances', (tester) async {
    final c = SkinClock();
    c.moving = true;
    await tester.pump(const Duration(milliseconds: 1000));
    expect(c.value, closeTo(1, .06));
    expect(c.step.value, 1);
    c.moving = false;
    final held = c.value;
    await tester.pump(const Duration(seconds: 2));
    expect(c.value, held);
    c.dispose();
  });
}
