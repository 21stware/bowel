import 'package:flutter/rendering.dart';
import 'package:flutter/services.dart' show Clipboard, ClipboardData;
import 'package:flutter/widgets.dart';

import '../app/i18n.dart';
import '../app/sample.dart';
import '../app/shell.dart';
import '../app/shown.dart';
import '../app/state.dart';
import '../ui/atoms.dart';
import '../ui/skin.dart';
import 'composite.dart';
import 'frame.dart';
import 'receive.dart';
import 'sheet.dart';

const _open = Duration(milliseconds: 300);

class ProvidersPage extends StatefulWidget {
  const ProvidersPage({super.key, required this.app});

  final AppState app;

  @override
  State<ProvidersPage> createState() => _ProvidersPageState();
}

class _ProvidersPageState extends State<ProvidersPage> {
  final _scroll = ScrollController();
  final _metas = <int, GlobalKey>{};

  @override
  void dispose() {
    _scroll.dispose();
    super.dispose();
  }

  void _toggle(int i) {
    final app = widget.app;
    final opening = app.openProvider != i;
    app.set(() {
      app.openProvider = opening ? i : null;
      app.providerQuery = '';
    });
    if (!opening) return;
    // Closing the provider above this one pulls this one upward; bring its
    // first lines back so opening never lands in the middle of a list.
    Future.delayed(_open + const Duration(milliseconds: 140), () {
      if (!mounted || widget.app.openProvider != i || !_scroll.hasClients) return;
      final box = _metas[i]?.currentContext?.findRenderObject();
      if (box == null) return;
      final viewport = RenderAbstractViewport.maybeOf(box);
      if (viewport == null) return;
      final wanted = viewport.getOffsetToReveal(box, 0).offset - 45;
      if (_scroll.offset > wanted) {
        _scroll.animateTo(wanted < 0 ? 0 : wanted, duration: const Duration(milliseconds: 360), curve: easeCard);
      }
    });
  }

  /// A TV with no Provider yet shows its address for a phone on the page,
  /// only while the page is in front: the tabs stay built, and the address
  /// times out.
  bool _phoneFirst(AppState app) => Shell.instance.tv && providers.isEmpty && app.tab == 2;

  Widget _dock(Look l, AppState app) {
    final i = app.openProvider;
    final p = i == null ? null : providers[i];
    if (p != null && p.long) {
      return Row(children: [
        Expanded(
          child: SearchField(
            key: ValueKey('search-$i'),
            hint: tr('在 {0} 个节点里搜索', 'Search {0} nodes', [providerNodes(p).length]),
            label: tr('搜索节点', 'Search nodes'),
            onChanged: (v) => app.set(() => app.providerQuery = v),
          ),
        ),
        const SizedBox(width: 8),
        Btn(tr('测速', 'Test'), minH: 44, padH: 13, fontSize: 13.5, onTap: app.providerTesting ? null : app.testProvider, child: app.providerTesting ? Shim(active: true, child: Text(tr('测速中', 'Testing'), maxLines: 1, style: l.text(13.5, weight: 600, lh: 19))) : null),
      ]);
    }
    Widget square(String icon, String label, VoidCallback onTap) => Tap(
          onTap: onTap,
          label: label,
          child: Container(width: 46, height: 44, alignment: Alignment.center, decoration: BoxDecoration(color: l.paper2, borderRadius: l.br(11)), child: Ic(icon, color: l.ink2)),
        );
    // Only what this device can do. On a TV sending from a phone is the way
    // to add, so it sits in the bar, and the clipboard, which a TV hardly
    // has, isn't offered.
    final dev = Shell.instance;
    return Row(children: [
      Expanded(child: SearchField(key: const ValueKey('add'), controller: app.providerField, hint: tr('粘贴订阅链接或节点链接', 'Paste a subscription or node link'), label: tr('添加 Provider', 'Add Provider'), icon: false, onSubmitted: app.addProvider)),
      if (dev.tv && !_phoneFirst(app)) ...[const SizedBox(width: 8), Btn(tr('从手机发送链接', 'Send a link from a phone'), kind: BtnKind.outline, minH: 44, padH: 13, fontSize: 13.5, onTap: () => receiveSheet(app))],
      if (dev.camera) ...[const SizedBox(width: 8), square('scan', tr('扫描二维码', 'Scan QR code'), app.scanLink)],
      const SizedBox(width: 8),
      square('more', tr('更多添加方式', 'More ways to add'), () => pickSheet<String>(app, tr('添加或更新', 'Add or update'), [
            if (!dev.tv) PickOption('phone', tr('从手机发送链接', 'Send a link from a phone'), sub: tr('手机扫码后粘贴，不用在这里输入', 'Paste it on a phone instead of typing it here')),
            if (dev.files) PickOption('file', tr('选择 YAML 文件', 'Choose a YAML file')),
            if (dev.images) PickOption('image', tr('从相册识别二维码', 'Read a QR code from Photos')),
            if (!dev.tv) PickOption('paste', tr('粘贴剪贴板里的链接', 'Paste link from clipboard')),
            PickOption('chain', tr('复合节点…', 'Composite node…'), sub: tr('先经过一个节点（入口），再从另一个节点（落地）出去', 'Go through one node (the entry), then out by another (the landing)')),
            PickOption('all', tr('更新全部订阅', 'Update all subscriptions')),
          ], (v) {
            switch (v) {
              case 'phone':
                receiveSheet(app);
              case 'file':
                app.addFile();
              case 'image':
                app.addFromImage();
              case 'paste':
                app.addFromClipboard();
              case 'chain':
                compositeSheet(app);
              case 'all':
                app.updateAllProviders();
            }
          })),
    ]);
  }

