import 'package:flutter/material.dart' show Icons;
import 'package:flutter/widgets.dart';

import '../app/i18n.dart';
import '../app/state.dart';
import '../ui/atoms.dart';
import '../skin/view.dart';
import '../ui/focus.dart';
import '../ui/skin.dart';

/// How much room the window has, which decides the board and the navigation.
/// A window's size can change at any moment (rotation, split screen), so this
/// is never a question of which device the app is on.
enum WindowForm { phone, medium, wide }

/// Under 520 tall, with the bars and margins taken off, the grids can't hold
/// their cards: a phone on its side stays a phone.
WindowForm windowFormOf(Size s) => s.width < 600 || s.height < 520 ? WindowForm.phone : (s.width < 900 ? WindowForm.medium : WindowForm.wide);

/// A big window as wide and short as a TV's.
bool _tvShaped(Size s) => windowFormOf(s) != WindowForm.phone && s.width >= s.height * 1.7;

/// The height a TV-shaped window is drawn at. A TV's screen is 960x540 as
/// Flutter counts it, which only just holds the grid at a phone's sizes; drawn
/// 720 tall it has the room of a desktop window, and the board is the
/// desktop's, at the desktop's sizes.
const tvCanvasHeight = 720.0;

/// How much smaller than Flutter counts it a window is drawn: under 1 for a
/// TV-shaped one shorter than [tvCanvasHeight], 1 for anything else.
double canvasScaleOf(Size s) => _tvShaped(s) && s.height < tvCanvasHeight ? s.height / tvCanvasHeight : 1;

/// A TV-shaped window keeps a thin margin all round, since a TV may draw its
/// picture a little past the edges of the glass; most draw all of it now, so
/// it is less than the 5% the old guidance asked. A system bar along an
/// edge is margin already: [bars] is what they keep, and this only adds what
/// they leave short.
EdgeInsets overscanOf(Size s, [EdgeInsets bars = EdgeInsets.zero]) {
  if (!_tvShaped(s)) return EdgeInsets.zero;
  final h = (s.width * .025).roundToDouble(), v = (s.height * .03).roundToDouble();
  double over(double want, double kept) => want > kept ? want - kept : 0;
  return EdgeInsets.fromLTRB(over(h, bars.left), over(v, bars.top), over(h, bars.right), over(v, bars.bottom));
}

class FrameData {
  const FrameData({required this.top, required this.barInset, required this.nativeBar, required this.homeIndicator, required this.form, this.overscan = EdgeInsets.zero});

  final double top;

  /// The height the floating system bar covers. 0 when Flutter draws the bar.
  final double barInset, homeIndicator;
  final bool nativeBar;
  final WindowForm form;

  /// What a TV may not show: everything that reads or acts stays inside it.
  final EdgeInsets overscan;

  /// Flutter draws the tabs along the top, as the desktop window has them.
  bool get drawnTopBar => !nativeBar && form != WindowForm.phone;

  /// What the board keeps clear above the bar: its height and a small gap.
  double get barReserve => barInset + 9;
}

class Frame extends InheritedWidget {
  const Frame({super.key, required this.data, required super.child});

  final FrameData data;

  static FrameData of(BuildContext context) => context.dependOnInheritedWidgetOfExactType<Frame>()!.data;

  @override
  bool updateShouldNotify(Frame oldWidget) {
    final a = data, b = oldWidget.data;
    return a.top != b.top || a.barInset != b.barInset || a.nativeBar != b.nativeBar || a.homeIndicator != b.homeIndicator || a.form != b.form || a.overscan != b.overscan;
  }
}

Widget pageTitle(Look l, String text) => Padding(
      padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
      child: Text(text, style: l.text(30, weight: 700, display: true, lh: 36)),
    );

/// A page's title that folds to one small line while its list is scrolled
/// down, and opens again as it is scrolled back.
class FoldingTitle extends StatelessWidget {
  const FoldingTitle(this.text, {super.key, required this.folded});
  final String text;
  final bool folded;

