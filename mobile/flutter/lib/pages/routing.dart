import 'dart:async';

import 'package:flutter/widgets.dart';

import '../app/app_list.dart';
import '../app/i18n.dart';
import '../app/sample.dart';
import '../app/shell.dart';
import '../app/shown.dart';
import '../app/state.dart';
import '../ui/atoms.dart';
import '../ui/focus.dart';
import '../ui/skin.dart';
import 'frame.dart';
import 'rows.dart';
import 'sheet.dart';

List<Map> _groups(AppState app) => ((app.routing?['groups'] as List?) ?? const []).cast<Map>();
List<Map> _list(Map? m, String key) => ((m?[key] as List?) ?? const []).cast<Map>();

/// Whether a rule of the user's can be edited here: one of the kinds the
/// phone offers. An application's, brought over from a desktop, only goes,
/// except on Android from 10, where the bridge offers apps.
bool _editable(AppState app, Map r) => _list(app.routing, 'kinds').any((k) => k['id'] == r['kind']);

/// Whether rule `r` is an app's that 不走 bowel 的 App keeps out of the VPN by the
/// saved list, which the running VPN takes up when it next starts: from then
/// no rule sees its traffic.
bool _skipsVpn(AppState app, Map r) => r['kind'] == 'app' && app.excludedApps.contains(r['value']);

/// Says a rule stops matching, as [_skipsVpn] finds.
String _skipsWord() => tr('已设为不走 Bowel，重新连接后规则不生效', 'Set to skip Bowel; rule stops matching after a reconnect');

/// Opens the rule sheet on rule `r` of service `s` in group `route`.
void _editRule(AppState app, String route, Map s, Map r) {
  app.showSheet((_) => _RuleSheet(
        app: app,
        route: route,
        service: s['id'] as String,
        serviceName: s['name'] as String? ?? '',
        old: {'kind': r['kind'], 'value': r['value'], 'route': route, 'service': s['mine'] == true ? '' : s['id'], if (r['resolvable'] == true) 'resolve': r['resolve'] == true},
      ));
}
List<String> _strs(Map m, String key) => ((m[key] as List?) ?? const []).cast<String>();

RouteCfg? _cfgOf(AppState app, String id) => app.ruleTargets.where((r) => r.id == id).firstOrNull;

String _modeOf(Map g) {
  final m = g['mode'] as String? ?? '';
  return m.isEmpty ? 'auto' : m;
}

String _modeName(String mode) => switch (mode) { 'fixed' => tr('固定节点', 'Fixed node'), 'order' => tr('顺序备用', 'Backup order'), _ => tr('自动最快', 'Fastest') };

String _noNodeWord(Map g) => g['reject'] == true ? tr('已拦截', 'Blocked') : tr('直接连接', 'Direct connection');

String _nodeDisplay(AppState app, String full) {
  for (final n in _list(app.routing, 'nodes')) {
    if (n['name'] == full) return n['display'] as String;
  }
  return tr('已不存在的节点', 'Node no longer exists');
}

String _pickCount(int count, bool except) => except ? tr('已排除 {0} 个', '{0} excluded', [count]) : tr('已勾选 {0} 个', '{0} picked', [count]);

/// A strategy in a few words: 自动最快 · 香港.
String _policyWord(AppState app, Map g, RouteCfg? rc) {
  if (g['direct'] == true) return _noNodeWord(g);
  final mode = _modeOf(g);
  if (mode == 'order' && rc?.broken == null) {
    final at = _strs(g, 'order').indexWhere((n) => _nodeDisplay(app, n) == rc?.node);
    if (at >= 0) return tr('顺序备用 · 第 {0} 位', 'Backup order · No. {0}', [at + 1]);
  }
  if (mode == 'auto') {
    final names = {for (final r in _list(app.routing, 'regions')) r['code']: r['name'] as String};
    final providers = {for (final p in _list(app.routing, 'providers')) p['id']: p['name'] as String};
    final except = g['exceptProviders'] == true;
    final picks = _strs(g, 'picks');
    final scope = [
      for (final r in _strs(g, 'regions')) names[r] ?? r,
      for (final p in _strs(g, 'providers')) except ? tr('不用 {0}', 'not {0}', [providers[p] ?? p]) : providers[p] ?? p,
      if (picks.isNotEmpty) _pickCount(picks.length, g['picksExcept'] == true),
    ];
    if (scope.isNotEmpty) return '${_modeName(mode)} · ${scope.join(tr('、', ', '))}';
  }
  return _modeName(mode);
}

String _exitWord(AppState app, Map g, RouteCfg? rc) {
  if (g['direct'] == true) return _noNodeWord(g);
  return switch (rc?.broken) {
    'fixed' => tr('{0} 不通', '{0} is down', [_nodeDisplay(app, g['fixed'] as String? ?? '')]),
    null => rc?.node ?? '—',
    _ => tr('没有可用节点', 'No usable node'),
  };
}

String _delayWord(RouteCfg? rc) => rc == null || rc.direct || rc.broken != null || rc.node == null ? '—' : node(rc.node!).word(rc.id);

/// What a service still sends: nothing while it is off.
List<Map> _live(Map s) => s['off'] == true ? const [] : [for (final r in _list(s, 'rules')) if (r['off'] != true) r];

/// How many rules a service sends by. A rule set's are in its own file, not
/// in `rules`.
int _liveCount(Map s) => s['off'] == true ? 0 : ((s['set'] as Map?)?['count'] as int? ?? _live(s).length);

/// A rule set's size: 12 条规则，跳过 3 条不支持的.
String _setCount(int n, int skipped) => '${tr('{0} 条规则', n == 1 ? '{0} rule' : '{0} rules', [n])}${skipped > 0 ? tr('，跳过 {0} 条不支持的', ', {0} unsupported skipped', [skipped]) : ''}';

/// What 添加服务 answers with for 导入规则集; no service has this id.
const _importSetOption = '+set';

/// A small icon button in a row: move up, move down, remove. Without `onTap`
/// it is faint and does nothing.
Widget _small(String icon, String label, VoidCallback? onTap) {
  return Builder(builder: (context) {
    final l = Skin.of(context);
    return Tap(onTap: onTap, label: label, child: SizedBox(width: 38, height: 44, child: Center(child: Ic(icon, size: 18, color: onTap == null ? l.faint : l.ink2))));
  });
}

/// An arrow that moves its row up or down. The row it is in is keyed, so a
/// remote's focus goes along with the row; at the end of the list the arrow
/// is faint and does nothing, but keeps the focus rather than dropping it.
Widget _arrow(bool up, Future<void> Function()? move) {
  return _small(up ? 'up' : 'down', up ? tr('上移', 'Move up') : tr('下移', 'Move down'), move == null ? (keyDriven ? () {} : null) : () => _moved(move));
}

/// Runs a move, then keeps what has the focus in view: its row may have
/// gone past the edge of the list.
Future<void> _moved(Future<void> Function() move) async {
  await move();
  if (!keyDriven) return;
  WidgetsBinding.instance.addPostFrameCallback((_) {
    final c = FocusManager.instance.primaryFocus?.context;
    if (c != null && c.mounted) c.findRenderObject()?.showOnScreen(duration: focusMotion(c), curve: focusCurve);
  });
}

/// 路由组: which groups there are and in what order, and where an address
/// would go.
class RoutesPage extends StatefulWidget {
  const RoutesPage({super.key, required this.app});
  final AppState app;

  @override
  State<RoutesPage> createState() => _RoutesPageState();
}

class _RoutesPageState extends State<RoutesPage> {
  Map? _result;
  String? _host;
  Object? _routing;

  @override
  void initState() {
    super.initState();
    _routing = widget.app.routing;
    widget.app.addListener(_routingChanged);
    widget.app.refreshRouting();
  }

  @override
  void dispose() {
    widget.app.removeListener(_routingChanged);
    super.dispose();
  }

  /// A rule or group that changed can send the tested address elsewhere.
  void _routingChanged() {
    if (identical(widget.app.routing, _routing)) return;
    _routing = widget.app.routing;
    if (_host != null) _explain(_host!);
  }

  Future<void> _explain(String host) async {
    _host = host;
    final out = await widget.app.ask('explain', {'host': host});
    if (out is Map && mounted) setState(() => _result = out.isEmpty ? null : out);
  }

  void _newGroup() {
    final app = widget.app;
    final nav = Navigator.of(context);
    inputSheet(app, tr('新建路由组', 'New route group'), (name) async {
      if (name.isEmpty || !await app.routeOp('newGroup', {'name': name})) return;
      final made = _groups(app).where((g) => g['name'] == name).firstOrNull;
      if (made != null) nav.push(routeOf(GroupPage(app: app, id: made['id'] as String)));
    }, hint: tr('名称', 'Name'), action: tr('新建', 'Create'));
  }