  @override
  Widget build(BuildContext context) {
    final app = widget.app;
    final l = Skin.of(context);
    return ListPage(
      title: 'Provider',
      dock: _dock(l, app),
      dockH: 66,
      list: (bottom) => CustomScrollView(
        clipBehavior: Clip.none,
        controller: _scroll,
        keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
        slivers: [
          // A TV with none yet: its address for a phone is there from the
          // start, no button away. It stops with the page or the first link.
          if (_phoneFirst(app)) SliverPadding(padding: const EdgeInsets.fromLTRB(16, 4, 16, 0), sliver: SliverToBoxAdapter(child: ReceivePanel(app: app, inline: true))),
          for (final (i, p) in providers.indexed)
            _ProviderTile(
              key: ValueKey(p.id.isEmpty ? p.name : p.id),
              app: app,
              index: i,
              p: p,
              metaKey: _metas.putIfAbsent(i, () => GlobalKey()),
              onToggle: () => _toggle(i),
            ),
          SliverPadding(padding: EdgeInsets.only(bottom: bottom)),
        ],
      ),
    );
  }
}

/// An auto-update interval of m minutes, in words.
String _autoWord(int m) => switch (m) {
  0 => tr('不自动更新', 'Never'),
  60 => tr('每小时', 'Hourly'),
  1440 => tr('每天', 'Daily'),
  10080 => tr('每周', 'Weekly'),
  _ when m % 60 != 0 => tr('每 {0} 分钟', 'Every {0} minutes', [m]),
  _ => tr('每 {0} 小时', 'Every {0} hours', [m ~/ 60]),
};

void _share(AppState app, ProviderInfo p) async {
  final out = await app.ask('shareProvider', {'id': p.id});
  if (out is! Map) return;
  if (out['error'] != null) {
    app.say(out['error'] as String, ms: 4000);
    return;
  }
  final text = out['text'] as String;
  final rows = (out['rows'] as List? ?? const []).cast<String>();
  app.showSheet((context) {
    final l = Skin.of(context);
    return Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
      Text(tr('分享 {0}', 'Share {0}', [p.name]), style: l.text(15, weight: 700, lh: 21)),
      const SizedBox(height: 4),
      Text(tr('这个链接等同于这个 Provider 的账号，只发给信任的人。', 'This link works like the account for this Provider. Only send it to people you trust.'), style: l.text(12.5, color: l.mute, lh: 17)),
      const SizedBox(height: 12),
      if (rows.isNotEmpty)
        Center(
          child: Container(
            padding: const EdgeInsets.all(12),
            decoration: BoxDecoration(color: const Color(0xFFFFFFFF), borderRadius: l.br(12)),
            child: SizedBox(width: 216, height: 216, child: CustomPaint(painter: QRPainter(rows))),
          ),
        )
      else
        Text(tr('内容太长，放不进二维码。', 'Too long to fit in a QR code.'), style: l.text(13.5, color: l.ink2, lh: 19)),
      const SizedBox(height: 12),
      Btn(tr('复制链接', 'Copy link'), kind: BtnKind.accent, expand: true, minH: 44, onTap: () {
        Clipboard.setData(ClipboardData(text: text));
        app.closeSheet();
        app.say(tr('已复制', 'Copied'));
      }),
    ]);
  });
}

