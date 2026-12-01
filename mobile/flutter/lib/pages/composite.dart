import 'package:flutter/rendering.dart' show OverflowBoxFit;
import 'package:flutter/widgets.dart';

import '../app/i18n.dart';
import '../app/sample.dart';
import '../app/state.dart';
import '../ui/atoms.dart';
import '../ui/focus.dart';
import '../ui/skin.dart';
import 'frame.dart';
import 'rows.dart';

// Composite nodes (#152), as the desktop makes them (ui_composite.go): a
// landing, a node link pasted in or another provider's node, reached
// through an entry, one node of a provider or the fastest of it. The form
// is one sheet; what it picks from opens in the same sheet, so nothing
// typed is lost on the way.

/// A provider a composite node can take a segment from, with its nodes.
class _Seg {
  _Seg.from(Map m)
      : id = m['id'] as String,
        name = m['name'] as String? ?? '',
        subscription = m['subscription'] == true,
        nodes = [for (final n in m['nodes'] as List? ?? const []) _SegNode.from(n as Map)];

  final String id, name;
  final bool subscription;
  final List<_SegNode> nodes;
}

/// One node of a _Seg: its name in its provider's file, and what people read.
class _SegNode {
  _SegNode.from(Map m)
      : name = m['name'] as String,
        display = m['display'] as String? ?? m['name'] as String,
        type = (m['type'] as String? ?? '').toLowerCase(),
        udp = m['udp'] == true;

  final String name, display, type;
  final bool udp;
}

/// The kinds of node that carry everything over UDP (provider.AllUDP).
const _udpOnly = {'hysteria', 'hysteria2', 'hy2', 'tuic', 'wireguard', 'wg'};

/// Opens the form: for composite node p, or with none for a new one.
Future<void> compositeSheet(AppState app, [ProviderInfo? p]) async {
  final out = await app.ask('segments');
  if (out is! List) return;
  final segs = [for (final s in out) _Seg.from(s as Map)];
  app.showSheet((_) => _ChainForm(app: app, segs: segs, p: p));
}

/// What a composite node's row says it is made of, in a line.
String chainLine(ProviderChain c) =>
    tr('入口 {0} · {1} → 落地 {2}', 'Entry {0} · {1} → landing {2}', [c.entryName, c.entry.isEmpty ? tr('自动最快', 'fastest') : c.entry, c.landing]);

/// What the form picks from, shown in its place.
class _Pick {
  const _Pick(this.title, this.options, this.value, this.onPick);
  final String title;
  final List<(String, String)> options; // value, words
  final String value;
  final void Function(String) onPick;
}

class _ChainForm extends StatefulWidget {
  const _ChainForm({required this.app, required this.segs, this.p});
  final AppState app;
  final List<_Seg> segs;
  final ProviderInfo? p;

  @override
  State<_ChainForm> createState() => _ChainFormState();
}

class _ChainFormState extends State<_ChainForm> {
  final _link = TextEditingController();
  String _from = ''; // the landing's provider, '' for a link pasted in
  String _landing = ''; // the landing node's name in _from's file
  String _entryFrom = '';
  String _entry = ''; // the entry node's name; '' the fastest
  bool _hadLink = false; // the node changed has a link: left empty, it stays
  String _linkKind = '';
  String? _err;
  bool _busy = false;
  _Pick? _pick;

  String? get _id => widget.p?.id;

  @override
  void initState() {
    super.initState();
    final c = widget.p?.chain;
    if (c != null) {
      _from = c.landingFrom;
      _landing = c.landing;
      _entryFrom = c.entryFrom;
      _entry = c.entry;
      _hadLink = c.landingFrom.isEmpty;
      _linkKind = c.landingKind;
    } else {
      // The fastest of the first subscription, as on the desktop.
      final sub = widget.segs.where((s) => s.subscription);
      _entryFrom = sub.isNotEmpty ? sub.first.id : (widget.segs.isNotEmpty ? widget.segs.first.id : '');
    }
  }

  @override
  void dispose() {
    _link.dispose();
    super.dispose();
  }

  _Seg? _seg(String id) {
    for (final s in widget.segs) {
      if (s.id == id) return s;
    }
    return null;
  }

  String _nodeWord(String from, String name) {
    for (final n in _seg(from)?.nodes ?? const <_SegNode>[]) {
      if (n.name == name) return n.display;
    }
    return name;
  }

  /// A choice made in a provider that is gone, or of a node it no longer
  /// has, falls back to what there is.
  void _settle() {
    final segs = widget.segs;
    if (_from.isNotEmpty && _seg(_from) == null) _from = '';
    final lands = _seg(_from)?.nodes ?? const <_SegNode>[];
    if (_from.isNotEmpty && !lands.any((n) => n.name == _landing) && lands.isNotEmpty) _landing = lands.first.name;
    if (segs.isNotEmpty && _seg(_entryFrom) == null) {
      _entryFrom = segs.first.id;
      _entry = '';
    }
    if (_entry.isNotEmpty && !(_seg(_entryFrom)?.nodes.any((n) => n.name == _entry) ?? false)) _entry = '';
  }