  Widget _explained(Look l) {
    final r = _result!;
    final err = r['error'] as String?, note = r['note'] as String?;
    final route = r['route'] as String? ?? '', service = r['serviceId'] as String?;
    return Container(
      margin: const EdgeInsets.fromLTRB(16, 8, 16, 0),
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(color: l.paper2, borderRadius: l.br(12)),
      child: err != null || note != null
          ? Text(err ?? note!, style: l.text(13.5, color: err != null ? l.signalT : l.ink, lh: 19))
          : Row(children: [
              Expanded(
                child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                  Row(children: [
                    Square(l.route(route), size: 10),
                    const SizedBox(width: 6),
                    Expanded(child: Line1(tr('走 {0}', 'Via {0}', ['${r['name'] ?? ''}${(r['exit'] as String? ?? '').isEmpty ? '' : ' → ${r['exit']}'}']), l.text(15, weight: 600, lh: 21))),
                  ]),
                  Text('${r['service'] != null ? '${r['service']} · ' : ''}${r['rule'] ?? ''}', style: l.text(12.5, color: l.mute, lh: 17)),
                ]),
              ),
              if (service != null && route.isNotEmpty) ...[
                const SizedBox(width: 8),
                Btn(tr('查看', 'View'), minH: 36, padH: 10, fontSize: 13, onTap: () => pushPage(context, GroupPage(app: widget.app, id: route, service: service))),
              ],
            ]),
    );
  }

  @override
  Widget build(BuildContext context) {
    final app = widget.app;
    return ListenableBuilder(
      listenable: app,
      builder: (context, _) {
        final l = Skin.of(context);
        final imported = app.routing?['imported'];
        if (imported is Map) return _ImportedRoutes(app: app, data: imported);
        final all = _groups(app);
        final tailnet = app.routing?['tailnet'] == true;
        final ahead = app.routing?['ahead'] as int? ?? 0, hidden = app.routing?['hidden'] as int? ?? 0;
        // The default route keeps its place, so a group moves among the rest.
        final movable = [for (final g in all) if (g['movable'] == true) g['id'] as String];
        var services = 0, rules = 0;
        for (final g in all) {
          for (final s in _list(g, 'services')) {
            if (s['mine'] != true && s['off'] != true) services++;
            rules += _liveCount(s);
          }
        }
        return SubPage(
          title: tr('路由组', 'Route groups'),
          dockChild: Row(children: [
            Expanded(child: SearchField(hint: tr('测试一个地址', 'Test an address'), label: tr('测试一个地址', 'Test an address'), keyboardType: TextInputType.url, onSubmitted: _explain)),
            const SizedBox(width: 8),
            IconBox('plus', label: tr('新建路由组', 'New route group'), onTap: _newGroup),
          ]),
          children: [
            if (all.isNotEmpty)
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 2, 16, 0),
                child: Text(tr('{0} 个路由组 · {1} 个服务 · {2} 条规则，从上到下匹配', '{0} route groups · {1} services · {2} rules, tried from the top down', [all.length, services, rules]), style: l.text(13, color: l.mute, lh: 18)),
              ),
            // The list is the order, all of it: a rule a group above takes
            // all of never matches, which is said here and under the rule.
            if (hidden > 0)
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
                child: Text(tr('你加的 {0} 条规则不会生效：上面的路由组先匹配了它们。把它们的路由组移到上面去，或者改掉挡住它们的规则。', '{0} of your rules never match: a group above takes them first. Move their group up, or change the rule in the way.', [hidden]), style: l.text(13, color: l.warnT, lh: 18)),
              ),
            if (_result != null) _explained(l),
            const SizedBox(height: 6),
            if (tailnet) Padding(padding: const EdgeInsets.symmetric(horizontal: 16), child: _tailnetRow(l, ahead)),
            // The default route takes what every group above missed, so it
            // shows last wherever the plan keeps it, as on the desktop.
            for (final g in all)
              if (g['id'] != 'default')
                Padding(
                  key: ValueKey('group:${g['id']}'),
                  padding: const EdgeInsets.symmetric(horizontal: 16),
                  child: _groupRow(context, l, app, g, movable),
                ),
            for (final g in all)
              if (g['id'] == 'default') ...[
                Padding(
                  padding: const EdgeInsets.fromLTRB(16, 12, 16, 0),
                  child: Text(tr('以上规则都没命中', 'None of the rules above matched'), style: l.text(12.5, color: l.mute, lh: 17)),
                ),
                Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 16),
                  child: _groupRow(context, l, app, g, movable),
                ),
              ],
          ],
        );
      },
    );
  }

  /// The tailnet at the top of the list: its rules go before every group's,
  /// so it is first and doesn't move. The user's rules inside it go before it.
  Widget _tailnetRow(Look l, int ahead) {
    return hairBottom(
      l,
      Container(
        constraints: const BoxConstraints(minHeight: 56),
        padding: const EdgeInsets.symmetric(vertical: 8),
        child: Row(children: [
          Square(l.faint, size: 12),
          const SizedBox(width: 10),
          Expanded(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Line1('Tailscale', l.text(15, color: l.ink, lh: 21)),
              Text(tr('你的 Tailscale 网络 · 总在最前，不能移动', 'Your tailnet · always first, fixed'), style: l.text(12.5, color: l.mute, lh: 17)),
              if (ahead > 0) Text(tr('你的 {0} 条规则在这些网络里，排在它前面', '{0} of your rules are inside them and go before it', [ahead]), style: l.text(12.5, color: l.ink2, lh: 17)),
            ]),
          ),
        ]),
      ),
    );
  }

  Widget _groupRow(BuildContext context, Look l, AppState app, Map g, List<String> movable) {
    final id = g['id'] as String;
    final at = movable.indexOf(id);
    Future<void> move(int to) => app.routeOp('moveGroup', {'id': id, 'to': movable[to]});
    final rc = _cfgOf(app, id);
    final direct = g['direct'] == true;
    final count = _list(g, 'services').where((s) => s['mine'] != true && s['off'] != true).length;
    final small = l.text(12.5, color: l.mute, lh: 17);
    void open() => pushPage(context, GroupPage(app: app, id: id));
    // The arrows sit beside the row's own button, not inside it: a remote
    // moves left and right only to what is beside the focus.
    return hairBottom(
      l,
      Row(children: [
        Expanded(
          child: Tap(
            onTap: open,
            child: Container(
              constraints: const BoxConstraints(minHeight: 56),
              padding: const EdgeInsets.symmetric(vertical: 8),
              child: Row(children: [
                Square(l.route(id), size: 12),
                const SizedBox(width: 10),
                Expanded(
                  child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                    Row(children: [
                      Flexible(child: Line1(g['name'] as String? ?? id, l.text(15, lh: 21))),
                      if (g['locked'] == true) ...[const SizedBox(width: 5), lockMark(l)],
                    ]),
                    if (direct)
                      Line1('${_noNodeWord(g)} · ${tr('{0} 个服务', count == 1 ? '{0} service' : '{0} services', [count])}', small)
                    else
                      Row(children: [
                        Flexible(child: Line1(_policyWord(app, g, rc), small)),
                        Text(' → ', style: l.text(12.5, color: l.faint, lh: 17)),
                        Flexible(child: Line1(_exitWord(app, g, rc), l.text(12.5, color: rc?.broken != null ? l.signalT : l.ink2, lh: 17))),
                      ]),
                  ]),
                ),
                if (!direct) ...[const SizedBox(width: 10), Text(_delayWord(rc), maxLines: 1, style: l.text(12.5, color: l.mute, lh: 17))],
              ]),
            ),
          ),
        ),
        if (at >= 0) ...[
          _arrow(true, at == 0 ? null : () => move(at - 1)),
          _arrow(false, at == movable.length - 1 ? null : () => move(at + 1)),
        ] else
          const SizedBox(width: 76),
        // The chevron opens the group under a finger; a remote has the row.
        GestureDetector(
          behavior: HitTestBehavior.opaque,
          onTap: open,
          child: Padding(padding: const EdgeInsets.only(left: 4), child: Ic('chev', size: 15, color: l.mute)),
        ),
      ]),
    );
  }
}

/// The kind of an imported group, in words.
String _kindWord(String kind) => switch (kind) {
      'select' => tr('手动选择', 'Manual'),
      'url-test' => tr('自动最快', 'Fastest'),
      'fallback' => tr('顺序备用', 'Fallback'),
      'load-balance' => tr('负载均衡', 'Load balance'),
      _ => kind,
    };

/// 路由组 while a provider's own routing is in use: its groups as the config
/// has them, in its order. Only the groups of the kind the user chooses in
/// change here; the rest is the config's, until 改回 bowel 路由.
class _ImportedRoutes extends StatelessWidget {
  const _ImportedRoutes({required this.app, required this.data});
  final AppState app;
  final Map data;

  @override
  Widget build(BuildContext context) {
    final l = Skin.of(context);
    final groups = _list(data, 'groups');
    final unused = ((data['unused'] as List?) ?? const []).cast<String>();
    final paused = data['pausedRules'] as int? ?? 0, sets = data['pausedSets'] as int? ?? 0;
    final small = l.text(13, color: l.mute, lh: 18);
    return SubPage(
      title: tr('路由组 · 来自这份配置', 'Routes · From this config'),
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 2, 16, 0),
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text('${data['name'] ?? ''} · ${tr('{0} 个路由组 · {1} 条规则，按配置里的顺序生效', '{0} route groups · {1} rules, in the config\'s order', [groups.length, data['rules'] ?? 0])}', style: small),
            const SizedBox(height: 6),
            Text(tr('新建路由组、改规则和测试一个地址现在不可用；实际命中了哪条规则，可以在「活动」里看。', "New route groups, rule changes and testing an address aren't available now; Activity shows which rule each connection matched."), style: small),
            if (paused + sets > 0) ...[
              const SizedBox(height: 6),
              Text(tr('你的 {0} 条规则和 {1} 个规则集已暂停，改回 Bowel 路由后恢复。', "Your {0} rules and {1} rule sets are paused until you go back to Bowel's routing.", [paused, sets]), style: small),
            ],
            if (unused.isNotEmpty) ...[
              const SizedBox(height: 6),
              Text(tr('这份配置里的 {0} 不会生效：DNS、TUN 和本机端口用的是 Bowel 自己的设置。', "Not used from this config: {0}. DNS, TUN and local ports follow Bowel's own settings.", [unused.join(tr('、', ', '))]), style: small.copyWith(color: l.warnT)),
            ],
            const SizedBox(height: 10),
            Btn(tr('改回 Bowel 路由', "Use Bowel's routing"), kind: BtnKind.quiet, minH: 36, padH: 11, fontSize: 13, onTap: () => app.useRouting(null)),
          ]),
        ),
        const SizedBox(height: 6),
        for (final g in groups) Padding(padding: const EdgeInsets.symmetric(horizontal: 16), child: _row(l, g)),
      ],
    );
  }

  Widget _row(Look l, Map g) {
    final name = g['name'] as String? ?? '';
    final kind = g['kind'] as String? ?? '';
    final rules = g['rules'] as int? ?? 0;
    final exit = g['exit'] as String? ?? '';
    final now = g['now'] as String? ?? '';
    final route = g['route'] as String? ?? '';
    final selectable = g['selectable'] == true;
    final small = l.text(12.5, color: l.mute, lh: 17);
    final member = _list(g, 'members').where((m) => m['name'] == now).firstOrNull;
    final delay = member == null || member['tested'] != true ? -1 : member['delay'] as int? ?? 0;
    final via = exit.isEmpty ? now : (now.isEmpty || app.shownNode(exit) == now ? app.shownNode(exit) : '$now → ${app.shownNode(exit)}');
    final row = hairBottom(
      l,
      Container(
        constraints: const BoxConstraints(minHeight: 56),
        padding: const EdgeInsets.symmetric(vertical: 8),
        child: Row(children: [
          Square(route.isEmpty ? l.faint : l.route(route), size: 12),
          const SizedBox(width: 10),
          Expanded(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Line1(name, l.text(15, lh: 21)),
              Line1(
                '${_kindWord(kind)}${rules > 0 ? tr(' · {0} 条规则指向这里', ' · {0} rules point here', [rules]) : tr(' · 没有规则直接指向这里', ' · no rule points here directly')}${selectable ? '' : tr(' · 由内核自己选择', ' · the core chooses by itself')}',
                small,
              ),
              if (via.isNotEmpty) Line1(via, l.text(12.5, color: l.ink2, lh: 17)),
            ]),
          ),
          const SizedBox(width: 10),
          Text(latText(delay), maxLines: 1, style: l.text(12.5, color: latColor(l, delay), lh: 17)),
          const SizedBox(width: 4),
          Ic('chev', size: 15, color: selectable ? l.mute : l.faint),
        ]),
      ),
    );
    return Tap(onTap: () => _pick(g), child: row);
  }

  void _pick(Map g) {
    final name = g['name'] as String? ?? '';
    if (g['selectable'] != true) {
      app.say(tr('这个组是「{0}」，由内核自己选择', 'This group is {0}: the core chooses by itself', [_kindWord(g['kind'] as String? ?? '')]));
      return;
    }
    final members = _list(g, 'members');
    pickSheet<String>(
      app,
      name,
      [
        for (final m in members)
          PickOption(
            m['name'] as String,
            m['group'] == true ? m['name'] as String : app.shownNode(m['node'] as String? ?? m['name'] as String),
            sub: m['group'] == true ? tr('路由组', 'Route group') : (m['tested'] == true ? latText(m['delay'] as int? ?? 0) : null),
          ),
      ],
      (m) => app.selectMember(name, m),
      value: g['now'] as String?,
      search: members.length > 12,
    );
  }
}

/// One group: its strategy, services and test sites. `service` opens that
/// service and brings it into view.
class GroupPage extends StatefulWidget {
  const GroupPage({super.key, required this.app, required this.id, this.service});
  final AppState app;
  final String id;
  final String? service;

  @override
  State<GroupPage> createState() => _GroupPageState();
}

class _GroupPageState extends State<GroupPage> {
  final _openServices = <String>{}; // several at once: opening one never moves another
  final _serviceKeys = <String, GlobalKey>{};
  String? _scrollTo;
  bool _sitesBusy = false;
  Future<void> _scopeSending = Future.value();
  final _updating = <String>{}; // rule sets being fetched again

  AppState get app => widget.app;
  String get id => widget.id;

  @override
  void initState() {
    super.initState();
    final s = widget.service;
    if (s != null && s.isNotEmpty) _show(s);
    app.refreshRouting();
  }

  void _show(String service) {
    if (service != groupSites) _openServices.add(service);
    _scrollTo = service;
  }

  /// 测试地址, which 测速站点… in the node list brings into view.
  final _sitesKey = GlobalKey();