void _more(AppState app, ProviderInfo p) {
  pickSheet<String>(app, p.name, [
    if (p.chain != null) PickOption('chain', tr('修改入口和落地', 'Change entry and landing')),
    PickOption('rename', tr('重命名', 'Rename')),
    if (providers.length > 1) PickOption('order', tr('调整顺序', 'Reorder'), sub: tr('节点按 Provider 的顺序排列', 'Nodes are listed in Provider order')),
    if (p.shareable) PickOption('share', tr('分享', 'Share')),
    if (p.subscription) PickOption('auto', tr('自动更新', 'Auto update'), sub: _autoWord(p.autoUpdate)),
    PickOption('enable', p.enabled ? tr('停用', 'Disable') : tr('启用', 'Enable'), sub: p.enabled ? tr('它的节点不再参与路由', 'Its nodes leave every route') : null),
    PickOption('delete', tr('删除', 'Delete'), danger: true),
  ], (v) {
    switch (v) {
      case 'chain':
        compositeSheet(app, p);
      case 'rename':
        inputSheet(app, tr('重命名', 'Rename'), (t) {
          if (t.isNotEmpty) app.renameProvider(p, t);
        }, initial: p.name);
      case 'order':
        _orderSheet(app, p);
      case 'share':
        _share(app, p);
      case 'auto':
        pickSheet<int>(app, tr('自动更新', 'Auto update'), [for (final m in const [0, 30, 60, 360, 720, 1440, 10080]) PickOption(m, _autoWord(m))], (m) => app.setProviderAuto(p, m), value: p.autoUpdate);
      case 'enable':
        app.setProviderEnabled(p, !p.enabled);
      case 'delete':
        confirmSheet(app, tr('删除 {0}', 'Delete {0}', [p.name]), tr('删除', 'Delete'), () => app.deleteProvider(p), body: tr('它的 {0} 个节点会一起移除。', 'Its {0} nodes are removed with it.', [p.nodes]));
    }
  });
}

/// The Providers in their order, each with 上移 and 下移, as the desktop's
/// list is dragged: their nodes are listed in this order everywhere. `from`,
/// the one it was opened from, stands out. It stays open while they move.
void _orderSheet(AppState app, ProviderInfo from) {
  app.showSheet((context) {
    final l = Skin.of(context);
    final list = providers;
    Widget small(String icon, String label, VoidCallback? onTap) =>
        Tap(onTap: onTap, label: label, child: SizedBox(width: 44, height: 44, child: Center(child: Ic(icon, size: 18, color: onTap == null ? l.faint : l.ink2))));
    return Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
      Text(tr('调整顺序', 'Reorder'), style: l.text(15, weight: 700, lh: 21)),
      const SizedBox(height: 2),
      Text(tr('节点按这个顺序排列，路由组里也是。', 'Nodes are listed in this order, in route groups too.'), style: l.text(12.5, color: l.mute, lh: 17)),
      const SizedBox(height: 6),
      Flexible(
        child: ListView(shrinkWrap: true, children: [
          for (final (i, p) in list.indexed)
            hairBottom(
              l,
              Container(
                key: ValueKey(p.id.isEmpty ? p.name : p.id),
                constraints: const BoxConstraints(minHeight: 48),
                child: Row(children: [
                  SizedBox(width: 22, child: Text('${i + 1}', style: l.text(13, color: l.mute, lh: 18))),
                  Expanded(child: Line1(p.name, l.text(15, weight: (p.id.isNotEmpty ? p.id == from.id : p.name == from.name) ? 600 : 400, color: p.enabled ? l.ink : l.mute, lh: 21))),
                  small('up', tr('上移', 'Move up'), i == 0 ? null : () => app.moveProvider(p, i - 1)),
                  small('down', tr('下移', 'Move down'), i == list.length - 1 ? null : () => app.moveProvider(p, i + 1)),
                ]),
              ),
            ),
        ]),
      ),
    ]);
  });
}

