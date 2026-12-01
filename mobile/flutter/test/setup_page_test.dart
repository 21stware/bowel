import 'package:bowel/app/i18n.dart';
import 'package:bowel/app/state.dart';
import 'package:bowel/pages/frame.dart';
import 'package:bowel/pages/setup.dart';
import 'package:bowel/ui/skin.dart';
import 'package:flutter/material.dart' show DefaultMaterialLocalizations, Material, MaterialType;
import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';

import 'real_font.dart';

Widget _host(AppState app, Size size, {double keyboard = 0}) => Localizations(
      locale: const Locale('en'),
      delegates: const [DefaultMaterialLocalizations.delegate, DefaultWidgetsLocalizations.delegate],
      child: MediaQuery(
        data: MediaQueryData(size: size, viewInsets: EdgeInsets.only(bottom: keyboard)),
        child: Skin(
          look: Look.of('paper', false),
          child: Frame(
            data: const FrameData(top: 47, barInset: 0, nativeBar: false, homeIndicator: 0, form: WindowForm.phone),
            child: Navigator(onGenerateRoute: (_) => PageRouteBuilder<void>(pageBuilder: (_, _, _) => Material(type: MaterialType.transparency, child: SetupPage(app: app)))),
          ),
        ),
      ),
    );

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  // Widths decide this page.
  setUpAll(loadSystemFont);

  tearDown(() => language = 'zh');

  for (final lang in ['zh', 'en', 'ja', 'zh-Hant']) {
    for (final size in const [Size(360, 640), Size(375, 667)]) {
      for (final step in [1, 2]) {
        testWidgets('$lang: step $step fits ${size.width.toInt()}x${size.height.toInt()}', (tester) async {
          language = lang;
          tester.view.physicalSize = size;
          tester.view.devicePixelRatio = 1;
          addTearDown(tester.view.reset);
          await tester.pumpWidget(_host(AppState()..setup = step, size));
          expect(tester.takeException(), isNull);
        });
      }
    }
  }

  // A OnePlus at 1272x2772 is about 391x853, its keyboard about 330 of that;
  // with an error under the buttons the step is longer still.
  for (final lang in ['zh', 'en']) {
    for (final error in [false, true]) {
      testWidgets('$lang: step 1 with the keyboard up keeps 继续 above it${error ? ', with an error' : ''}', (tester) async {
        language = lang;
        const size = Size(391, 853), kb = 330.0;
        tester.view.physicalSize = size;
        tester.view.devicePixelRatio = 1;
        addTearDown(tester.view.reset);
        final app = AppState()..setup = 1;
        if (error) app.setupError = 'No usable node in this link, nor anything it names: check it, or try another one. ' * 2;
        await tester.pumpWidget(_host(app, size, keyboard: kb));
        expect(tester.takeException(), isNull);
        final next = tester.getRect(find.text(tr('继续', 'Continue')));
        expect(next.bottom, lessThanOrEqualTo(size.height - kb), reason: 'the button is behind the keyboard');
        expect(next.top, greaterThan(0));
        expect(find.text(tr('继续', 'Continue')).hitTestable(), findsOneWidget);
      });
    }
  }
}