  /// Once the asked-for service is on the page, scrolls to it.
  void _scrollWhenReady(Map g) {
    final target = _scrollTo;
    if (target == null) return;
    final sites = target == groupSites;
    if (!sites && !_list(g, 'services').any((s) => s['id'] == target)) return;
    _scrollTo = null;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      final c = (sites ? _sitesKey : _serviceKeys[target])?.currentContext;
      if (c != null && c.mounted) Scrollable.ensureVisible(c, duration: const Duration(milliseconds: 320), curve: easeCard, alignment: .1);
    });
  }

  Map? get _g {
    for (final g in _groups(app)) {
      if (g['id'] == id) return g;
    }
    return null;
  }

  List<Map> get _nodes => _list(app.routing, 'nodes');

  /// A node to choose for this group, with its test of the group's own target.
  PickOption<String> _nodeOption(Map n) {
    final on = id == 'default' ? null : n['routes'] as Map?;
    final d = (on == null ? n['delay'] : on[id]) as int? ?? -1;
    final refused = (n['refused'] as List? ?? const []).contains(id);
    return PickOption(n['name'] as String, n['display'] as String, sub: '${n['provider']}${d >= 0 ? ' · ${latText(d, refused: refused)}' : ''}', leading: FlagDot(n['flag'] as String? ?? '', 18));
  }

  void _pickFixed(Map g) {
    pickSheet<String>(app, tr('固定到节点', 'Fix to node'), [for (final n in _nodes) _nodeOption(n)], (v) => app.routeOp('setFixed', {'id': id, 'node': v}), value: g['fixed'] as String?, search: _nodes.length > 8);
  }

  List<Widget> _pickModes(bool except, ValueChanged<bool> change) => [
        Chip(text: tr('只用所选', 'Only these'), on: !except, onTap: () => change(false)),
        Chip(text: tr('排除所选', 'All but these'), on: except, onTap: () => change(true)),
      ];

  Future<void> _pickRange() async {
    await _scopeSending;
    if (!mounted) return;
    final g = _g;
    if (g == null) return;
    final picked = {..._strs(g, 'picks')};
    var except = g['picksExcept'] == true;
    final nodes = _nodes;
    final available = {for (final n in nodes) n['name']};
    final choices = [
      for (final n in nodes) _nodeOption(n),
      for (final name in picked)
        if (!available.contains(name)) PickOption(name, name.split('\u200b‹').first, sub: tr('已不存在的节点', 'Node no longer exists')),
    ];
    pickSheet<String>(
      app,
      tr('自动选择范围', 'Auto picks among'),
      choices,
      (v) {
        if (!picked.remove(v)) picked.add(v);
        _scope(picks: [...picked]);
      },
      keepOpen: true,
      checked: (v) => !except && picked.contains(v),
      struck: (v) => except && picked.contains(v),
      header: (refresh) => _chips(_pickModes(except, (v) {
        except = v;
        _scope(picksExcept: v);
        refresh();
      })),
      search: choices.length > 8,
    );
  }

  void _addOrder(Map g) {
    final have = _strs(g, 'order');
    pickSheet<String>(app, tr('加入备用列表', 'Add to fallback list'), [for (final n in _nodes) if (!have.contains(n['name'])) _nodeOption(n)], (v) => app.routeOp('setOrder', {'id': id, 'order': [...have, v]}), search: _nodes.length > 8);
  }

  Future<void> _moveOrder(Map g, int i, int by) {
    final list = [..._strs(g, 'order')];
    final v = list.removeAt(i);
    list.insert(i + by, v);
    return app.routeOp('setOrder', {'id': id, 'order': list});
  }

  void _scope({List<String>? regions, List<String>? providers, bool? except, List<String>? picks, bool? picksExcept}) {
    final args = {
      'id': id,
      'regions': ?regions,
      'providers': ?providers,
      'exceptProviders': ?except,
      'pickNodes': ?picks,
      'pickNodesExcept': ?picksExcept,
    };
    _scopeSending = _scopeSending.then((_) async { await app.routeOp('setScope', args); });
  }

  /// Where the group's traffic leaves, as on the desktop: by a node, or
  /// directly. It comes before the node strategy, which only the first has.
  Widget _exit(Look l, Map g) {
    final direct = g['direct'] == true;
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 10, 16, 0),
      child: Align(
        alignment: Alignment.centerLeft,
        child: Seg<bool>(
          options: [(false, tr('走节点', 'Via a node')), (true, tr('直接连接', 'Direct'))],
          value: direct,
          padH: 14,
          onChanged: (v) {
            if (v == direct) return;
            if (v && g['locked'] == true) return app.say(tr('已锁定出口，先关掉出口锁定', 'The exit is locked; turn the lock off first'));
            app.routeOp('setDirect', {'id': id, 'on': v});
          },
        ),
      ),
    );
  }

  /// The exit lock, as on the desktop: the group leaves by a node or not at
  /// all. The first lock says what it does, and what the phone can't do,
  /// before it is put on.
  Widget _lock(Look l, Map g) {
    final on = g['locked'] == true;
    void set(bool v) => app.routeOp('setLocked', {'id': id, 'on': v});
    void tap() {
      if (on) return set(false);
      if (_list(app.routing, 'groups').any((x) => x['locked'] == true)) return set(true);
      confirmSheet(
        app,
        tr('锁定「{0}」的出口', 'Lock the exit of {0}', [g['name'] as String? ?? id]),
        tr('锁定', 'Lock'),
        () => set(true),
        body: '${tr('这个路由组的流量只走节点：节点全部连不上时，它的连接会断开，不会改走手机网络；在全局或直连模式下，它也仍走自己的节点。', "This group's traffic only goes through a node: when no node can be reached, its connections are cut rather than sent over the phone's network, and in global or direct mode it still goes by its own node.")}\n'
            '${tr('关闭 VPN 后 Bowel 拦不住它。想在 VPN 断开时也不漏，可以在系统设置的 VPN 里为 Bowel 打开「始终开启的 VPN」和「屏蔽未使用 VPN 的连接」，那会拦下手机上的全部流量。', "With the VPN off, Bowel can't hold it back. To keep it from leaking then too, turn on \"Always-on VPN\" and \"Block connections without VPN\" for Bowel in the system's VPN settings, which holds back all of the phone's traffic.")}',
      );
    }

    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 4, 16, 0),
      child: hairBottom(
        l,
        Tap(
          onTap: tap,
          child: Container(
            constraints: const BoxConstraints(minHeight: 52),
            padding: const EdgeInsets.symmetric(vertical: 6),
            child: Row(children: [
              Ic('lock', size: 16, color: l.ink),
              const SizedBox(width: 8),
              Expanded(
                child: rowLabel(
                  l,
                  tr('出口锁定', 'Exit lock'),
                  on ? tr('已锁定 · 走不了节点就断开，不改走直连', "Locked · cut if no node can carry it, never sent direct") : tr('只走节点，不改走直连', 'Node only, never direct'),
                ),
              ),
              const SizedBox(width: 12),
              Toggle(on: on, onTap: tap, scale: .82, label: tr('出口锁定', 'Exit lock')),
            ]),
          ),
        ),
      ),
    );
  }

  Widget _chips(List<Widget> kids) => Padding(padding: const EdgeInsets.only(top: 6, bottom: 4), child: Wrap(spacing: 4, runSpacing: 4, children: kids));

  /// Where the group is going now, and why not when it can't.
  Widget _status(Look l, Map g, RouteCfg? rc) {
    final broken = rc?.broken;
    final style = l.text(14, color: l.ink2, lh: 20);
    return Padding(
      padding: const EdgeInsets.only(top: 6),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Row(children: [
          Expanded(
            child: Row(children: [
              Flexible(child: Line1(_policyWord(app, g, rc), style)),
              Text(' → ', style: l.text(14, color: l.faint, lh: 20)),
              Flexible(child: Line1(_exitWord(app, g, rc), l.text(14, weight: 600, color: broken != null ? l.signalT : l.ink, lh: 20))),
            ]),
          ),
          const SizedBox(width: 8),
          Text(_delayWord(rc), maxLines: 1, style: l.text(13, color: l.mute, lh: 20)),
        ]),
        if (broken != null)
          Padding(
            padding: const EdgeInsets.only(top: 2),
            child: Text(
              switch (rc?.locked == true ? 'locked' : broken) {
                'locked' => tr('出口锁定正在拦下这个路由组的连接，不会改走直连。换一个能用的节点，或解除出口锁定。', "The exit lock is refusing this group's connections rather than sending them direct. Pick a node that works, or unlock."),
                'fixed' => tr('固定节点不会自动切换，这个路由组现在连不上。', "A fixed node doesn't switch by itself, so this route group can't connect now."),
                'scope' => tr('范围不会被悄悄放宽，这个路由组现在连不上。', "A range is never widened on its own, so this route group can't connect now."),
                _ => tr('这个路由组现在连不上。', "This route group can't connect now."),
              },
              style: l.text(13, color: l.signalT, lh: 18),
            ),
          ),
      ]),
    );
  }

  Widget _strategy(Look l, Map g, RouteCfg? rc) {
    final mode = _modeOf(g);
    final regions = _strs(g, 'regions'), providers = _strs(g, 'providers'), order = _strs(g, 'order'), picks = _strs(g, 'picks');
    // Picked providers are the only ones used, or with except the ones left out.
    final except = g['exceptProviders'] == true;
    bool fromProvider(String p) => providers.isEmpty || providers.contains(p) != except;
    final allRegions = _list(app.routing, 'regions'), allProviders = _list(app.routing, 'providers');
    // A chip counts what's left of the other filter; one chosen without nodes still shows.
    int regionCount(String code) => _nodes.where((n) => n['country'] == code && fromProvider(n['providerId'] as String? ?? '')).length;
    int providerCount(String p) => _nodes.where((n) => n['providerId'] == p && (regions.isEmpty || regions.contains(n['country']))).length;
    final known = {for (final r in allRegions) r['code'] as String};
    final regionChips = [
      for (final r in allRegions) (r['code'] as String, r['name'] as String),
      for (final r in regions) if (!known.contains(r)) (r, r),
    ];
    final knownProviders = {for (final p in allProviders) p['id'] as String};
    final providerChips = [
      for (final p in allProviders) (p['id'] as String, p['name'] as String),
      for (final p in providers) if (!knownProviders.contains(p)) (p, p),
    ];
    final kids = <Widget>[
      _status(l, g, rc),
      Padding(
        padding: const EdgeInsets.only(top: 10, bottom: 4),
        child: FittedBox(
          fit: BoxFit.scaleDown,
          alignment: Alignment.centerLeft,
          child: Seg<String>(
            options: [('auto', _modeName('auto')), ('order', _modeName('order')), ('fixed', _modeName('fixed'))],
            value: mode,
            padH: 12,
            onChanged: (v) => app.routeOp('setStrategy', {'id': id, 'mode': v}),
          ),
        ),
      ),
    ];
    if (mode == 'auto') {
      final picksExcept = g['picksExcept'] == true;
      kids.addAll([
        Padding(padding: const EdgeInsets.only(top: 4), child: Text(tr('自动选择范围', 'Auto picks among'), style: l.text(13, color: l.mute, lh: 18))),
        _chips([
          Chip(text: tr('全部', 'All'), on: picks.isEmpty, onTap: () => _scope(picks: const [], picksExcept: false)),
          Chip(text: picks.isEmpty ? tr('挑选…', 'Pick…') : _pickCount(picks.length, picksExcept), on: picks.isNotEmpty, onTap: _pickRange),
          if (picks.isNotEmpty) ..._pickModes(picksExcept, (v) => _scope(picksExcept: v)),
        ]),
      ]);
      if (regionChips.isNotEmpty) {
        kids.addAll([
          Padding(padding: const EdgeInsets.only(top: 8), child: Text(tr('地区', 'Regions'), style: l.text(13, color: l.mute, lh: 18))),
          _chips([
            Chip(text: tr('全部', 'All'), on: regions.isEmpty, onTap: () => _scope(regions: const [])),
            for (final (code, name) in regionChips)
              Chip(
                text: name,
                count: regionCount(code),
                leading: FlagDot(code.toLowerCase(), 16),
                on: regions.contains(code),
                onTap: () => _scope(regions: regions.contains(code) ? ([...regions]..remove(code)) : [...regions, code]),
              ),
          ]),
        ]);
      }
      if (allProviders.length > 1 || providers.isNotEmpty) {
        kids.addAll([
          Padding(padding: const EdgeInsets.only(top: 4), child: Text('Provider', style: l.text(13, color: l.mute, lh: 18))),
          _chips([
            Chip(text: tr('全部', 'All'), on: providers.isEmpty, onTap: () => _scope(providers: const [], except: false)),
            for (final (pid, name) in providerChips)
              Chip(
                text: name,
                count: providerCount(pid),
                on: providers.contains(pid),
                struck: except && providers.contains(pid),
                onTap: () {
                  final next = [...providers];
                  if (!next.remove(pid)) next.add(pid);
                  _scope(providers: next, except: next.isEmpty ? false : null);
                },
              ),
          ]),
          if (providers.isNotEmpty)
            _chips([
              Chip(text: tr('只用所选', 'Only these'), on: !except, onTap: () => _scope(except: false)),
              Chip(text: tr('排除所选', 'All but these'), on: except, onTap: () => _scope(except: true)),
            ]),
        ]);
      }
      final out = _outOfRange(regions, picks, g['picksExcept'] == true, fromProvider);
      if (out.isNotEmpty) {
        kids.add(Padding(padding: const EdgeInsets.only(top: 8), child: Text(out, style: l.text(13, color: l.mute, lh: 18))));
      }
    } else if (mode == 'fixed') {
      final fixed = g['fixed'] as String? ?? '';
      kids.add(navRow(l, tr('节点', 'Node'), fixed.isEmpty ? tr('未选择', 'None chosen') : _nodeDisplay(app, fixed), onTap: () => _pickFixed(g)));
    } else {
      for (final (i, n) in order.indexed) {
        // Keyed by the node, so the focus on its arrow moves with it.
        kids.add(KeyedSubtree(
          key: ValueKey('order:$n'),
          child: hairBottom(
            l,
            Container(
              constraints: const BoxConstraints(minHeight: 48),
              child: Row(children: [
                SizedBox(width: 22, child: Text('${i + 1}', style: l.text(13, color: l.mute, lh: 18))),
                Expanded(child: Line1(_nodeDisplay(app, n), l.text(14.5, lh: 20))),
                _arrow(true, i == 0 ? null : () => _moveOrder(g, i, -1)),
                _arrow(false, i == order.length - 1 ? null : () => _moveOrder(g, i, 1)),
                _small('x', tr('移除', 'Remove'), () => app.routeOp('setOrder', {'id': id, 'order': [...order]..removeAt(i)})),
              ]),
            ),
          ),
        ));
      }
      if (_nodes.any((n) => !order.contains(n['name']))) {
        kids.add(Padding(padding: const EdgeInsets.only(top: 8), child: Btn(tr('添加节点', 'Add nodes'), minH: 40, onTap: () => _addOrder(g))));
      }
    }
    return section(l, tr('节点策略', 'Node strategy'), kids, top: 8);
  }

  /// How many nodes the range leaves out and by what, '' for none (#377): by
  /// the first filter that does, in the order the rows above go; picked nodes
  /// are what is left out with picksExcept. Only a count, as a list of them
  /// would be tested on the group's target, where they mostly fail.
  String _outOfRange(List<String> regions, List<String> picks, bool picksExcept, bool Function(String) fromProvider) {
    var region = 0, provider = 0, node = 0, excluded = 0;
    for (final n in _nodes) {
      if (regions.isNotEmpty && !regions.contains(n['country'])) {
        region++;
      } else if (!fromProvider(n['providerId'] as String? ?? '')) {
        provider++;
      } else if (picks.isNotEmpty && picks.contains(n['name']) == picksExcept) {
        picksExcept ? excluded++ : node++;
      }
    }
    final total = region + provider + node + excluded;
    if (total == 0) return '';
    final parts = [
      if (region > 0) tr('地区 {0}', '{0} by region', [region]),
      if (provider > 0) tr('Provider {0}', '{0} by Provider', [provider]),
      if (node > 0) tr('未勾选 {0}', '{0} not picked', [node]),
      if (excluded > 0) tr('已排除 {0}', '{0} excluded', [excluded]),
    ];
    return tr('范围外还有 {0} 个节点：{1}', '{0} more nodes are out of range: {1}', [total, parts.join(' · ')]);
  }

  void _saveTargets(List<Map> list) {
    app.send('setTargets', {'route': id, 'targets': list}).then((_) => app.refreshRouting());
  }

  Widget _sites(Look l, Map g) {
    final targets = _list(g, 'targets');
    final sites = _list(g, 'sites');
    // What the node in use did on a test URL, in words; '' when not tested.
    String wordOf(Map t) {
      for (final s in sites) {
        if (s['url'] == t['url'] && s['tested'] == true) return latText(s['delay'] as int? ?? 0, refused: s['refused'] == true);
      }
      return '';
    }

    void menu(int i) {
      final t = targets[i];
      pickSheet<String>(app, t['name'] as String, [
        if (i > 0) PickOption('main', tr('设为主要测试地址', 'Make primary test URL'), sub: tr('自动选择节点时用它判断快慢', 'Automatic selection uses it to compare speed')),
        if (targets.length > 1) PickOption('del', tr('移除', 'Remove'), danger: true),
      ], (v) {
        final next = [...targets];
        if (v == 'main') {
          next.insert(0, next.removeAt(i));
        } else {
          next.removeAt(i);
        }
        _saveTargets(next);
      });
    }

    return Shown(key: _sitesKey, app: app, route: id, child: section(l, tr('测试地址', 'Test URLs'), [
      for (final (i, t) in targets.indexed)
        navRow(l, t['name'] as String, i == 0 ? tr('主要', 'Primary') : wordOf(t), sub: t['url'] as String, onTap: () => menu(i)),
      Padding(
        padding: const EdgeInsets.only(top: 8),
        child: Wrap(spacing: 6, runSpacing: 6, children: [
          if (targets.length > 1)
            Btn(tr('测试这些网站', 'Test these sites'), minH: 40, onTap: _sitesBusy ? null : () async {
              setState(() => _sitesBusy = true);
              await app.send('testSites', {'route': id});
              await app.refreshRouting();
              if (mounted) setState(() => _sitesBusy = false);
            }, child: _sitesBusy ? Shim(active: true, child: Text(tr('测试中', 'Testing'), style: l.text(14, weight: 600, lh: 20))) : null),
          Btn(tr('添加', 'Add'), minH: 40, onTap: () => inputSheet(app, tr('添加测试地址', 'Add test URL'), (v) {
                if (v.isNotEmpty) _saveTargets([...targets, {'name': '', 'url': v}]);
              }, hint: 'https://…', keyboard: TextInputType.url, action: tr('添加', 'Add'))),
          Btn(tr('恢复默认', 'Reset'), minH: 40, kind: BtnKind.plain, onTap: () {
            app.send('setTargets', {'route': id, 'targets': null}).then((_) => app.refreshRouting());
          }),
        ]),
      ),
    ]));
  }

  void _addRule(Map s) {
    app.showSheet((_) => _RuleSheet(app: app, route: id, service: s['id'] as String, serviceName: s['name'] as String? ?? '', onImportSet: _importSet));
  }

  /// Opens 导入规则集 for this group, with `link` already in it.
  void _importSet([String link = '']) {
    final nav = Navigator.of(context);
    void open(String group, String service) {
      if (!mounted) return;
      if (group == id) {
        setState(() => _show(service));
      } else {
        nav.push(routeOf(GroupPage(app: app, id: group, service: service)));
      }
    }

    app.showSheet((_) => _SetSheet(app: app, route: id, routeName: _g?['name'] as String? ?? id, link: link, onDone: (service) => open(id, service), onView: open));
  }

  Future<void> _updateSet(String sid) async {
    setState(() => _updating.add(sid));
    final error = await app.updateRuleSet(sid);
    if (!mounted) return;
    setState(() => _updating.remove(sid));
    // A download that failed shows on the row; anything else has no place there.
    final set = _list(_g, 'services').where((s) => s['id'] == sid).firstOrNull?['set'] as Map?;
    if (error != null && (set?['error'] as String? ?? '').isEmpty) app.say(error, ms: 4000);
  }

  void _addService(Map g) {
    final nav = Navigator.of(context);
    final others = [
      for (final o in _groups(app))
        if (o['id'] != id)
          for (final s in _list(o, 'services'))
            if (s['mine'] != true) PickOption<String>(s['id'] as String, s['name'] as String, sub: o['name'] as String?),
    ];
    pickSheet<String>(app, tr('添加服务', 'Add a service'), [
      PickOption('', tr('新建服务', 'New service'), leading: Builder(builder: (c) => Ic('plus', size: 18, color: Skin.of(c).ink2))),
      PickOption(_importSetOption, tr('导入规则集', 'Import rule set'), sub: tr('用链接或文件里的规则', 'Rules from a link or a file'), leading: Builder(builder: (c) => Ic('file', size: 18, color: Skin.of(c).ink2))),
      ...others,
    ], (sid) async {
      if (sid.isEmpty) {
        _newService();
        return;
      }
      if (sid == _importSetOption) {
        _importSet();
        return;
      }
      if (await app.routeOp('moveService', {'id': sid, 'to': id}) && nav.mounted && mounted) setState(() => _show(sid));
    }, search: others.length > 8);
  }

  void _newService() {
    inputSheet(app, tr('新建服务', 'New service'), (name) async {
      if (name.isEmpty || !await app.routeOp('newService', {'id': id, 'name': name})) return;
      final made = _list(_g, 'services').where((s) => s['name'] == name).firstOrNull;
      if (made != null && mounted) setState(() => _show(made['id'] as String));
    }, hint: tr('名称', 'Name'), action: tr('新建', 'Create'));
  }

  void _serviceMenu(Map g, Map s) {
    final nav = Navigator.of(context);
    final sid = s['id'] as String;
    final name = s['name'] as String;
    final builtin = s['builtin'] == true, mine = s['mine'] == true, changed = s['changed'] == true;
    final named = _list(g, 'services').where((o) => o['mine'] != true).length;
    pickSheet<String>(app, name, [
      if (!builtin && !mine) PickOption('rename', tr('重命名', 'Rename')),
      if (!mine) PickOption('move', tr('移到其他路由组', 'Move to another group')),
      if (!mine && g['direct'] != true && named >= 2) PickOption('split', tr('单独成组', 'Make its own group'), sub: tr('沿用现在的节点策略', 'Keeps the current node policy')),
      if (builtin && changed) PickOption('reset', tr('恢复默认', 'Reset')),
      if (!builtin && !mine) PickOption('delete', tr('删除', 'Delete'), danger: true),
    ], (v) {
      switch (v) {
        case 'rename':
          inputSheet(app, tr('重命名服务', 'Rename service'), (t) {
            if (t.isNotEmpty) app.routeOp('renameService', {'id': sid, 'name': t});
          }, initial: name);
        case 'move':
          pickSheet<String>(app, tr('移到', 'Move to'), [for (final o in _groups(app)) if (o['id'] != id && o['pointless'] != true) PickOption(o['id'] as String, o['name'] as String, leading: Builder(builder: (c) => Square(Skin.of(c).route(o['id'] as String))))], (to) async {
            if (await app.routeOp('moveService', {'id': sid, 'to': to})) nav.pushReplacement(routeOf(GroupPage(app: app, id: to, service: sid)));
          });
        case 'split':
          _split(nav, sid);
        case 'reset':
          app.routeOp('removeService', {'id': sid});
        case 'delete':
          confirmSheet(app, tr('删除「{0}」', 'Delete {0}', [name]), tr('删除', 'Delete'), () => app.routeOp('removeService', {'id': sid}), body: tr('它里面的规则也会一起删除。', 'Its rules are deleted with it.'));
      }
    });
  }

  Future<void> _split(NavigatorState nav, String sid) async {
    if (!await app.routeOp('splitService', {'id': sid})) return;
    for (final g in _groups(app)) {
      if (g['id'] != id && _list(g, 'services').any((s) => s['id'] == sid)) {
        nav.pushReplacement(routeOf(GroupPage(app: app, id: g['id'] as String, service: sid)));
        return;
      }
    }
  }

  /// `fixed` is a rule of a rule set: its source keeps it, so it only shows.
  Widget _ruleRow(Look l, Map s, Map r, {bool fixed = false}) {
    final builtin = r['builtin'] == true, off = r['off'] == true || s['off'] == true;
    final skips = _skipsVpn(app, r);
    final unlisted = r['unlisted'] == true; // its GeoSite or GeoIP list isn't in the data
    // What the list's order makes of it: a group above may take all of it.
    final shadowed = off ? '' : r['shadowed'] as String? ?? '';
    final ahead = !off && r['ahead'] == true; // inside the tailnet, so before it
    final note = skips ? _skipsWord() : (unlisted ? tr('数据里没有这个列表，未生效', 'Not in the data: not in use') : null);
    final label = Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      Line1(r['shown'] as String? ?? '', l.text(14, color: off || note != null || shadowed.isNotEmpty ? l.mute : l.ink, lh: 20)),
      Text(note != null ? '${r['kindName']} · $note' : r['kindName'] as String? ?? '', style: l.text(12, color: note != null ? l.warnT : l.mute, lh: 16)),
      if (shadowed.isNotEmpty) Text(shadowed, style: l.text(12, color: l.warnT, lh: 16)),
      if (ahead) Text(tr('在 Tailscale 网络里，所以排在它前面', 'Inside the tailnet, so it goes before it'), style: l.text(12, color: l.mute, lh: 16)),
    ]);
    return Container(
      constraints: const BoxConstraints(minHeight: 44),
      padding: const EdgeInsets.only(left: 2),
      child: Row(children: [
        Expanded(
          child: fixed || builtin || !_editable(app, r)
              ? label
              : Tap(label: tr('编辑规则', 'Edit rule'), onTap: () => _editRule(app, id, s, r), child: SizedBox(width: double.infinity, child: label)),
        ),
        if (!fixed && r['resolvable'] == true) ...[
          Chip(
            text: tr('解析域名', 'Resolve'),
            on: r['resolve'] == true,
            onTap: () => app.routeOp('setResolve', {'id': s['id'], 'text': r['text'], 'on': r['resolve'] != true}),
          ),
          const SizedBox(width: 6),
        ],
        if (fixed)
          const SizedBox.shrink()
        else if (builtin)
          Toggle(on: r['off'] != true, scale: .7, label: r['shown'] as String?, onTap: () => app.routeOp('toggleRule', {'id': s['id'], 'text': r['text']}))
        else
          _small('x', tr('删除规则', 'Delete rule'), () => app.routeOp('removeRule', {'kind': r['kind'], 'text': r['value'], 'route': id})),
      ]),
    );
  }

  /// A rule set under its name: how many rules, how fresh, and from where.
  String _setSub(Map s, Map set) {
    final local = set['local'] == true;
    if (s['off'] == true) return tr('已停用，这些规则不再生效', 'Off: these rules no longer apply');
    if (set['have'] != true) return local ? tr('本地副本不见了，请重新导入', 'The saved copy is gone. Import it again') : tr('本地副本不见了，点开后更新', 'The saved copy is gone. Open it and update');
    if ((set['error'] as String? ?? '').isNotEmpty) return tr('更新失败，继续使用上次的规则', 'Update failed; still using the last rules');
    final when = local ? tr('本地文件', 'Local file') : app.updatedText(set['updatedAt'] as int? ?? 0);
    return '${_setCount(set['count'] as int? ?? 0, 0)} · $when · ${set['where']}';
  }

  /// An open rule set: how its source is doing, and a taste of what it holds.
  /// The rules are the source's, so none is added or deleted here.
  Widget _setBody(Look l, Map g, Map s, Map set) {
    final sid = s['id'] as String;
    final have = set['have'] == true, local = set['local'] == true, busy = _updating.contains(sid);
    final count = set['count'] as int? ?? 0, skipped = set['skipped'] as int? ?? 0;
    final error = set['error'] as String? ?? '', target = set['target'] as String? ?? '';
    final preview = _list(set, 'preview');
    final small = l.text(12.5, color: l.mute, lh: 17), wrong = l.text(12.5, color: l.signalT, lh: 17);
    final Widget status;
    if (busy) {
      status = Shim(active: true, child: Text(tr('正在更新…', 'Updating…'), style: small));
    } else if (!have) {
      status = Text(local ? tr('本地副本不见了，请重新导入', 'The saved copy is gone. Import it again') : tr('本地副本不见了，点更新重新获取', 'The saved copy is gone. Update to fetch it again'), style: wrong);
    } else if (error.isNotEmpty) {
      status = Text(tr('更新失败，继续使用上次的 {0} 条规则：{1}', 'Update failed; still using the last {0} rules: {1}', [count, error]), style: wrong);
    } else {
      status = Text(local ? tr('本地文件，不自动更新', "Local file, doesn't update by itself") : tr('每天自动更新', 'Updates daily'), style: small);
    }
    return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      status,
      if (target.isNotEmpty) Text(tr('取自一份完整配置里发往「{0}」的规则。', 'The rules a whole config sends to {0}.', [target]), style: small),
      if (skipped > 0) Text(tr('有 {0} 条规则不支持，已跳过。', skipped == 1 ? '{0} unsupported rule was skipped.' : '{0} unsupported rules were skipped.', [skipped]), style: small),
      for (final r in preview) _ruleRow(l, s, r, fixed: true),
      if (count > preview.length) Padding(padding: const EdgeInsets.only(top: 4), child: Text(tr('还有 {0} 条，由来源维护，这里不能单独改。', "{0} more, kept by the source; they can't be edited here.", [count - preview.length]), style: small)),
      const SizedBox(height: 6),
      Row(children: [
        if (!local) ...[Btn(tr('更新', 'Update'), minH: 36, fontSize: 13, onTap: busy ? null : () => _updateSet(sid)), const SizedBox(width: 6)],
        Btn(tr('更多', 'More'), minH: 36, fontSize: 13, padH: 0, kind: BtnKind.plain, onTap: () => _serviceMenu(g, s)),
      ]),
    ]);
  }

  String _serviceSub(Map s) {
    final set = s['set'] as Map?;
    if (set != null) return _setSub(s, set);
    if (s['off'] == true) return tr('已停用，这些流量回到「其他流量」', 'Off: its traffic goes back to Other');
    final live = _live(s);
    if (live.isEmpty) return tr('还没有规则', 'No rules yet');
    final first = live.take(2).map((r) => r['shown'] as String? ?? '').join(tr('、', ', '));
    final line = tr('{0} 条规则 · {1}', live.length == 1 ? '{0} rule · {1}' : '{0} rules · {1}', [live.length, first]);
    return live.length > 2 ? '$line${tr(' 等', ' and more')}' : line;
  }

  Widget _service(Look l, Map g, Map s) {
    final sid = s['id'] as String;
    final open = _openServices.contains(sid);
    final rules = _list(s, 'rules');
    final except = ((s['except'] as List?) ?? const []).cast<String>(); // domains its rules leave to 其他流量
    final off = s['off'] == true, mine = s['mine'] == true;
    final set = s['set'] as Map?;
    final sets = [for (final o in _list(g, 'services')) if (o['set'] != null) o['id'] as String];
    final at = sets.indexOf(sid);
    final tag = mine
        ? null
        : set != null
            ? tr('规则集', 'Rule set')
            : (s['builtin'] == true ? (s['changed'] == true ? '${tr('内置', 'Built-in')} · ${tr('已改动', 'Changed')}' : tr('内置', 'Built-in')) : tr('自定义', 'Custom'));
    return Column(key: _serviceKeys.putIfAbsent(sid, GlobalKey.new), crossAxisAlignment: CrossAxisAlignment.start, children: [
      hairBottom(
        l,
        Row(children: [
          Expanded(
            child: Tap(
              onTap: () => setState(() => open ? _openServices.remove(sid) : _openServices.add(sid)),
              child: Container(
                constraints: const BoxConstraints(minHeight: 52),
                padding: const EdgeInsets.symmetric(vertical: 6),
                child: Row(children: [
                  AnimatedRotation(turns: open ? .25 : 0, duration: const Duration(milliseconds: 240), curve: easeCard, child: Ic('chev', size: 15, color: l.mute)),
                  const SizedBox(width: 6),
                  Expanded(
                    child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                      Row(children: [
                        Flexible(child: Line1(s['name'] as String? ?? sid, l.text(15, color: off ? l.mute : l.ink, lh: 21))),
                        if (tag != null) ...[const SizedBox(width: 6), Text(tag, maxLines: 1, style: l.text(11.5, color: l.faint, lh: 16))],
                      ]),
                      Text(_serviceSub(s), maxLines: 1, overflow: TextOverflow.ellipsis, style: l.text(12.5, color: l.mute, lh: 17)),
                    ]),
                  ),
                ]),
              ),
            ),
          ),
          // Rule sets apply in the order listed, which the desktop drags.
          if (set != null && sets.length > 1) ...[
            _arrow(true, at == 0 ? null : () => app.routeOp('moveRuleSet', {'id': sid, 'to': sets[at - 1]})),
            _arrow(false, at == sets.length - 1 ? null : () => app.routeOp('moveRuleSet', {'id': sid, 'to': sets[at + 1]})),
          ],
          if (!mine) Toggle(on: !off, scale: .82, label: s['name'] as String?, onTap: () => app.routeOp('toggleService', {'id': sid})),
        ]),
      ),
      Accordion(
        open: open,
        builder: (context) => Padding(
          padding: const EdgeInsets.fromLTRB(21, 4, 0, 10),
          child: set != null ? _setBody(l, g, s, set) : Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            if (mine) Padding(padding: const EdgeInsets.only(bottom: 4), child: Text(tr('在活动页点开一条连接，选「让它走…」加的规则放在这里。', 'Rules made with Send via… in Activity land here.'), style: l.text(12.5, color: l.mute, lh: 17))),
            if (rules.isEmpty) Padding(padding: const EdgeInsets.symmetric(vertical: 4), child: Text(tr('还没有规则，在下面加一条。', 'No rules yet. Add one below.'), style: l.text(13, color: l.faint, lh: 18))),
            for (final r in rules) _ruleRow(l, s, r),
            if (except.isNotEmpty)
              Padding(
                padding: const EdgeInsets.only(top: 4),
                child: Text(tr('例外：{0} 不走这里，交给「其他流量」（Google Play 下载应用用到它们）。', 'Except {0}, which go to Other instead (Google Play downloads apps from them).', [except.map((d) => '*.$d').join(tr('、', ', '))]), style: l.text(12.5, color: l.mute, lh: 17)),
              ),
            const SizedBox(height: 6),
            Row(children: [
              // A rule of the default route's would change nothing.
              if (g['pointless'] != true) ...[Btn(tr('添加规则', 'Add rule'), minH: 36, fontSize: 13, onTap: () => _addRule(s)), const SizedBox(width: 6)],
              if (!mine) Btn(tr('更多', 'More'), minH: 36, fontSize: 13, padH: 0, kind: BtnKind.plain, onTap: () => _serviceMenu(g, s)),
            ]),
          ]),
        ),
      ),
    ]);
  }

  void _groupMenu(BuildContext context, Map g) {
    final name = g['name'] as String;
    final nav = Navigator.of(context);
    pickSheet<String>(app, name, [
      PickOption('rename', tr('重命名', 'Rename')),
      PickOption('delete', tr('删除路由组', 'Delete route group'), danger: true),
    ], (v) {
      if (v == 'rename') {
        inputSheet(app, tr('重命名路由组', 'Rename route group'), (t) {
          if (t.isNotEmpty) app.routeOp('renameGroup', {'id': id, 'name': t});
        }, initial: name);
        return;
      }
      final rules = (g['ownRules'] as num?)?.toInt() ?? 0, services = (g['ownServices'] as num?)?.toInt() ?? 0;
      final builtins = _list(g, 'services').any((s) => s['builtin'] == true);
      Future<void> delete(bool drop) async {
        if (drop && !builtins) {
          if (await app.routeOp('deleteGroup', {'id': id, 'to': 'default', 'drop': true})) nav.maybePop();
          return;
        }
        final title = drop ? tr('「{0}」里的内置服务移到', 'Move the built-in services in {0} to', [name]) : tr('「{0}」里的服务移到', 'Move the services in {0} to', [name]);
        pickSheet<String>(app, title, [for (final o in _groups(app)) if (o['id'] != id && o['reject'] != true) PickOption(o['id'] as String, o['name'] as String)], (to) async {
          if (await app.routeOp('deleteGroup', {'id': id, 'to': to, 'drop': drop})) nav.maybePop();
        });
      }

      if (rules + services == 0) {
        delete(false);
        return;
      }
      pickSheet<bool>(app, tr('删除「{0}」', 'Delete {0}', [name]), [
        PickOption(false, tr('把规则和服务移到别的组', 'Move my rules and services to another group')),
        PickOption(true, _ownLabel(rules, services), sub: builtins ? tr('内置服务仍交给你选的组', 'Built-in services still go to a group you choose') : null, danger: true),
      ], delete);
    });
  }

  /// What deleting a group with drop takes along (routes.OwnLabel).
  String _ownLabel(int rules, int services) {
    if (services == 0) return tr('连同我加的 {0} 条规则一起删除', 'Also delete my rules in it ({0})', [rules]);
    if (rules == 0) return tr('连同我加的 {0} 个服务一起删除', 'Also delete my services in it ({0})', [services]);
    return tr('连同我加的 {0} 条规则、{1} 个服务一起删除', 'Also delete my rules ({0}) and services ({1}) in it', [rules, services]);
  }

  /// 我的规则 with rules first, the services, then an empty 我的规则.
  List<Map> _sorted(Map g) {
    int at(Map s) => s['mine'] != true ? 1 : (_list(s, 'rules').isNotEmpty ? 0 : 2);
    final list = [..._list(g, 'services')];
    final index = {for (final (i, s) in list.indexed) s: i};
    list.sort((a, b) {
      final c = at(a) - at(b);
      return c != 0 ? c : index[a]! - index[b]!;
    });
    return list;
  }

  Widget _note(Look l, String text) => Container(
        width: double.infinity,
        margin: const EdgeInsets.fromLTRB(16, 8, 16, 0),
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 9),
        decoration: BoxDecoration(color: l.paper2, borderRadius: l.br(10)),
        child: Text(text, style: l.text(13, color: l.ink2, lh: 18)),
      );

  String _countLine(Map g) {
    final services = _list(g, 'services');
    final named = services.where((s) => s['mine'] != true && s['off'] != true).length;
    final live = services.fold(0, (n, s) => n + _liveCount(s));
    final pct = ((app.todayShare[id] ?? 0) * 100).round();
    if (g['reject'] == true) return tr('{0} 个服务 · {1} 条规则', '{0} services · {1} rules', [named, live]);
    if (id == 'default') return tr('今日 {0}% 的流量', "{0}% of today's traffic", [pct]);
    return tr('{0} 个服务 · {1} 条规则 · 今日 {2}% 的流量', "{0} services · {1} rules · {2}% of today's traffic", [named, live, pct]);
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: app,
      builder: (context, _) {
        final l = Skin.of(context);
        final g = _g;
        if (g == null) return SubPage(title: tr('路由组', 'Route groups'), children: const []);
        _scrollWhenReady(g);
        final direct = g['direct'] == true, reject = g['reject'] == true, chooses = g['chooses'] == true;
        final canEdit = id != 'default' && (!direct || chooses);
        final named = _list(g, 'services').where((s) => s['mine'] != true).length;
        return SubPage(
          title: g['name'] as String? ?? id,
          eager: true,
          fold: true,
          actions: [
            // A service in the default route would change nothing.
            if (g['pointless'] != true) Btn(tr('添加服务', 'Add a service'), minH: 44, onTap: () => _addService(g)),
            if (canEdit) ...[const SizedBox(width: 8), IconBox('more', label: tr('更多', 'More'), onTap: () => _groupMenu(context, g))],
          ],
          children: [
            Padding(padding: const EdgeInsets.fromLTRB(16, 2, 16, 0), child: Text(_countLine(g), style: l.text(13, color: l.mute, lh: 18))),
            if (chooses) _exit(l, g),
            if (g['lockable'] == true) _lock(l, g),
            if (reject)
              _note(l, tr('命中这里规则的连接会被拒绝，不经过节点，所以没有节点策略。', "Connections matching the rules here are refused, with no node, so there's no node strategy."))
            else if (direct && chooses)
              _note(
                  l,
                  tr('这个路由组的流量用本机网络访问，不经过节点。节点策略会保留，切回「走节点」后和原来一样。', "This group's traffic uses this machine's network, with no node. Its node strategy is kept, and is as it was once you switch back to a node.") +
                      (app.mode == 'global' ? tr('现在是全局模式，所有流量仍走节点，回到规则模式后生效。', " Global mode sends everything through a node, so this applies once you're back in rule mode.") : ''))
            else if (direct)
              _note(l, tr('这里的流量直接连接，不经过节点，所以没有节点策略。', "Traffic here connects directly, with no node, so there's no node strategy."))
            else
              _strategy(l, g, _cfgOf(app, id)),
            if (g['pointless'] == true)
              _note(l, tr('没命中上面任何规则的流量走这里。这里的规则排在最后，不会改变任何流量的去向，所以不能在这里加规则或服务；想让一个网站走这里的出口，就让上面的路由组都不认它。', 'Traffic no rule above matched goes here. Rules here come last and change nothing, so none can be added here; to send a site out this way, leave it to no group above.')),
            // An empty 我的规则 of the default route: nothing can be added there.
            section(l, tr('服务 · {0}', 'Services · {0}', [named]), [
              for (final s in _sorted(g))
                if (!(g['pointless'] == true && s['mine'] == true && _list(s, 'rules').isEmpty)) _service(l, g, s),
            ]),
            if (!direct) _sites(l, g),
          ],
        );
      },
    );
  }
}