Widget _tinyActs(Look l, AppState app, ProviderInfo p, {String? note}) {
  Widget tiny(String t, BtnKind k, VoidCallback onTap) => Padding(padding: const EdgeInsets.only(left: 6), child: Btn(t, kind: k, minH: 36, padH: 11, fontSize: 13, onTap: onTap));
  return Padding(
    padding: const EdgeInsets.fromLTRB(16, 2, 12, 10),
    child: Row(children: [
      if (note != null) Expanded(child: Line1(note, l.text(12.5, color: l.mute, lh: 18))) else const Spacer(),
      if (p.subscription) tiny(tr('更新', 'Update'), BtnKind.quiet, () => app.updateProvider(p)),
      tiny(tr('更多', 'More'), BtnKind.quiet, () => _more(app, p)),
    ]),
  );
}

/// What p's config brings beside its nodes, with 使用它们 or 改回 bowel 路由.
/// Nothing for a Provider that has only nodes.
Widget _routing(Look l, AppState app, ProviderInfo p) {
  final r = p.routing;
  if (r == null || !p.enabled && !r.inUse) return const SizedBox.shrink();
  final s = l.text(12.5, color: l.mute, lh: 18);
  final String note;
  Widget? act;
  if (r.problem != null) {
    note = tr('带路由组，但不能使用：{0}', "Has route groups that can't be used: {0}", [r.problem]);
  } else if (r.inUse) {
    note = tr('正在使用它的 {0} 个路由组', 'Using its {0} route groups', [r.groups]);
    act = Btn(tr('改回 Bowel 路由', "Use Bowel's routing"), kind: BtnKind.quiet, minH: 36, padH: 11, fontSize: 13, onTap: () => app.useRouting(null));
  } else {
    note = tr('这份配置带 {0} 个路由组、{1} 条规则', 'This config has {0} route groups and {1} rules', [r.groups, r.rules]);
    act = Btn(tr('使用它们', 'Use them'), kind: BtnKind.quiet, minH: 36, padH: 11, fontSize: 13, onTap: () => _confirmRouting(app, p, r));
  }
  return Padding(
    padding: const EdgeInsets.fromLTRB(16, 0, 12, 10),
    child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      Text(note, style: r.problem != null ? s.copyWith(color: l.warnT) : (r.inUse ? s.copyWith(color: l.ink) : s)),
      if (act != null) ...[const SizedBox(height: 6), act],
    ]),
  );
}

void _confirmRouting(AppState app, ProviderInfo p, ProviderRouting r) {
  final body = [
    tr('将按这份配置的 {0} 个路由组和 {1} 条规则分流，保留它的分组类型、成员顺序和嵌套。', "Traffic will go by this config's {0} route groups and {1} rules, with its group kinds, member order and nesting kept.", [r.groups, r.rules]),
    tr('你的规则和规则集会暂停，改回 Bowel 路由后恢复。订阅更新时继续使用它的路由。', "Your rules and rule sets pause until you go back to Bowel's routing. Updates of the subscription keep using its routing."),
    if (r.remote > 0) tr('这份配置自带 {0} 个订阅，里面的节点在使用之后才由内核下载', 'This config brings {0} subscriptions of its own; the core downloads their nodes once it is in use', [r.remote]),
  ].join('\n\n');
  confirmSheet(app, tr('按它的路由分流', 'Route by this config'), tr('使用它们', 'Use them'), () => app.useRouting(p), body: body);
}