  /// The landing's kind: the link's scheme, or the chosen node's type.
  String _landingKind() {
    if (_from.isEmpty) {
      final t = _link.text.trim();
      if (t.isEmpty && _hadLink) return _linkKind;
      final i = t.indexOf('://');
      return i < 0 ? '' : t.substring(0, i).toLowerCase();
    }
    for (final n in _seg(_from)?.nodes ?? const <_SegNode>[]) {
      if (n.name == _landing) return n.type;
    }
    return '';
  }

  /// What the form says of UDP through its entry, and whether it's bad.
  (String, bool)? _note() {
    final kind = _landingKind();
    final udpOnly = _udpOnly.contains(kind);
    if (_entry.isEmpty) {
      return udpOnly ? (tr('{0} 落地只走 UDP：只在支持 UDP 的节点里选最快的', 'A {0} landing goes by UDP alone: the fastest is picked among the nodes that carry UDP', [kind]), false) : null;
    }
    for (final n in _seg(_entryFrom)?.nodes ?? const <_SegNode>[]) {
      if (n.name != _entry || n.udp) continue;
      if (udpOnly) {
        return (tr('这个入口不支持 UDP，而 {0} 落地只走 UDP：这样什么都连不上', "This entry doesn't carry UDP, and a {0} landing goes by UDP alone: nothing would get through", [kind]), true);
      }
      return (tr('这个入口不支持 UDP：游戏、语音通话这类 UDP 流量会走不通', "This entry doesn't carry UDP: games, calls and other UDP traffic won't get through"), false);
    }
    return null;
  }

  void _open(String title, List<(String, String)> options, String value, void Function(String) onPick) =>
      setState(() => _pick = _Pick(title, options, value, (v) => setState(() {
            onPick(v);
            _pick = null;
          })));

  Future<void> _submit() async {
    if (_busy || widget.segs.isEmpty) return;
    setState(() {
      _busy = true;
      _err = null;
    });
    final chain = {'landingFrom': _from, 'landing': _from.isEmpty ? '' : _landing, 'entryFrom': _entryFrom, 'entry': _entry};
    final err = await widget.app.saveComposite(chain, _from.isEmpty ? _link.text.trim() : '', id: _id);
    if (!mounted) return;
    if (err == null) {
      widget.app.closeSheet();
      return;
    }
    setState(() {
      _busy = false;
      _err = err;
    });
  }