/// Adds a rule to a service, or edits one of the user's: the kind can be left
/// to be worked out, and what will be added shows as it's typed. Editing, it
/// also picks the group the rule goes by. It stays up when the rule is refused.
class _RuleSheet extends StatefulWidget {
  const _RuleSheet({required this.app, required this.route, required this.service, required this.serviceName, this.onImportSet, this.old});
  final AppState app;
  final String route, service, serviceName;

  /// Opens 导入规则集 with the link that was typed here.
  final void Function(String link)? onImportSet;

  /// The rule being edited, as the bridge stores it; null to add one.
  final Map<String, Object?>? old;

  @override
  State<_RuleSheet> createState() => _RuleSheetState();
}

class _RuleSheetState extends State<_RuleSheet> {
  final _c = TextEditingController();
  String _kind = ''; // worked out from what's typed
  late String _route = widget.route; // where an edited rule goes
  bool _picking = false; // the groups show in place of the field
  Map? _preview;
  String? _error, _conflict;
  bool _busy = false;
  int _asked = 0;
  List<({String id, String name})>? _apps; // the installed ones, once listed
  bool _listing = false;
  final _seen = <String, bool?>{}; // whether bowel can see a typed package; null while asked or unknown
  late bool _resolve = widget.old?['resolve'] == true; // a rule of addresses looks names up to match