/// The nodes removed from p, each with 放回; nothing when there are none.
Widget _removed(Look l, AppState app, ProviderInfo p) {
  if (p.hidden.isEmpty) return const SizedBox.shrink();
  return hairTop(
    l,
    Padding(
      padding: const EdgeInsets.fromLTRB(45, 10, 12, 6),
      child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        Text(tr('已移除的节点 · {0}', 'Removed nodes · {0}', [p.hidden.length]), style: l.text(12, weight: 600, color: l.mute, lh: 17)),
        for (final name in p.hidden)
          Container(
            constraints: const BoxConstraints(minHeight: 44),
            child: Row(children: [
              Expanded(child: Line1(name, l.text(14, color: l.mute, lh: 20))),
              Btn(tr('放回', 'Restore'), kind: BtnKind.quiet, minH: 36, padH: 11, fontSize: 13, onTap: () => app.restoreNode(p, name)),
            ]),
          ),
      ]),
    ),
  );
}

class _NodeRow extends StatelessWidget {
  const _NodeRow({required this.app, required this.n, required this.testing, this.composite});
  final AppState app;
  final Node n;
  final bool testing;

  /// The composite node this is the one node of: it is changed, not
  /// removed, and 删除 takes it.
  final ProviderInfo? composite;

  @override
  Widget build(BuildContext context) {
    final l = Skin.of(context);
    return Shown(app: app, node: n.name, route: 'default', child: hairTop(
      l,
      Tap(
        label: n.name,
        pressedColor: l.paper2,
        onTap: composite != null
            ? () => compositeSheet(app, composite)
            : () => pickSheet<String>(app, n.name, [
                  PickOption('hide', tr('移除这个节点', 'Remove this node'), sub: tr('订阅更新后也不会回来，可以在下面放回', 'It stays out through updates; put it back from the list below'), danger: true),
                ], (_) => app.hideNode(n)),
        child: Container(
          constraints: const BoxConstraints(minHeight: 44),
          padding: const EdgeInsets.fromLTRB(45, 0, 16, 0),
          child: Row(children: [
            Expanded(child: Line1(n.name, l.text(14, lh: 20))),
            const SizedBox(width: 8),
            Text(n.proto, maxLines: 1, style: l.text(12, color: l.mute, lh: 17)),
            const SizedBox(width: 8),
            SizedBox(
              width: 56,
              child: Align(
                alignment: Alignment.centerRight,
                child: testing ? const Skeleton() : Text(n.word('default'), maxLines: 1, style: l.text(12.5, color: latColor(l, n.delay), lh: 18)),
              ),
            ),
          ]),
        ),
      ),
    ));
  }
}

class _LatDots extends StatelessWidget {
  const _LatDots(this.tones);
  final List<int> tones;

  @override
  Widget build(BuildContext context) {
    final l = Skin.of(context);
    // 48 at most, and no more than a narrow phone's row has room for: a dot
    // and the gap after it are 7 wide.
    return LayoutBuilder(builder: (context, c) {
      final most = c.maxWidth.isFinite ? (c.maxWidth / 7).floor().clamp(1, 48) : 48;
      final List<int> shown = tones.length > most ? List.generate(most, (i) => tones[i * tones.length ~/ most]) : tones;
      return _dots(l, shown);
    });
  }

  Widget _dots(Look l, List<int> shown) {
    return Row(mainAxisSize: MainAxisSize.min, children: [
      for (final v in shown)
        Padding(
          padding: const EdgeInsets.only(right: 2),
          child: Opacity(
            opacity: v == 3 ? .55 : (v < 0 ? .35 : 1),
            child: Container(width: 5, height: 5, decoration: BoxDecoration(shape: BoxShape.circle, color: v < 0 ? l.mute : (v == 1 ? l.good : (v == 0 ? l.signal : l.warn)))),
          ),
        ),
    ]);
  }
}

/// One provider. It is a set of slivers rather than a box so that an open
/// provider's name stays at the top while hundreds of its nodes go by.
class _ProviderTile extends StatefulWidget {
  const _ProviderTile({super.key, required this.app, required this.index, required this.p, required this.metaKey, required this.onToggle});

  final AppState app;
  final int index;
  final ProviderInfo p;
  final GlobalKey metaKey;
  final VoidCallback onToggle;