  @override
  Widget build(BuildContext context) {
    final l = Skin.of(context);
    return TweenAnimationBuilder<double>(
      tween: Tween(end: folded ? 1 : 0),
      duration: const Duration(milliseconds: 260),
      curve: easeCard,
      builder: (context, t, _) {
        final size = 30 + (17 - 30) * t, lh = 36 + (24 - 36) * t;
        return Padding(
          padding: EdgeInsets.fromLTRB(16, 8 - 4 * t, 16, 4 * t),
          child: Text(text, maxLines: folded ? 1 : null, overflow: folded ? TextOverflow.ellipsis : null, style: l.text(size, weight: 700, display: true, lh: lh)),
        );
      },
    );
  }
}

/// A list page: the list runs under the floating bar, and search and add
/// float just above it, with a fade so rows don't collide with them.
class ListPage extends StatelessWidget {
  const ListPage({super.key, required this.title, required this.list, this.dock, this.dockH = 0, this.marginTop = 8, this.head});

  final String title;

  /// Takes the place of the title, as one that folds does.
  final Widget? head;

  /// Receives the padding the list should leave at its bottom.
  final Widget Function(double bottom) list;
  final Widget? dock;
  final double dockH, marginTop;

  @override
  Widget build(BuildContext context) {
    final l = Skin.of(context);
    final f = Frame.of(context);
    final kb = MediaQuery.viewInsetsOf(context).bottom;
    final clearance = f.barReserve;
    if (!f.nativeBar) {
      return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        head ?? pageTitle(l, title),
        SizedBox(height: marginTop),
        // a focused row stands out past the list's sides
        Expanded(child: ClipRect(clipper: const SideRoomClip(), child: list(10))),
        if (dock != null)
          Container(
            padding: EdgeInsets.fromLTRB(16, 8, 16, kb > 0 ? kb + 8 : 8),
            decoration: BoxDecoration(border: Border(top: BorderSide(color: l.hair))),
            child: dock,
          ),
      ]);
    }
    final dockBottom = kb > f.barInset ? kb + 6 : clearance;
    final fade = clearance + dockH + 20;
    return Stack(fit: StackFit.expand, children: [
      Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        head ?? pageTitle(l, title),
        SizedBox(height: marginTop),
        Expanded(child: ClipRect(clipper: const SideRoomClip(), child: list(dock == null ? clearance + 10 : clearance + dockH + 10))),
      ]),
      if (dock != null) ...[
        Positioned(
          left: 0,
          right: 0,
          bottom: 0,
          height: kb > f.barInset ? dockBottom + dockH + 20 : fade,
          child: IgnorePointer(
            child: DecoratedBox(
              decoration: BoxDecoration(
                gradient: LinearGradient(
                  begin: Alignment.topCenter,
                  end: Alignment.bottomCenter,
                  colors: [l.paper.withValues(alpha: 0), l.paper, l.paper.withValues(alpha: .72)],
                  stops: const [0, .42, 1],
                ),
              ),
            ),
          ),
        ),
        Positioned(left: 16, right: 16, bottom: dockBottom, child: Padding(padding: const EdgeInsets.only(bottom: 6), child: dock)),
      ],
    ]);
  }
}

class Toast extends StatelessWidget {
  const Toast(this.text, {super.key});
  final String text;

  @override
  Widget build(BuildContext context) {
    final l = Skin.of(context);
    return Positioned(
      left: 0,
      right: 0,
      bottom: Frame.of(context).barReserve + 12 + Frame.of(context).overscan.bottom,
      child: IgnorePointer(
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 24),
          child: Center(
            child: Container(
              padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 8),
              decoration: BoxDecoration(color: l.ink, borderRadius: l.br(10)),
              child: Text(text, maxLines: 3, overflow: TextOverflow.ellipsis, textAlign: TextAlign.center, style: l.text(13.5, color: l.paper, lh: 19).copyWith(shadows: const [])),
            ),
          ),
        ),
      ),
    );
  }
}