  @override
  Widget build(BuildContext context) {
    final l = Skin.of(context);
    final pick = _pick;
    if (pick != null) return _PickIn(pick: pick, onBack: () => setState(() => _pick = null));
    _settle();
    final segs = widget.segs;
    final names = [for (final s in segs) (s.id, s.name)];
    final note = _note();
    Widget head(String t) => Padding(padding: const EdgeInsets.only(top: 12), child: eyebrow(l, t));
    return Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
      Text(_id == null ? tr('新建复合节点', 'New composite node') : tr('修改复合节点', 'Change composite node'), style: l.text(15, weight: 700, lh: 21)),
      // Clipped above and below, so what scrolls up goes under the title
      // rather than over it; the sides keep room for a remote's focus.
      Flexible(
        child: ClipRect(clipper: const SideRoomClip(), child: ListView(shrinkWrap: true, clipBehavior: Clip.none, keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag, children: [
          Padding(
            padding: const EdgeInsets.only(top: 2),
            child: Text(
                tr('先连上入口，再从落地节点出去。落地节点在国内直连不上，或者想用自己的家宽、VPS 当出口时用。之后它和别的节点一样，可以选、可以放进路由组。',
                    "Connects to the entry first, then goes out by the landing node: for a landing you can't reach directly, or your own home line or VPS as the exit. After that it's a node like any other, to pick or put in a route group."),
                style: l.text(12.5, color: l.mute, lh: 17)),
          ),
          head(tr('落地', 'Landing')),
          navRow(l, tr('落地从哪来', 'Where the landing comes from'), _from.isEmpty ? tr('粘贴一条节点链接', 'Paste a node link') : _seg(_from)!.name,
              onTap: () => _open(tr('落地从哪来', 'Where the landing comes from'), [('', tr('粘贴一条节点链接', 'Paste a node link')), ...names], _from, (v) => _from = v)),
          if (_from.isEmpty)
            Container(
              margin: const EdgeInsets.only(top: 8),
              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 11),
              decoration: BoxDecoration(color: l.paper2, borderRadius: l.br(11)),
              child: BareField(
                hint: _hadLink ? tr('留空就用原来的链接', 'Leave it empty to keep the link it has') : tr('落地节点的链接：ss://、vmess://、trojan://、hysteria2:// …', "The landing node's link: ss://, vmess://, trojan://, hysteria2:// …"),
                label: tr('落地节点链接', 'Landing node link'),
                controller: _link,
                maxLines: 3,
                keyboardType: TextInputType.url,
                onChanged: (_) => setState(() {}),
              ),
            )
          else
            navRow(l, tr('落地节点', 'Landing node'), _nodeWord(_from, _landing),
                onTap: () => _open(tr('落地节点', 'Landing node'), [for (final n in _seg(_from)!.nodes) (n.name, n.display)], _landing, (v) => _landing = v)),
          head(tr('入口', 'Entry')),
          if (segs.isEmpty)
            Padding(padding: const EdgeInsets.only(top: 6), child: Text(tr('还没有可以当入口的节点：先添加一个订阅', 'No node to be the entry yet: add a subscription first'), style: l.text(13, color: l.warnT, lh: 18)))
          else ...[
            navRow(l, tr('入口在哪个提供商', "The entry's provider"), _seg(_entryFrom)?.name ?? '—',
                onTap: () => _open(tr('入口在哪个提供商', "The entry's provider"), names, _entryFrom, (v) {
                      if (v != _entryFrom) _entry = '';
                      _entryFrom = v;
                    })),
            navRow(l, tr('入口节点', 'Entry node'), _entry.isEmpty ? tr('自动选最快的节点（推荐）', 'The fastest node, picked by itself (recommended)') : _nodeWord(_entryFrom, _entry),
                onTap: () => _open(tr('入口节点', 'Entry node'), [('', tr('自动选最快的节点（推荐）', 'The fastest node, picked by itself (recommended)')), for (final n in _seg(_entryFrom)?.nodes ?? const <_SegNode>[]) (n.name, n.display)], _entry, (v) => _entry = v)),
          ],
          if (note != null) Padding(padding: const EdgeInsets.only(top: 8), child: Text(note.$1, style: l.text(12.5, color: note.$2 ? l.warnT : l.mute, lh: 17))),
          if (_err != null) Padding(padding: const EdgeInsets.only(top: 8), child: Text(_err!, style: l.text(12.5, color: l.signalT, lh: 17))),
        ])),
      ),
      const SizedBox(height: 12),
      Row(children: [
        Expanded(child: Btn(tr('取消', 'Cancel'), expand: true, minH: 44, onTap: widget.app.closeSheet)),
        const SizedBox(width: 8),
        Expanded(
          child: Btn(
            _id == null ? tr('创建', 'Create') : tr('保存', 'Save'),
            kind: BtnKind.accent,
            expand: true,
            minH: 44,
            onTap: segs.isEmpty || _busy ? null : _submit,
            child: _busy ? Shim(active: true, child: Text(_id == null ? tr('创建', 'Create') : tr('保存', 'Save'), maxLines: 1, style: l.text(14, weight: 600, color: l.onAccent, lh: 19))) : null,
          ),
        ),
      ]),
    ]);
  }
}

/// A list the form picks from, in the sheet in the form's place; 返回 goes
/// back to the form as it was.
class _PickIn extends StatelessWidget {
  const _PickIn({required this.pick, required this.onBack});
  final _Pick pick;
  final VoidCallback onBack;

  @override
  Widget build(BuildContext context) {
    final l = Skin.of(context);
    return FocusLevel(
      initial: 'picked',
      child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
        Row(children: [
          IconBox('chev', flip: true, label: tr('返回', 'Back'), onTap: onBack),
          const SizedBox(width: 8),
          Expanded(child: Line1(pick.title, l.text(15, weight: 700, lh: 21))),
        ]),
        const SizedBox(height: 6),
        Flexible(
          child: ClipRect(
            clipper: const SideRoomClip(),
            child: LayoutBuilder(
              builder: (context, c) => OverflowBox(
                fit: OverflowBoxFit.deferToChild,
                minWidth: c.maxWidth + 24,
                maxWidth: c.maxWidth + 24,
                child: ListView(shrinkWrap: true, padding: const EdgeInsets.symmetric(horizontal: 12), clipBehavior: Clip.none, children: [
                  for (final (v, words) in pick.options)
                    FocusMark(v == pick.value ? 'picked' : '', child: Tap(
                      bleed: 12,
                      onTap: () => pick.onPick(v),
                      child: Container(
                        constraints: const BoxConstraints(minHeight: 48),
                        padding: const EdgeInsets.symmetric(vertical: 6),
                        decoration: BoxDecoration(border: Border(bottom: BorderSide(color: l.hair2))),
                        child: Row(children: [
                          Expanded(child: Text(words, maxLines: 2, overflow: TextOverflow.ellipsis, style: l.text(15, lh: 21))),
                          if (v == pick.value) Ic('check', size: 18, color: l.ink),
                        ]),
                      ),
                    )),
                ]),
              ),
            ),
          ),
        ),
      ]),
    );
  }
}