  @override
  State<_ProviderTile> createState() => _ProviderTileState();
}

class _ProviderTileState extends State<_ProviderTile> with SingleTickerProviderStateMixin {
  late bool _isOpen = widget.app.openProvider == widget.index;
  late final _c = AnimationController(vsync: this, duration: _open, value: _isOpen ? 1 : 0)
    ..addStatusListener((_) {
      if (mounted) setState(() {});
    });
  late final _curve = CurvedAnimation(parent: _c, curve: easeCard);
  late final _turns = Tween<double>(begin: 0, end: .25).animate(_curve);

  @override
  void didUpdateWidget(_ProviderTile old) {
    super.didUpdateWidget(old);
    final now = widget.app.openProvider == widget.index;
    if (now != _isOpen) {
      _isOpen = now;
      now ? _c.forward() : _c.reverse();
    }
  }

  @override
  void dispose() {
    _curve.dispose();
    _c.dispose();
    super.dispose();
  }

  Map<String, List<Node>> _groups(List<Node> ns) {
    final out = <String, List<Node>>{};
    for (final n in ns) {
      out.putIfAbsent(n.flag, () => []).add(n);
    }
    return out;
  }

  Widget _head(Look l, int count) {
    final p = widget.p;
    return Tap(
      onTap: widget.onToggle,
      child: Container(
        constraints: const BoxConstraints(minHeight: 44),
        padding: EdgeInsets.fromLTRB(16, 10, 16, _isOpen ? 10 : 0),
        decoration: BoxDecoration(color: l.paper, border: _isOpen ? Border(bottom: BorderSide(color: l.hair2)) : null),
        child: Row(children: [
          Expanded(child: Line1(p.name, l.text(15, weight: 600, lh: 21))),
          if (p.warn != null) ...[Dot(l.warn), const SizedBox(width: 8)],
          Text(tr('{0} 个节点', count == 1 ? '{0} node' : '{0} nodes', [count]), style: l.text(12.5, color: l.mute, lh: 18)),
          const SizedBox(width: 8),
          RotationTransition(turns: _turns, child: Ic('chev', size: 16, color: l.mute)),
        ]),
      ),
    );
  }