/// A newer version, as one line over 代理: what the desktop says in its title
/// bar. Closing it is for that version; 设置 goes on offering it.
class UpdateNotice extends StatelessWidget {
  const UpdateNotice({super.key, required this.app});
  final AppState app;

  @override
  Widget build(BuildContext context) {
    final found = app.update;
    if (found == null || !app.updateNotice) return const SizedBox.shrink();
    final l = Skin.of(context);
    return ColoredBox(
      color: l.paper,
      child: hairBottom(
        l,
        Padding(
          padding: const EdgeInsets.only(left: 16, right: 4),
          child: Row(children: [
            Dot(l.accent),
            const SizedBox(width: 8),
            Expanded(child: Line1(tr('新版本 {0}', 'Version {0}', [found.version]), l.text(13.5, weight: 500, lh: 20))),
            Tap(
              onTap: app.openUpdate,
              child: SizedBox(
                height: 44,
                child: Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 8),
                  child: Row(mainAxisSize: MainAxisSize.min, children: [
                    Text(app.updateOpening ? tr('正在检查…', 'Checking…') : tr('去下载', 'Download'), maxLines: 1, style: l.text(13.5, weight: 600, color: l.ink2, lh: 20)),
                    if (!app.updateOpening) Ic('chev', size: 13, color: l.ink2),
                  ]),
                ),
              ),
            ),
            Tap(onTap: app.dismissUpdate, label: tr('关闭', 'Close'), child: SizedBox(width: 40, height: 44, child: Center(child: Ic('x', size: 18, color: l.ink2)))),
          ]),
        ),
      ),
    );
  }
}

/// Android has no system tab bar to host, so Flutter draws Material 3's. It
/// follows the skin. iOS uses the real one, from the native shell.
class AndroidBar extends StatelessWidget {
  const AndroidBar({super.key, required this.app, this.focus});
  final AppState app;

  /// One node per tab, for a remote's Back to bring focus to.
  final List<FocusNode>? focus;

  static List<(IconData, String)> get items => [
        (Icons.speed, tr('代理', 'Proxy')),
        (Icons.graphic_eq, tr('活动', 'Activity')),
        (Icons.layers, 'Provider'),
        (Icons.settings, tr('设置', 'Settings')),
      ];

  @override
  Widget build(BuildContext context) {
    final l = Skin.of(context);
    // Three-button navigation sits right under the labels at its bare inset
    // (48dp), where a gesture handle's (about 24dp) is mostly empty already.
    final inset = MediaQuery.paddingOf(context).bottom;
    final bar = Container(
      padding: EdgeInsets.fromLTRB(8, 10, 8, inset >= 40 ? inset + 6 : (inset > 0 ? inset : 12)),
      decoration: BoxDecoration(color: l.card, border: Border(top: BorderSide(color: l.hair2))),
      child: Row(children: [
        for (final (i, it) in items.indexed)
          Expanded(
            child: KeyTarget(onActivate: () => app.selectTab(i), onLit: (lit) {
              if (lit && app.tab != i) app.selectTab(i);
            }, radius: 16, focusNode: focus?[i], child: GestureDetector(
              behavior: HitTestBehavior.opaque,
              onTap: () => app.selectTab(i),
              child: Column(mainAxisSize: MainAxisSize.min, children: [
                Stack(clipBehavior: Clip.none, alignment: Alignment.center, children: [
                  Adorn(
                    target: 'tab-track',
                    seed: i,
                    radius: l.r(16),
                    // on the pill of the tab that's open, none where there's no pill
                    show: app.tab == i,
                    child: AnimatedContainer(
                      duration: const Duration(milliseconds: 240),
                      curve: const Cubic(.2, 0, 0, 1),
                      width: app.tab == i ? 64 : 26,
                      height: 32,
                      decoration: BoxDecoration(color: app.tab == i ? l.accent.withValues(alpha: .34) : const Color(0x00000000), borderRadius: l.br(16)),
                    ),
                  ),
                  Icon(it.$1, size: 24, color: app.tab == i ? l.ink : l.ink2),
                  if (i == 2) Positioned(top: 1, right: 16, child: Dot(l.warn)),
                  if (i == 3 && app.update != null) Positioned(top: 1, right: 16, child: Dot(l.accent)),
                ]),
                const SizedBox(height: 3),
                Text(it.$2, maxLines: 1, style: l.text(12, weight: app.tab == i ? 700 : 500, color: app.tab == i ? l.ink : l.ink2, lh: 16).copyWith(shadows: const [])),
              ]),
            )),
          ),
      ]),
    );
    // the pack's drawings along the bar: Christmas's snowbank lies on its top edge
    return Adorn(target: 'tab-bar', radius: 0, seed: 7, child: bar);
  }
}