  bool get _editing => widget.old != null;

  /// Whether the rule is one of addresses, which may look names up.
  bool get _resolvable => _preview != null ? _preview!['resolvable'] == true : _kind == 'ip' || _kind == 'geoip';

  /// The switch as shown: on, or the pasted rule resolves (a mihomo rule
  /// without no-resolve).
  bool get _resolveOn => _resolve || _preview?['resolve'] == true;

  /// A rule for an app, by its package: the field then also searches the
  /// installed apps listed under it.
  bool get _app => _kind == 'app';

  @override
  void initState() {
    super.initState();
    final old = widget.old;
    if (old != null) {
      _kind = old['kind'] as String? ?? '';
      _c.text = old['value'] as String? ?? '';
      _changed();
    }
    if (_app) _loadApps();
  }

  Future<void> _loadApps() async {
    if (_apps != null || _listing) return;
    _listing = true;
    var list = const <({String id, String name})>[];
    try {
      list = await Shell.instance.listApps();
    } catch (_) {
      // No list: a package name can still be typed.
    }
    if (mounted) setState(() => _apps = list);
  }

  /// Asks once whether bowel can see a typed package the list does not have:
  /// the list is the apps with an icon, and Android hides some others from
  /// it, whose connections then never name their app.
  Future<void> _see(String id) async {
    if (_seen.containsKey(id) || (_apps?.any((a) => a.id == id) ?? false)) return;
    _seen[id] = null;
    final v = await Shell.instance.canSeeApp(id);
    if (mounted) setState(() => _seen[id] = v);
  }