  Widget _meta(Look l, List<Node> ns) {
    final p = widget.p;
    final s = l.text(12.5, color: l.mute, lh: 18);
    final tones = p.long
        ? [
            for (final n in ns.toList()..sort(byLatency)) latTone(n.delay),
          ]
        : p.tones;
    return Tap(
      key: widget.metaKey,
      onTap: widget.onToggle,
      child: Container(
        width: double.infinity,
        padding: const EdgeInsets.fromLTRB(16, 0, 16, 13),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          if (p.used != null)
            Container(
              height: 5,
              margin: const EdgeInsets.only(top: 6, bottom: 3),
              clipBehavior: Clip.hardEdge,
              alignment: Alignment.centerLeft,
              decoration: BoxDecoration(color: l.paper2, borderRadius: BorderRadius.circular(3)),
              child: FractionallySizedBox(widthFactor: p.used! / 100, heightFactor: 1, child: ColoredBox(color: p.used! > 90 ? l.warn : l.ink2)),
            ),
          Text('${p.enabled ? p.kind : tr('已停用', 'Disabled')}${p.usage != null ? ' · ${p.usage}' : ''}${p.source.isNotEmpty ? ' · ${p.source}' : ''}', maxLines: 1, overflow: TextOverflow.ellipsis, style: s),
          if (p.chain != null) ...[
            Text(chainLine(p.chain!), maxLines: 2, overflow: TextOverflow.ellipsis, style: s),
            if (p.chain!.now.isNotEmpty) Text('${tr('当前入口', 'Current entry')} · ${p.chain!.now}', maxLines: 1, overflow: TextOverflow.ellipsis, style: s),
          ],
          if (p.usedBy.isNotEmpty) Text(tr('正在用：{0}', 'Used by {0}', [p.usedBy.join(tr('、', ', '))]), maxLines: 1, overflow: TextOverflow.ellipsis, style: s),
          if (p.warn != null)
            Text(p.warn!, style: s.copyWith(color: l.warnT))
          else
            Text('${p.expires != null ? '${p.expires} · ' : ''}${p.updated}', style: s),
          const SizedBox(height: 6),
          _LatDots(tones),
        ]),
      ),
    );
  }

  List<(String, List<Node>)> _regionsOf(List<Node> ns, String q) {
    final g = _groups(ns);
    final keys = g.keys.toList()..sort((a, b) => a.isEmpty ? 1 : (b.isEmpty ? -1 : g[b]!.length.compareTo(g[a]!.length)));
    return [
      for (final k in keys)
        if (q.isEmpty || g[k]!.any((n) => n.name.toLowerCase().contains(q))) (k, q.isEmpty ? g[k]! : g[k]!.where((n) => n.name.toLowerCase().contains(q)).toList()),
    ];
  }

  @override
  Widget build(BuildContext context) {
    final app = widget.app, p = widget.p;
    final l = Skin.of(context);
    final ns = providerNodes(p);
    final count = p.long ? ns.length : p.nodes;
    final head = _head(l, count);
    final q = app.providerQuery.trim().toLowerCase();

    final List<Widget> body;
    if (_c.isDismissed) {
      body = const [];
    } else if (p.long) {
      final up = ns.where((n) => n.delay > 0).length;
      final untested = ns.where((n) => n.delay < 0).length;
      final failed = ns.length - up - untested;
      final acts = _tinyActs(l, app, p, note: untested == ns.length ? tr('{0} 个未测速', '{0} untested', [untested]) : (untested > 0 ? tr('{0} 个可用，{1} 个超时，{2} 个未测速', '{0} up, {1} timed out, {2} untested', [up, failed, untested]) : tr('{0} 个可用，{1} 个超时', '{0} up, {1} timed out', [up, failed])));
      final regionsNow = _regionsOf(ns, _isOpen ? q : '');
      if (_c.isCompleted) {
        body = [
          SliverToBoxAdapter(child: acts),
          for (final (f, list) in regionsNow)
            _RegionTile(key: ValueKey(f), app: app, groupKey: '${widget.index}|$f', flag: f, nodes: list, forced: q.isNotEmpty),
          SliverToBoxAdapter(child: _removed(l, app, p)),
        ];
      } else {
        // while the provider itself is unfolding, its contents are one box
        body = [
          SliverToBoxAdapter(
            child: SizeTransition(
              sizeFactor: _curve,
              alignment: Alignment.topCenter,
              child: Column(children: [
                acts,
                for (final (f, list) in regionsNow) _RegionHead(flag: f, nodes: list, open: app.openRegions.contains('${widget.index}|$f')),
                _removed(l, app, p),
              ]),
            ),
          ),
        ];
      }
    } else {
      final list = ns.toList()..sort(byLatency);
      body = [
        SliverToBoxAdapter(
          child: SizeTransition(
            sizeFactor: _curve,
            alignment: Alignment.topCenter,
            child: Column(children: [
              _tinyActs(l, app, p),
              for (final n in list) _NodeRow(app: app, n: n, testing: false, composite: p.chain != null ? p : null),
              if (count > ns.length)
                hairTop(
                  l,
                  Container(
                    constraints: const BoxConstraints(minHeight: 44),
                    padding: const EdgeInsets.only(left: 45),
                    alignment: Alignment.centerLeft,
                    child: Text(tr('还有 {0} 个节点', '{0} more nodes', [count - ns.length]), style: l.text(14, color: l.mute, lh: 20)),
                  ),
                ),
              _removed(l, app, p),
            ]),
          ),
        ),
      ];
    }

    return SliverMainAxisGroup(slivers: [
      _isOpen ? PinnedHeaderSliver(child: head) : SliverToBoxAdapter(child: head),
      SliverToBoxAdapter(child: _meta(l, ns)),
      SliverToBoxAdapter(child: _routing(l, app, p)),
      ...body,
      SliverToBoxAdapter(child: Container(height: 1, color: l.hair2)),
    ]);
  }
}

class _RegionHead extends StatelessWidget {
  const _RegionHead({required this.flag, required this.nodes, required this.open, this.turns, this.onTap});