/// The tabs on a big Android window: the desktop's segmented row, along the top.
class TopTabs extends StatelessWidget {
  const TopTabs({super.key, required this.app, this.focus});
  final AppState app;

  /// One node per tab, for a remote's Back to bring focus to.
  final List<FocusNode>? focus;

  @override
  Widget build(BuildContext context) {
    final l = Skin.of(context);
    return SizedBox(
      height: 50,
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 14),
        child: Row(children: [
          Container(
            padding: const EdgeInsets.all(3),
            decoration: BoxDecoration(color: l.hair2, borderRadius: l.br(10)),
            child: Row(mainAxisSize: MainAxisSize.min, children: [
              for (final (i, it) in AndroidBar.items.indexed)
                // Focused, a tab inverts; the one shown keeps a mark then. A
                // remote shows a tab's page as it gets there, no OK needed.
                KeyTarget(
                  onActivate: () => app.selectTab(i),
                  onLit: (lit) {
                    if (lit && app.tab != i) app.selectTab(i);
                  },
                  radius: 7,
                  focusNode: focus?[i],
                  look: FocusLook.invert,
                  child: GestureDetector(
                    behavior: HitTestBehavior.opaque,
                    onTap: () => app.selectTab(i),
                    child: Builder(builder: (context) {
                      final lit = focusLit(context), on = app.tab == i;
                      final inv = invertedOf(l, fill: on ? l.accent : null);
                      return AnimatedContainer(
                        duration: lit || keyDriven ? focusMotion(context) : const Duration(milliseconds: 200),
                        curve: focusCurve,
                        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 6),
                        decoration: BoxDecoration(color: lit ? inv.fill : (on ? l.accent : const Color(0x00000000)), borderRadius: l.br(7)),
                        child: Stack(clipBehavior: Clip.none, alignment: Alignment.center, children: [
                          Row(mainAxisSize: MainAxisSize.min, children: [
                            invertContent(lit ? inv.on : null, Text(it.$2, maxLines: 1, style: l.text(13, weight: 600, color: on ? l.onAccent : l.ink2, lh: 18).copyWith(shadows: const []))),
                            if (i == 2) ...[const SizedBox(width: 6), Dot(l.warn)],
                          ]),
                          if (lit && on) Positioned(bottom: -4, child: selectedMark(l)),
                        ]),
                      );
                    }),
                  ),
                ),
            ]),
          ),
        ]),
      ),
    );
  }
}

/// A row's hairline, along its bottom edge.
Widget hairBottom(Look l, Widget child) => DecoratedBox(decoration: BoxDecoration(border: Border(bottom: BorderSide(color: l.hair2))), child: child);

/// A row's hairline, along its top edge.
Widget hairTop(Look l, Widget child) => DecoratedBox(decoration: BoxDecoration(border: Border(top: BorderSide(color: l.hair2))), child: child);

Widget eyebrow(Look l, String text) => Text(text, style: l.text(12, weight: 500, color: l.mute, lh: 18, ls: .08));
