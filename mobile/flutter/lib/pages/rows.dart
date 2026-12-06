import 'package:flutter/rendering.dart' show ScrollCacheExtent, ScrollDirection;
import 'package:flutter/widgets.dart';

import '../app/i18n.dart';
import '../ui/atoms.dart';
import '../ui/skin.dart';
import 'frame.dart';

Widget rowLabel(Look l, String a, String? sub) => Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      Text(a, style: l.text(15, lh: 21)),
      if (sub != null && sub.isNotEmpty) Text(sub, style: l.text(12.5, color: l.mute, lh: 17)),
    ]);

/// A row that opens or picks something. No `onTap` is a row that only says.
/// `dot` marks a row that has news.
Widget navRow(Look l, String a, String b, {String? sub, VoidCallback? onTap, Color? dot}) {
  final row = hairBottom(
    l,
    Container(
      constraints: const BoxConstraints(minHeight: 48),
      padding: const EdgeInsets.symmetric(vertical: 6),
      child: Row(children: [
        if (dot != null) ...[Dot(dot), const SizedBox(width: 8)],
        Expanded(child: rowLabel(l, a, sub)),
        const SizedBox(width: 12),
        ConstrainedBox(constraints: const BoxConstraints(maxWidth: 150), child: Text(b, maxLines: 1, overflow: TextOverflow.ellipsis, style: l.text(14, color: l.mute, lh: 20))),
        if (onTap != null) ...[const SizedBox(width: 4), Ic('chev', size: 15, color: l.mute)],
      ]),
    ),
  );
  return onTap == null ? row : Tap(onTap: onTap, bleed: 12, child: row);
}

Widget toggleRow(Look l, String a, bool on, VoidCallback onTap, {String? sub}) => hairBottom(
      l,
      Container(
        constraints: const BoxConstraints(minHeight: 48),
        padding: const EdgeInsets.symmetric(vertical: 6),
        child: Row(children: [
          Expanded(child: rowLabel(l, a, sub)),
          const SizedBox(width: 12),
          Toggle(on: on, onTap: onTap, scale: .82, label: a),
        ]),
      ),
    );

Widget section(Look l, String title, List<Widget> kids, {double top = 18}) => Padding(
      padding: EdgeInsets.fromLTRB(16, top, 16, 4),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [eyebrow(l, title), ...kids]),
    );

/// A page pushed inside 设置: title on top, back and actions by the thumb.
/// With `fold`, the title folds to one line while the list is scrolled down,
/// as the desktop's group detail does; a list too short to scroll keeps it open.
class SubPage extends StatefulWidget {
  const SubPage({super.key, required this.title, required this.children, this.actions = const [], this.dockChild, this.eager = false, this.fold = false});

  final String title;
  final List<Widget> children;
  final List<Widget> actions;

  /// Takes the middle of the dock, where the actions would go.
  final Widget? dockChild;

  /// Lays out every row, so that one further down can be scrolled to.
  final bool eager;

  final bool fold;

  @override
  State<SubPage> createState() => _SubPageState();
}

/// How far a list has to scroll for its title to fold: more than folding
/// gives back, so a list that only just scrolls doesn't fold and then fit.
const _foldRoom = 40.0;

class _SubPageState extends State<SubPage> {
  bool _folded = false;

  void _setFolded(bool v) {
    if (v != _folded) setState(() => _folded = v);
  }

  bool _scrolled(ScrollNotification n) {
    if (n.depth != 0 || n.metrics.axis != Axis.vertical) return false;
    final m = n.metrics;
    if (m.maxScrollExtent <= _foldRoom || m.pixels <= 0) {
      _setFolded(false);
    } else if (n is UserScrollNotification) {
      if (n.direction == ScrollDirection.reverse) _setFolded(true);
      if (n.direction == ScrollDirection.forward) _setFolded(false);
    } else if (n is ScrollUpdateNotification && n.dragDetails != null) {
      final d = n.scrollDelta ?? 0;
      if (d > 2) _setFolded(true);
      if (d < -2) _setFolded(false);
    }
    return false;
  }

  @override
  Widget build(BuildContext context) {
    final l = Skin.of(context);
    final w = widget;
    Widget list(double bottom) => ListView(scrollCacheExtent: w.eager ? const ScrollCacheExtent.pixels(100000) : null, padding: EdgeInsets.only(bottom: bottom), clipBehavior: Clip.none, keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag, children: w.children);
    return ColoredBox(
      color: l.paper,
      child: ListPage(
        title: w.title,
        head: w.fold ? FoldingTitle(w.title, folded: _folded) : null,
        marginTop: 0,
        dockH: 50,
        dock: Row(children: [
          IconBox('chev', flip: true, label: tr('返回', 'Back'), onTap: () => Navigator.of(context).maybePop()),
          const SizedBox(width: 8),
          Expanded(child: w.dockChild ?? Row(mainAxisAlignment: MainAxisAlignment.end, children: w.actions)),
        ]),
        list: (bottom) => w.fold ? NotificationListener<ScrollNotification>(onNotification: _scrolled, child: list(bottom)) : list(bottom),
      ),
    );
  }
}