  /// Why app `name` takes no rule.
  String _skipsWhy(String name) => tr('{0} 已设为不走 Bowel（设置 ›「不走 Bowel 的 App」），重新连接 VPN 后它的连接不经过 Bowel，这条规则不会生效。先在那里打开它。', '{0} is set to skip Bowel (Settings › Apps that skip Bowel): once the VPN reconnects its connections bypass Bowel and this rule would not match. Turn it on there first.', [name]);

  /// A link to a rule file. As a rule it would only give its domain.
  static final _setLink = RegExp(r'^https?://[^/\s]+/\S*\.(ya?ml|list|txt|mrs|conf)(\?\S*)?$', caseSensitive: false);

  Map<String, Object?> get _args => {
        ...(_editing ? {'old': widget.old, 'kind': _kind, 'text': _c.text.trim(), 'route': _route} : {'kind': _kind, 'text': _c.text.trim(), 'route': widget.route, 'service': widget.service}),
        if (_resolvable) 'resolve': _resolveOn,
      };

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  Future<void> _changed() async {
    final text = _c.text.trim();
    final ask = ++_asked;
    if (text.isEmpty) {
      setState(() {
        _preview = _error = _conflict = null;
      });
      return;
    }
    if (_app) {
      // What's typed may be a search: only a whole package becomes the rule.
      final name = _list(widget.app.routing, 'kinds').where((k) => k['id'] == 'app').firstOrNull?['name'];
      final skips = widget.app.excludedApps.contains(text);
      setState(() {
        _preview = isPackage(text) && !skips ? {'value': text, 'kindName': name ?? ''} : null;
        _error = skips ? _skipsWhy(_apps?.where((a) => a.id == text).firstOrNull?.name ?? text) : null;
        _conflict = null;
      });
      if (isPackage(text)) _see(text);
      return;
    }
    final out = await widget.app.previewRule(_kind, text);
    if (!mounted || ask != _asked) return;
    setState(() {
      _preview = out?['error'] == null ? out : null;
      _error = out?['error'] as String?;
      _conflict = null;
    });
  }

  Future<void> _save() async {
    final text = _c.text.trim();
    if (_busy || text.isEmpty) return;
    if (_app && !isPackage(text)) {
      setState(() => _error = tr('选一个 App，或写完整的包名', 'Pick an app, or type its full package name'));
      return;
    }
    if (_app && widget.app.excludedApps.contains(text)) {
      final name = _apps?.where((a) => a.id == text).firstOrNull?.name ?? text;
      setState(() => _error = _skipsWhy(name));
      return;
    }
    setState(() => _busy = true);
    final out = await (_editing ? widget.app.editServiceRule(_args) : widget.app.addServiceRule(_args));
    if (!mounted) return;
    if (out.conflict == null && out.error == null) {
      widget.app.closeSheet();
      return;
    }
    setState(() {
      _busy = false;
      _conflict = out.conflict;
      _error = out.error;
    });
  }