  final String flag;
  final List<Node> nodes;
  final bool open;
  final Animation<double>? turns;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final l = Skin.of(context);
    final best = (nodes.toList()..sort(byLatency)).first;
    final chev = Ic('chev', size: 15, color: l.mute);
    return Tap(
      onTap: onTap ?? () {},
      child: Container(
        constraints: const BoxConstraints(minHeight: 48),
        padding: const EdgeInsets.fromLTRB(16, 0, 12, 0),
        decoration: BoxDecoration(color: l.paper, border: Border(top: BorderSide(color: l.hair2))),
        child: Row(children: [
          FlagDot(flag, 20),
          const SizedBox(width: 9),
          Text(regionName(flag), style: l.text(14.5, weight: 600, lh: 20)),
          const SizedBox(width: 9),
          Text('${nodes.length}', style: l.text(12.5, color: l.mute, lh: 18)),
          const Spacer(),
          Text(best.delay > 0 ? tr('最快 {0} ms', 'Fastest {0} ms', [best.delay]) : best.word('default'), style: l.text(12.5, color: latColor(l, best.delay), lh: 18)),
          const SizedBox(width: 9),
          turns != null ? RotationTransition(turns: turns!, child: chev) : Transform.rotate(angle: open ? 1.5708 : 0, child: chev),
        ]),
      ),
    );
  }
}

class _RegionTile extends StatefulWidget {
  const _RegionTile({super.key, required this.app, required this.groupKey, required this.flag, required this.nodes, required this.forced});

  final AppState app;
  final String groupKey, flag;
  final List<Node> nodes;

  /// A search shows every region that has a match, open.
  final bool forced;

  @override
  State<_RegionTile> createState() => _RegionTileState();
}

class _RegionTileState extends State<_RegionTile> with SingleTickerProviderStateMixin {
  bool get _isOpen => widget.forced || widget.app.openRegions.contains(widget.groupKey);
  late bool _was = _isOpen;
  late final _c = AnimationController(vsync: this, duration: _open, value: _was ? 1 : 0);
  late final _curve = CurvedAnimation(parent: _c, curve: easeCard);
  late final _turns = Tween<double>(begin: 0, end: .25).animate(_curve);

  @override
  void didUpdateWidget(_RegionTile old) {
    super.didUpdateWidget(old);
    if (_isOpen != _was) {
      _was = _isOpen;
      _was ? _c.forward() : _c.reverse();
    }
  }

  @override
  void dispose() {
    _curve.dispose();
    _c.dispose();
    super.dispose();
  }

  void _toggle() {
    final app = widget.app, k = widget.groupKey;
    app.set(() => app.openRegions.contains(k) ? app.openRegions.remove(k) : app.openRegions.add(k));
  }

  @override
  Widget build(BuildContext context) {
    final head = _RegionHead(flag: widget.flag, nodes: widget.nodes, open: _was, turns: _turns, onTap: _toggle);
    final list = widget.nodes.toList()..sort(byLatency);
    return SliverMainAxisGroup(slivers: [
      _was ? PinnedHeaderSliver(child: head) : SliverToBoxAdapter(child: head),
      SliverToBoxAdapter(
        child: Accordion(
          open: _was,
          builder: (context) => Column(children: [for (final n in list) _NodeRow(app: widget.app, n: n, testing: widget.app.providerTesting)]),
        ),
      ),
    ]);
  }
}

/// Asks before a bowel://add-provider link adds anything: any web page can
/// open one. Added, it is what pasting the subscription does.
void linkSheet(AppState app, String url, String host) {
  confirmSheet(app, tr('添加订阅', 'Add a subscription'), tr('添加', 'Add'), () {
    app.selectTab(2);
    app.addLink(url);
  },
      body: '${tr('一个链接要添加来自 {0} 的订阅。', 'A link asks to add a subscription from {0}.', [host])}\n'
          '${tr('网页也能打开这种链接。只在你认得这个来源时添加：添加后 Bowel 会下载它的节点，并按设定自动更新。', 'Any web page can open such a link. Add it only if you know this source: Bowel then downloads its nodes and keeps them updated.')}');
}