  /// 走: the group an edited rule goes by, picked in the sheet so that what
  /// was typed stays.
  List<Widget> _via(Look l) {
    final groups = _groups(widget.app);
    final at = groups.where((g) => g['id'] == _route).firstOrNull;
    Widget row(String id, String name, {Widget? trailing, required VoidCallback onTap}) => Tap(
          label: name,
          onTap: onTap,
          child: Container(
            constraints: const BoxConstraints(minHeight: 44),
            padding: const EdgeInsets.symmetric(horizontal: 12),
            child: Row(children: [
              Square(l.route(id)),
              const SizedBox(width: 10),
              Expanded(child: Line1(name, l.text(14, color: l.ink, lh: 20))),
              ?trailing,
            ]),
          ),
        );
    return [
      const SizedBox(height: 8),
      Tap(
        label: tr('走', 'Via'),
        onTap: () => setState(() => _picking = !_picking),
        child: Container(
          constraints: const BoxConstraints(minHeight: 44),
          padding: const EdgeInsets.symmetric(horizontal: 12),
          decoration: BoxDecoration(color: l.paper2, borderRadius: l.br(11)),
          child: Row(children: [
            Text(tr('走', 'Via'), style: l.text(14, color: l.mute, lh: 20)),
            const SizedBox(width: 12),
            const Spacer(),
            Square(l.route(_route)),
            const SizedBox(width: 8),
            Flexible(child: Line1(at?['name'] as String? ?? _route, l.text(14, color: l.ink, lh: 20))),
            const SizedBox(width: 4),
            AnimatedRotation(turns: _picking ? .25 : 0, duration: const Duration(milliseconds: 200), curve: easeCard, child: Ic('chev', size: 15, color: l.mute)),
          ]),
        ),
      ),
      if (_picking)
        Flexible(
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxHeight: 220),
            child: ListView(shrinkWrap: true, padding: const EdgeInsets.only(top: 4), children: [
              // 其他流量 only for a rule already there: one sent there changes nothing.
              for (final g in groups.where((g) => g['pointless'] != true || g['id'] == widget.route))
                row(g['id'] as String, g['name'] as String? ?? '',
                    trailing: g['id'] == _route ? Ic('check', size: 16, color: l.ink2) : null,
                    onTap: () => setState(() {
                          _route = g['id'] as String;
                          _picking = false;
                          _conflict = _error = null;
                        })),
            ]),
          ),
        ),
    ];
  }

  /// The installed apps whose name or package has what's typed, to pick one
  /// by. One 不走 bowel 的 App keeps out of the VPN shows, and says why it takes no rule.
  Widget _appList(Look l) {
    final apps = _apps;
    final small = l.text(13, color: l.mute, lh: 18);
    if (apps == null) {
      return Padding(padding: const EdgeInsets.only(top: 8), child: Shim(active: true, child: Text(tr('正在列出 App…', 'Listing apps…'), style: small)));
    }
    final q = _c.text.trim().toLowerCase();
    final rows = [for (final a in apps) if (q.isEmpty || a.name.toLowerCase().contains(q) || a.id.toLowerCase().contains(q)) a];
    if (rows.isEmpty) {
      final typed = _c.text.trim();
      if (isPackage(typed) && _seen[typed] == false) {
        // Flexible, as the list is: the keyboard leaves little room.
        return Flexible(
          child: SingleChildScrollView(
            padding: const EdgeInsets.only(top: 8),
            child: Text(tr('Bowel 看不到这个 App：没装，或者系统对其他 App 隐藏了它。看不到时，这条规则不会生效。', "Bowel can't see this app: it isn't installed, or Android hides it from other apps. While Bowel can't see it, the rule won't match."), style: l.text(13, color: l.warnT, lh: 18)),
          ),
        );
      }
      return Padding(
        padding: const EdgeInsets.only(top: 8),
        child: Text(isPackage(q) ? tr('列表里没有这个包名，也可以照样添加。', "It isn't in the list; it can be added all the same.") : tr('没有名字含「{0}」的 App。', 'No app has “{0}” in its name.', [typed]), style: small),
      );
    }
    final out = widget.app.excludedApps;
    Widget row(({String id, String name}) a) {
      final skips = out.contains(a.id), picked = _c.text.trim() == a.id;
      return Tap(
        label: a.name,
        onTap: () {
          if (skips) {
            setState(() => _error = _skipsWhy(a.name));
            return;
          }
          _c.value = TextEditingValue(text: a.id, selection: TextSelection.collapsed(offset: a.id.length));
          _changed();
        },
        child: Container(
          constraints: const BoxConstraints(minHeight: 44),
          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 4),
          child: Row(children: [
            Expanded(
              child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                Line1(a.name, l.text(14, color: skips ? l.mute : l.ink, lh: 20)),
                Line1(skips ? '${a.id} · ${tr('不走 Bowel', 'skips Bowel')}' : a.id, l.text(12, color: l.mute, lh: 16)),
              ]),
            ),
            if (picked) Ic('check', size: 16, color: l.ink2),
          ]),
        ),
      );
    }

    // Flexible: with the keyboard up the sheet has less room than the list
    // would take, and the list gives way rather than push the Add button off.
    return Flexible(
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxHeight: 240),
        child: ListView(shrinkWrap: true, padding: const EdgeInsets.only(top: 4), children: [for (final a in rows) row(a)]),
      ),
    );
  }

  List<Widget> _resolveRow(Look l) => [
        const SizedBox(height: 8),
        Row(children: [
          Expanded(child: Text(tr('匹配时解析域名', 'Resolve to match'), style: l.text(14, lh: 20))),
          Toggle(on: _resolveOn, scale: .7, label: tr('匹配时解析域名', 'Resolve to match'), onTap: () => setState(() => _resolve = !_resolveOn)),
        ]),
        Text(_resolveNote(), style: l.text(12, color: l.mute, lh: 16)),
      ];

  Future<void> _move() async {
    final args = _args;
    setState(() => _busy = true);
    await widget.app.routeOp('moveRule', args);
    if (mounted) widget.app.closeSheet();
  }

  @override
  Widget build(BuildContext context) {
    final l = Skin.of(context);
    final kinds = _list(widget.app.routing, 'kinds');
    Widget chip(String kind, String name) => Padding(
          padding: const EdgeInsets.only(right: 6),
          child: Chip(
            text: name,
            on: _kind == kind,
            onTap: () {
              _kind = kind;
              if (_app) _loadApps();
              _changed();
            },
          ),
        );
    final conflict = _conflict;
    final link = _c.text.trim();
    final uri = Uri.tryParse(link);
    return Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
      Text(_editing ? tr('编辑规则', 'Edit rule') : tr('添加规则', 'Add rule'), style: l.text(15, weight: 700, lh: 21)),
      Text(widget.serviceName, maxLines: 1, overflow: TextOverflow.ellipsis, style: l.text(12.5, color: l.mute, lh: 17)),
      const SizedBox(height: 8),
      if (conflict == null && !_editing && !_app && uri != null && _setLink.hasMatch(link))
        Padding(
          padding: const EdgeInsets.only(bottom: 8),
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text(tr('这像是规则集的链接。添加规则只会加上域名 {0}，不会用里面的规则。', "This looks like a rule set's link. Add rule only adds the domain {0}, not the rules inside.", [_preview?['value'] ?? uri.host]), style: l.text(13, color: l.warnT, lh: 18)),
            const SizedBox(height: 6),
            Btn(tr('导入规则集', 'Import rule set'), minH: 36, padH: 10, fontSize: 13, onTap: _busy ? null : () => widget.onImportSet?.call(link)),
          ]),
        )
      else if (conflict != null)
        Padding(
          padding: const EdgeInsets.only(bottom: 8),
          child: Row(children: [
            Expanded(child: Text(tr('{0} 已经在 {1} 里，一条规则只能属于一个服务。', '{0} is already in {1}; a rule belongs to one service.', [_preview?['value'] ?? _c.text.trim(), conflict]), style: l.text(13, color: l.warnT, lh: 18))),
            if (!_editing) ...[
              const SizedBox(width: 8),
              Btn(tr('移过来', 'Move here'), minH: 36, padH: 10, fontSize: 13, onTap: _busy ? null : _move),
            ],
          ]),
        )
      else
        Padding(
          padding: const EdgeInsets.only(bottom: 8),
          child: Text(
            _error ??
                (_preview == null
                    ? switch (_kind) {
                        'app' => tr('这个 App 的所有连接都走这个路由组，不管连到哪里，排在其他规则之前。', 'All of the app\'s connections go by this group, wherever they go, ahead of other rules.'),
                        'geo' => tr('写 GeoSite 列表的名字，列表里的域名都走这个路由组。', 'Type a GeoSite list\'s name: the domains in it go by this group.'),
                        'geoip' => tr('写 GeoIP 列表的名字，列表里的地址都走这个路由组。', 'Type a GeoIP list\'s name: the addresses in it go by this group.'),
                        'port' => tr('写端口、范围，或用逗号隔开的几个；前面加 tcp 或 udp 只管一种。去这些端口的连接都走这个路由组。53、80、443 所有网站都用，不能写。', 'Type a port, a range, or several split by commas; put tcp or udp before them for that one alone. Connections to these ports go by this group. 53, 80 and 443 can\'t be used: every site uses them.'),
                        _ => tr('粘贴链接也可以，会自动提取域名；mihomo 的规则写法也认，如 GEOSITE,youtube。', 'A pasted link works too: the domain is taken from it. So does a rule as mihomo writes it, as GEOSITE,youtube.'),
                      }
                    : _editing
                        ? tr('保存后：{0} · {1}', 'Will save: {0} · {1}', [_preview!['value'], _preview!['kindName']])
                        : tr('添加后：{0} · {1}', 'Will add: {0} · {1}', [_preview!['value'], _preview!['kindName']])),
            style: l.text(13, color: _error != null ? l.signalT : (_preview != null ? l.ink2 : l.mute), lh: 18),
          ),
        ),
      SizedBox(
        height: 36,
        child: ListView(scrollDirection: Axis.horizontal, children: [
          chip('', tr('自动识别', 'Detect')),
          // 应用 next, where a narrow phone shows it: last, it sat past the
          // edge, and a second row of kinds would take room the keyboard leaves.
          for (final k in [...kinds.where((k) => k['id'] == 'app'), ...kinds.where((k) => k['id'] != 'app')]) chip(k['id'] as String, k['name'] as String),
        ]),
      ),
      const SizedBox(height: 8),
      Container(
        constraints: const BoxConstraints(minHeight: 44),
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 11),
        decoration: BoxDecoration(color: l.paper2, borderRadius: l.br(11)),
        child: BareField(
            hint: switch (_kind) {
              'app' => tr('搜索 App，或写包名', 'Search apps, or type a package name'),
              'geo' => tr('youtube、netflix 或 google@cn', 'youtube, netflix or google@cn'),
              'geoip' => tr('CN、private 或 telegram', 'CN, private or telegram'),
              'port' => tr('22、6881-6889 或 udp 3478-3481', '22, 6881-6889 or udp 3478-3481'),
              _ => tr('域名、IP 或链接', 'A domain, IP or link'),
            },
            controller: _c,
            autofocus: !_editing,
            keyboardType: _app || _kind == 'port' ? TextInputType.text : TextInputType.url,
            onChanged: (_) => _changed(),
            onSubmitted: (_) => _save()),
      ),
      if (_app) _appList(l),
      if (_resolvable) ..._resolveRow(l),
      if (_editing) ..._via(l),
      const SizedBox(height: 10),
      Btn(_editing ? tr('保存', 'Save') : tr('添加', 'Add'), kind: BtnKind.accent, expand: true, minH: 44, onTap: _busy ? null : _save),
    ]);
  }
}

/// What [_RuleSheet]'s resolve switch does, and what it costs.
String _resolveNote() => tr('连接只带域名、没有 IP 时，先查 DNS 拿到 IP 再匹配；关闭时这样的连接直接交给下一条规则。打开后，前面规则没认出的每个域名都要多查一次 DNS。',
    'When a connection comes with a domain and no IP, look the domain up and match its IP; off, such a connection goes on to the next rule. On, every domain the rules before this one miss costs a DNS lookup.');

/// Imports a rule set into a group. A link or a picked file is fetched and
/// checked as soon as it is given, and only what was shown can be imported: a
/// list's rules, or the rules a whole config sends to one of its targets.
class _SetSheet extends StatefulWidget {
  const _SetSheet({required this.app, required this.route, required this.routeName, required this.link, required this.onDone, required this.onView});
  final AppState app;
  final String route, routeName, link;

  /// The service the set became.
  final void Function(String service) onDone;

  /// Where a link that is already imported lives.
  final void Function(String group, String service) onView;

  @override
  State<_SetSheet> createState() => _SetSheetState();
}

class _SetSheetState extends State<_SetSheet> {
  late final _c = TextEditingController(text: widget.link);
  Timer? _wait;
  String? _path; // a picked file, in place of the link
  String _target = ''; // the one chosen of a whole config's
  List<Map> _targets = const [];
  int _left = 0; // rules of a whole config that can't be imported
  Map? _out; // the source as checked; without it nothing is imported
  String? _error;
  bool _checking = false, _busy = false;
  int _asked = 0;

  Map<String, Object?> get _args => {'input': _path == null ? _c.text.trim() : '', 'path': _path ?? '', 'text': _target, 'route': widget.route};

  bool get _ready => !_checking && !_busy && _out != null && _out!['dup'] == null && (_out!['count'] as int? ?? 0) > 0;

  @override
  void initState() {
    super.initState();
    if (widget.link.isEmpty) return;
    _checking = true;
    _check();
  }

  @override
  void dispose() {
    _wait?.cancel();
    _c.dispose();
    super.dispose();
  }

  /// Forgets what was checked: the source is another one now.
  void _reset() {
    _wait?.cancel();
    _asked++;
    _target = '';
    _targets = const [];
    _left = 0;
    _out = _error = null;
    _checking = false;
  }

  void _typed() {
    setState(() {
      _reset();
      _path = null;
      if (_c.text.trim().isEmpty) return;
      _checking = true;
      _wait = Timer(const Duration(milliseconds: 400), _check);
    });
  }

  Future<void> _pickFile() async {
    final path = await widget.app.pickFile();
    if (path == null || !mounted) return;
    _c.clear();
    setState(() {
      _reset();
      _path = path;
      _checking = true;
    });
    _check();
  }

  void _pickTarget(String name) {
    setState(() {
      _target = name;
      _out = _error = null;
      _checking = true;
    });
    _check();
  }

  void _otherTarget() => setState(() {
        _asked++;
        _target = '';
        _out = _error = null;
        _checking = false;
      });

  Future<void> _check() async {
    final ask = ++_asked;
    setState(() => _checking = true);
    final r = await widget.app.checkRuleSet(_args);
    if (!mounted || ask != _asked) return;
    final targets = _list(r.out, 'targets');
    setState(() {
      _checking = false;
      _error = r.error;
      _out = targets.isEmpty ? r.out : null;
      if (targets.isNotEmpty) {
        _targets = targets;
        _left = r.out?['left'] as int? ?? 0;
      }
    });
  }

  Future<void> _save() async {
    if (!_ready) return;
    setState(() => _busy = true);
    final r = await widget.app.importRuleSet(_args);
    if (!mounted) return;
    if (r.error == null) {
      widget.app.closeSheet();
      if (r.id != null) widget.onDone(r.id!);
      return;
    }
    setState(() {
      _busy = false;
      _out = null;
      _error = r.error;
    });
  }

  /// A whole config: what it is, what of it can come in, and its targets.
  Widget _targetList(Look l) {
    return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      Text(
        tr('这是一份完整配置，不是规则集。可以把其中发往一个目标的规则导入到「{0}」；它的节点、策略组和 DNS 不会带进来，不同目标之间的先后顺序也不保留。', "This is a whole config, not a rule set. The rules it sends to one target can be imported into {0}. Its nodes, groups and DNS are left out, and the order between targets isn't kept.", [widget.routeName]),
        style: l.text(13, color: l.ink2, lh: 18),
      ),
      const SizedBox(height: 4),
      for (final t in _targets)
        Tap(
          onTap: () => _pickTarget(t['name'] as String),
          child: Container(
            constraints: const BoxConstraints(minHeight: 48),
            padding: const EdgeInsets.symmetric(vertical: 6),
            decoration: BoxDecoration(border: Border(bottom: BorderSide(color: l.hair2))),
            child: Row(children: [
              Expanded(
                child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                  Text(t['name'] as String, maxLines: 2, overflow: TextOverflow.ellipsis, style: l.text(15, lh: 21)),
                  Text(_setCount(t['count'] as int? ?? 0, t['skipped'] as int? ?? 0), style: l.text(12.5, color: l.mute, lh: 17)),
                ]),
              ),
              Ic('chev', size: 15, color: l.mute),
            ]),
          ),
        ),
      if (_left > 0)
        Padding(
          padding: const EdgeInsets.only(top: 6),
          child: Text(
            tr('这份配置里共有 {0} 条规则不能导入：兜底规则、引用其他规则集的规则，或不支持的类型。', "{0} of its rules can't be imported: the final rule, rules that point to another rule set, or kinds that aren't supported.", [_left]),
            style: l.text(13, color: l.mute, lh: 18),
          ),
        ),
    ]);
  }

  /// A source that can be imported: its size, a taste of it, and where its
  /// traffic will go.
  Widget _checked(Look l, Map out) {
    final count = _setCount(out['count'] as int? ?? 0, out['skipped'] as int? ?? 0);
    final rules = _list(out, 'rules');
    final more = (out['count'] as int? ?? 0) - rules.length;
    return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      Text(
        _target.isEmpty ? tr('{0} · 来自 {1}', '{0} · from {1}', [count, out['where']]) : tr('「{0}」的 {1} · 来自 {2}', '{0}: {1} · from {2}', [_target, count, out['where']]),
        style: l.text(13, weight: 600, color: l.ink2, lh: 18),
      ),
      const SizedBox(height: 2),
      for (final r in rules)
        Row(children: [
          Expanded(child: Line1(r['shown'] as String? ?? '', l.text(14, lh: 24))),
          const SizedBox(width: 10),
          Text(r['kindName'] as String? ?? '', maxLines: 1, style: l.text(12.5, color: l.mute, lh: 17)),
        ]),
      if (more > 0) Text(tr('还有 {0} 条', '{0} more', [more]), style: l.text(13, color: l.mute, lh: 18)),
      const SizedBox(height: 4),
      Text(tr('命中的流量走「{0}」。和这个路由组里的其他规则一样，按它在列表里的位置匹配：上面的路由组先匹配。', "Matching traffic goes by {0}. Like the group's other rules, it is tried where the group is in the list: the groups above come first.", [widget.routeName]), style: l.text(13, color: l.ink2, lh: 18)),
    ]);
  }

  Widget _status(Look l) {
    final hint = l.text(13, color: l.mute, lh: 18);
    final out = _out;
    if (_checking) return Shim(active: true, child: Text(tr('正在下载并检查…', 'Downloading and checking…'), style: hint));
    if (_error != null) {
      return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Text(_error!, style: l.text(13, color: l.signalT, lh: 18)),
        Btn(tr('重试', 'Retry'), minH: 36, padH: 0, fontSize: 13, kind: BtnKind.plain, onTap: _busy ? null : _check),
      ]);
    }
    if (out == null) return _targets.isNotEmpty ? _targetList(l) : Text(tr('粘贴规则集链接，或选择本地 .yaml / .list 文件。', 'Paste a link to a rule set, or choose a local .yaml or .list file.'), style: hint);
    final dup = out['dup'] as Map?;
    if (dup == null) return _checked(l, out);
    return Row(children: [
      Expanded(child: Text(tr('已经导入到「{0}」了', 'Already imported to {0}', [dup['groupName']]), style: l.text(13, color: l.ink2, lh: 18))),
      const SizedBox(width: 8),
      Btn(tr('查看', 'View'), minH: 36, padH: 10, fontSize: 13, onTap: () {
        widget.app.closeSheet();
        widget.onView(dup['group'] as String, dup['service'] as String);
      }),
    ]);
  }

  @override
  Widget build(BuildContext context) {
    final l = Skin.of(context);
    return Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
      Text(tr('导入规则集', 'Import rule set'), style: l.text(15, weight: 700, lh: 21)),
      Text(widget.routeName, maxLines: 1, overflow: TextOverflow.ellipsis, style: l.text(12.5, color: l.mute, lh: 17)),
      const SizedBox(height: 8),
      Flexible(child: SingleChildScrollView(padding: const EdgeInsets.only(bottom: 8), child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        _status(l),
        if (_targets.isNotEmpty && _target.isNotEmpty)
          Align(alignment: Alignment.centerLeft, child: Btn(tr('选其他目标', 'Choose another target'), minH: 36, padH: 0, fontSize: 13, kind: BtnKind.plain, onTap: _busy ? null : _otherTarget)),
      ]))),
      Container(
        constraints: const BoxConstraints(minHeight: 44),
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 11),
        decoration: BoxDecoration(color: l.paper2, borderRadius: l.br(11)),
        child: BareField(hint: tr('规则集链接', 'Rule set link'), controller: _c, autofocus: widget.link.isEmpty, keyboardType: TextInputType.url, onChanged: (_) => _typed(), onSubmitted: (_) => _save()),
      ),
      const SizedBox(height: 10),
      Row(children: [
        if (Shell.instance.files) ...[Btn(tr('选择文件', 'Choose file'), minH: 44, onTap: _busy ? null : _pickFile), const SizedBox(width: 8)],
        Expanded(child: Opacity(opacity: _ready ? 1 : .4, child: Btn(tr('导入', 'Import'), kind: BtnKind.accent, expand: true, minH: 44, onTap: _ready ? _save : null))),
      ]),
    ]);
  }
}

/// 我的规则: what the user added, across the groups.
class MyRulesPage extends StatefulWidget {
  const MyRulesPage({super.key, required this.app});
  final AppState app;

  @override
  State<MyRulesPage> createState() => _MyRulesPageState();
}

class _MyRulesPageState extends State<MyRulesPage> {
  @override
  void initState() {
    super.initState();
    widget.app.refreshRouting();
  }

  @override
  Widget build(BuildContext context) {
    final app = widget.app;
    return ListenableBuilder(
      listenable: app,
      builder: (context, _) {
        final l = Skin.of(context);
        final rows = <Widget>[];
        for (final g in _groups(app)) {
          for (final s in _list(g, 'services')) {
            for (final r in _list(s, 'rules')) {
              if (r['builtin'] == true) continue;
              rows.add(hairBottom(
                l,
                Container(
                  constraints: const BoxConstraints(minHeight: 52),
                  padding: const EdgeInsets.symmetric(vertical: 6),
                  child: Row(children: [
                    Square(l.route(g['id'] as String)),
                    const SizedBox(width: 10),
                    Expanded(
                      child: Builder(builder: (_) {
                        final label = rowLabel(l, r['shown'] as String? ?? '', '${r['kindName']} · ${g['name']}${s['mine'] == true ? '' : ' · ${s['name']}'}${_skipsVpn(app, r) ? ' · ${_skipsWord()}' : ''}');
                        if (!_editable(app, r)) return label;
                        return Tap(label: tr('编辑规则', 'Edit rule'), onTap: () => _editRule(app, g['id'] as String, s, r), child: SizedBox(width: double.infinity, child: label));
                      }),
                    ),
                    Tap(
                      label: tr('删除规则', 'Delete rule'),
                      onTap: () => confirmSheet(app, tr('删除这条规则', 'Delete this rule'), tr('删除', 'Delete'), () => app.routeOp('removeRule', {'kind': r['kind'], 'text': r['value'], 'route': g['id']}), body: r['shown'] as String?),
                      child: SizedBox(width: 40, height: 44, child: Center(child: Ic('x', size: 18, color: l.ink2))),
                    ),
                  ]),
                ),
              ));
            }
          }
        }
        return SubPage(
          title: tr('我的规则', 'My rules'),
          children: [
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 16),
              child: rows.isEmpty
                  ? Padding(padding: const EdgeInsets.only(top: 24), child: Text(tr('还没有规则。在活动页点开一条连接，可以让它走指定路由。', 'No rules yet. Open a connection in Activity to send it through a chosen route.'), style: l.text(14, color: l.mute, lh: 20)))
                  : Column(children: rows),
            ),
          ],
        );
      },
    );
  }
}

/// Pushes a page in 设置's own stack, so swiping back works.
void pushPage(BuildContext context, Widget page) {
  Navigator.of(context).push(routeOf(page));
}

PageRoute<void> routeOf(Widget page) => PageRouteBuilder<void>(
      transitionDuration: const Duration(milliseconds: 320),
      reverseTransitionDuration: const Duration(milliseconds: 260),
      // a level for the D-pad, which goes back to the row it came from
      pageBuilder: (_, _, _) => FocusLevel(restore: true, child: page),
      transitionsBuilder: (_, a, _, child) => SlideTransition(
        position: Tween(begin: const Offset(1, 0), end: Offset.zero).animate(CurvedAnimation(parent: a, curve: easeCard)),
        child: child,
      ),
    );
