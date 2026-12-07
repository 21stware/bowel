import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart' show Clipboard, ClipboardData, MissingPluginException, PlatformException;
import 'package:flutter/widgets.dart' show AppLifecycleListener, AppLifecycleState, BuildContext, Element, GlobalKey, NavigatorState, TextEditingController, Widget, WidgetsBinding;

import 'core.dart';
import 'i18n.dart';
import 'nearby.dart';
import 'sample.dart';
import 'shell.dart';

/// What [AppState.showGroup] brings into view for a group's test sites.
const groupSites = '+sites';

class RouteCfg {
  RouteCfg(this.id, this.name, this.node, {this.auto = false}) : direct = node == null;

  final String id;
  String name;
  bool direct; // a group other than 直连 can be sent direct, and back
  String? node;
  bool auto;
  String policy = 'auto';

  /// Its exit lock: it leaves by a node or not at all.
  bool locked = false;

  /// scope, order or fixed when the group has no way out; null when it has.
  String? broken;
}

/// What the 代理 page says is wrong with a running tunnel.
class Alert {
  const Alert(this.level, this.text, this.detail, this.action, this.label);

  final String level, text;
  final String? detail, action, label;
}

/// One morph's worth of change. `alias` names a shared element that should
/// start from another element's place, like a tapped node flying to the title.
typedef Morpher = void Function(VoidCallback change, {Map<String, String>? alias});

class AppState extends ChangeNotifier {
  // settings
  String skin = 'paper';
  int setup = 0;

  // navigation
  int tab = 0;

  // the board
  bool on = true, issue = false;
  String? issueText;
  String? x, sub, pending;
  String mode = 'rule', region = 'all', range = 'day';
  bool testing = false;
  String nodeQuery = '';

  /// How the node picker orders its nodes: 'delay' (fastest first), 'name'
  /// or 'source' (the providers' order, then each provider's own node order).
  /// Kept while the app runs, across routes.
  String nodeSort = 'delay';

  var routes = [
    RouteCfg('default', '其他流量', '香港 03 IPLC', auto: true),
    RouteCfg('ai', 'AI 服务', '洛杉矶 VPS'),
    RouteCfg('media', '流媒体', '新加坡 01', auto: true),
    RouteCfg('dev', '开发', '东京 01', auto: true),
    RouteCfg('direct', '直连', null),
  ];

  RouteCfg? reject;
  Alert? alert;

  /// Every route a rule can send traffic to.
  List<RouteCfg> get ruleTargets => [...routes, if (reject != null) reject!];

  // the sheet over the page, and the settings' own stack of pages
  Widget Function(BuildContext)? sheet;
  int sheetId = 0;
  final settingsNav = GlobalKey<NavigatorState>();
  void Function(String routeId, {String? service})? openGroupPage;
  VoidCallback? openRoutesPage;

  // routing and settings, while their pages are up
  Map? routing;

  /// Each route's part of today's traffic.
  Map<String, double> todayShare = const {};
  bool vpnOnDemand = false;
  String vpnExcluded = '';

  /// Android: the app's card is kept out of Recents, so a phone that
  /// force-stops what "clear all" clears leaves the VPN running.
  bool hideFromRecents = false;

  /// Whether the VPN comes back by itself after a restart or an update of
  /// bowel, if it was on then. Read by the Android host's boot receiver.
  bool restoreOnBoot = true;

  /// Android: what keeps the VPN running in the background, as last asked
  /// (后台保活); null until then, and elsewhere.
  KeepAliveStatus? keepAlive;

  // activity
  bool showLog = false, paused = false;
  String filter = 'all', routeFilter = '', netFilter = '', sortBy = 'time', logFilter = 'all';
  int? openConn;
  String? toast;

  // providers
  int? openProvider;
  final openRegions = <String>{};
  bool providerTesting = false;
  String providerQuery = '';

  // first run
  String setupLink = '';
  final setupField = TextEditingController();
  final providerField = TextEditingController();
  bool addBusy = false;
  String? setupError;
  bool setupBusy = false;

  // from the core
  int userRules = 6;

  /// Whether a rule can name an app: on Android 10 and later.
  bool appRules = false;

  /// The port the proxy is shared with the LAN on; 0 when it isn't.
  int lan = 0;

  /// The provider whose own routing is in use, without its groups (the
  /// 路由组 page has those); null with bowel's.
  Map? imported;
  String coreText = 'mihomo · 运行中';
  String? _vpn;
  bool _seenView = false;

  /// A node's name in these pages → its name in the core.
  final _coreNames = <String, String>{};

  bool get _live => Core.instance.live;

  /// Set by the board while it's on screen.
  Morpher? morpher;

  RouteCfg route(String id) => routes.firstWhere((r) => r.id == id);
  List<RouteCfg> get proxied => routes.where((r) => !r.direct).toList();

  /// system, light or dark.
  String appearance = 'system';

  /// The theme color; '' keeps the skin's own.
  String accent = '';

  /// Whether the board's lines bend, as the logo's do.
  bool twisted = false;

  /// 皮肤动效 off: what moves in a skin, Christmas's snow and lights, holds
  /// still. The desktop's skinStill; like it, this phone's own, in no backup.
  bool skinStill = false;

  /// What each route carried in the last 7 and 30 days. Sample data has none.
  Map<String, int>? weekBytes, monthBytes;

  /// The totals of the chosen range; null for today, which comes with each tick.
  Map<String, int>? get rangeBytes => switch (range) { 'week' => weekBytes, 'month' => monthBytes, _ => null };

  /// Where the phone itself is on the map, once that has been measured.
  Place? you = sampleYou;

  static bool _placed(Map where) => ((where['country'] as String?) ?? '').isNotEmpty || ((where['city'] as String?) ?? '').isNotEmpty;

  Future<void> load() async {
    final prefs = await Shell.instance.loadPrefs();
    skin = prefs['skin'] ?? skin;
    appearance = prefs['appearance'] ?? appearance;
    accent = prefs['accent'] ?? accent;
    twisted = prefs['borders'] == 'twisted';
    skinStill = prefs['skinStill'] == '1';
    vpnOnDemand = prefs['vpnOnDemand'] == '1';
    hideFromRecents = prefs['hideFromRecents'] == '1';
    restoreOnBoot = prefs['restoreOnBoot'] != '0';
    vpnExcluded = prefs['vpnExcluded'] ?? '';
    updateDismissed = prefs['updateDismissed'] ?? '';
    appVersion = await Shell.instance.appVersion();
    if (!kIsWeb && defaultTargetPlatform == TargetPlatform.android) keepAlive = await Shell.instance.keepAliveStatus();
    setup = prefs['setupDone'] == '1' ? 0 : 1;
    notifyListeners();
  }

  void _morph(VoidCallback change, {Map<String, String>? alias}) {
    final m = morpher;
    if (m != null) {
      m(() {
        change();
        notifyListeners();
      }, alias: alias);
    } else {
      change();
      notifyListeners();
    }
  }

  void set(VoidCallback change) {
    change();
    notifyListeners();
  }

  void _later(int ms, VoidCallback fn) => Timer(Duration(milliseconds: ms), fn);

  void selectTab(int i, {bool fromShell = false}) {
    if (!fromShell) Shell.instance.setTab(i);
    if (tab == i) {
      // the tab you're already on: back to the board as it first opens
      if (x != null) collapse();
      return;
    }
    set(() {
      tab = i;
      x = null;
      sub = null;
    });
  }

  void open(String id) {
    if (pending != null) return;
    _morph(() {
      x = id;
      sub = null;
      region = 'all';
      nodeQuery = '';
    });
  }

  void collapse() => _morph(() {
        x = null;
        sub = null;
      });

  void openSub(String routeId) {
    if (pending != null) return;
    _morph(() {
      x = 'routes';
      sub = routeId;
      region = 'all';
      nodeQuery = '';
    });
  }

  void subBack() => _morph(() => sub = null);

  void toggleTake() {
    if (pending != null) return;
    if (_live) {
      _setVPN(!on);
      return;
    }
    set(() => pending = 'take');
    _later(850, () {
      _morph(() {
        on = !on;
        issue = false;
        pending = null;
      });
    });
  }

  void retake() {
    if (pending != null) return;
    if (_live) {
      _setVPN(true);
      return;
    }
    set(() => pending = 'take');
    _later(850, () {
      _morph(() {
        on = true;
        issue = false;
        pending = null;
      });
    });
  }

  Future<void> _setVPN(bool want) async {
    set(() => pending = 'take');
    try {
      final started = await Core.instance.setVPN(want);
      if (!started) {
        set(() => pending = null);
        return;
      }
    } catch (e) {
      set(() => pending = null);
      _toast(Core.message(e));
    }
  }

  void setMode(String m) {
    if (mode == m || pending != null) return;
    _morph(() => mode = m);
    _send('setMode', {'mode': m});
  }

  void pickNode(String routeId, String name) {
    final r = route(routeId);
    if (r.node == name || pending != null) return;
    _morph(() {
      r.node = name;
      r.auto = false;
      r.policy = 'fixed';
      pending = 'node:$routeId';
    }, alias: {'exit-$routeId': 'pick-$name'});
    if (_live) _send('select', {'route': routeId, 'node': _coreNames[name] ?? name});
    _later(800, () => set(() => pending = null));
  }

  /// How the group picks its node: auto, order or fixed.
  void setStrategy(String routeId, String mode) {
    final r = route(routeId);
    if (r.policy == mode) return;
    set(() {
      r.policy = mode;
      r.auto = mode != 'fixed';
    });
    if (_live) routeOp('setStrategy', {'id': routeId, 'mode': mode});
  }

  void toggleAuto(String routeId) => setStrategy(routeId, route(routeId).auto ? 'fixed' : 'auto');

  void test() async {
    set(() => testing = true);
    if (_live) {
      await _send('testRoute', {'route': sub ?? 'default'});
      set(() => testing = false);
      return;
    }
    _later(1000, () => set(() => testing = false));
  }

  void testProvider() async {
    set(() => providerTesting = true);
    final i = openProvider;
    if (_live && i != null && i < providers.length) {
      await _send('testProvider', {'id': providers[i].id});
      set(() => providerTesting = false);
      return;
    }
    _later(1100, () => set(() => providerTesting = false));
  }

  void showSheet(Widget Function(BuildContext) builder) => set(() {
        sheet = builder;
        sheetId++;
      });

  void closeSheet() {
    if (sheet != null) set(() => sheet = null);
  }

  /// Runs a core call, showing a failure; null then, and for "null" answers.
  Future<Object?> ask(String method, [Map<String, Object?> args = const {}]) async {
    try {
      return await Core.instance.call(method, args);
    } catch (e) {
      _toast(Core.message(e), ms: 4000);
      return null;
    }
  }

  Future<bool> send(String method, [Map<String, Object?> args = const {}]) => _send(method, args);

  /// Sets the LAN sharing user name and password together; null when saved,
  /// otherwise why not (for the sheet to show).
  Future<String?> setLanLogin(String user, String password) async {
    try {
      await Core.instance.call('setLanLogin', {'user': user, 'password': password});
      _toast(tr('已保存', 'Saved'));
      return null;
    } catch (e) {
      return Core.message(e);
    }
  }

  void say(String text, {int ms = 1600}) => _toast(text, ms: ms);

  void _syncTabTitles() => Shell.instance.setTabTitles([tr('代理', 'Proxy'),tr('活动', 'Activity'), 'Provider', tr('设置', 'Settings')]);

  /// Switches the interface. Every element rebuilds, because a word on
  /// screen can come from anywhere, and what the core wrote is asked for again.
  Future<void> setLanguage(String code) async {
    if (code == language) return;
    final unconnected = tr('未连接', 'Not connected');
    language = code;
    for (final r in routes) {
      if (r.node == unconnected) r.node = tr('未连接', 'Not connected');
    }
    _syncTabTitles();
    void mark(Element e) {
      e.markNeedsBuild();
      e.visitChildren(mark);
    }

    WidgetsBinding.instance.rootElement?.visitChildren(mark);
    if (!Core.instance.live) return;
    await _send('setLanguage', {'name': code});
    final view = await Core.instance.call('view');
    if (view is Map) _applyView(view);
    await refreshRouting();
    notifyListeners();
  }

  Future<void> refreshRouting() async {
    final r = await ask('routing');
    if (r is Map) set(() => routing = r);
  }

  Future<bool> routeOp(String op, Map<String, Object?> args) async {
    final ok = await _send('routeOp', {'op': op, ...args});
    await refreshRouting();
    return ok;
  }

  /// Adds a rule. A failure comes back for the sheet to show: the service
  /// that already holds the rule, or what's wrong with it.
  Future<({String? conflict, String? error})> addServiceRule(Map<String, Object?> args) => _ruleOp('addRule', args);

  /// Changes a rule of the user's: `old` is the rule as listed, the rest what
  /// it becomes. Refused the way [addServiceRule] is.
  Future<({String? conflict, String? error})> editServiceRule(Map<String, Object?> args) => _ruleOp('editRule', args);

  Future<({String? conflict, String? error})> _ruleOp(String op, Map<String, Object?> args) async {
    try {
      await Core.instance.call('routeOp', {'op': op, ...args});
    } catch (e) {
      final m = Core.message(e);
      return m.startsWith('conflict:') ? (conflict: m.substring(9), error: null) : (conflict: null, error: m);
    }
    await refreshRouting();
    return (conflict: null, error: null);
  }

  /// What a rule being typed would become. Null when it can't be asked.
  Future<Map?> previewRule(String kind, String text) async {
    try {
      final out = await Core.instance.call('parseRule', {'kind': kind, 'text': text});
      return out is Map ? out : null;
    } catch (_) {
      return null;
    }
  }

  /// Looks at a rule-set source: a link or a picked file, and for a whole
  /// config the target chosen. Nothing is saved; a failure is for the sheet.
  Future<({Map? out, String? error})> checkRuleSet(Map<String, Object?> args) async {
    try {
      final out = await Core.instance.call('checkRuleSet', args);
      return (out: out is Map ? out : null, error: null);
    } catch (e) {
      return (out: null, error: Core.message(e));
    }
  }

  /// Makes the source a service of `args['route']`, and returns its id.
  Future<({String? id, String? error})> importRuleSet(Map<String, Object?> args) async {
    try {
      final out = await Core.instance.call('importRuleSet', args);
      await refreshRouting();
      return (id: out is Map ? out['id'] as String? : null, error: null);
    } catch (e) {
      return (id: null, error: Core.message(e));
    }
  }

  /// Fetches a rule set again, and returns what went wrong. A download that
  /// failed also stays on the set's row, with the rules it had.
  Future<String?> updateRuleSet(String id) async {
    String? error;
    try {
      await Core.instance.call('updateRuleSet', {'id': id});
    } catch (e) {
      error = Core.message(e);
    }
    await refreshRouting();
    return error;
  }

  /// A file the user picks, as a path the core can read; null when none was.
  Future<String?> pickFile() => _pick(Shell.instance.pickFile);

  /// Where a connection's rule lives. Null when it's in no service.
  Future<({String group, String service})?> ruleHome(String ruleType, String payload) async {
    try {
      final out = await Core.instance.call('ruleHome', {'kind': ruleType, 'text': payload});
      if (out is Map && out['group'] != null) return (group: out['group'] as String, service: out['service'] as String? ?? '');
    } catch (_) {
      // no link then; the rule's words are still on the row
    }
    return null;
  }

  /// Opens a service in 路由组, from any tab.
  void showService(String group, String service) {
    selectTab(3);
    openGroupPage?.call(group, service: service);
  }

  /// Opens 路由组 from any tab.
  void showRoutes() {
    selectTab(3);
    openRoutesPage?.call();
  }

  /// Opens a route group's services and rules, from any tab; `service`
  /// brings one of them into view, or [groupSites] its test sites.
  void showGroup(String id, {String? service}) {
    selectTab(3);
    openGroupPage?.call(id, service: service);
  }

  void setOnDemand(bool want) {
    Shell.instance.setPref('vpnOnDemand', want ? '1' : '0');
    set(() => vpnOnDemand = want);
  }

  /// The activity hides its card as soon as the preference is set.
  void setHideFromRecents(bool want) {
    Shell.instance.setPref('hideFromRecents', want ? '1' : '0');
    set(() => hideFromRecents = want);
  }

  /// Asks again: the user may have changed it in the system's settings.
  Future<void> refreshKeepAlive() async {
    final s = await Shell.instance.keepAliveStatus();
    if (s != null) set(() => keepAlive = s);
  }

  void setRestoreOnBoot(bool want) {
    Shell.instance.setPref('restoreOnBoot', want ? '1' : '0');
    set(() => restoreOnBoot = want);
  }

  /// The packages 不走 bowel 的 App keeps out of the VPN, as saved: the running VPN
  /// has them from its next start, and then no rule sees their traffic.
  Set<String> get excludedApps => {for (final s in vpnExcluded.split(',')) if (s.isNotEmpty) s};

  /// The name of the route group a rule of the user's sends app `id` to, by
  /// the routing last read; null when there is none.
  String? appRuleGroup(String id) {
    for (final g in ((routing?['groups'] as List?) ?? const []).cast<Map>()) {
      for (final s in ((g['services'] as List?) ?? const []).cast<Map>()) {
        for (final r in ((s['rules'] as List?) ?? const []).cast<Map>()) {
          if (r['kind'] == 'app' && r['value'] == id) return g['name'] as String? ?? '';
        }
      }
    }
    return null;
  }

  void setExcluded(Set<String> ids) {
    final text = ids.join(',');
    Shell.instance.setPref('vpnExcluded', text);
    set(() => vpnExcluded = text);
  }

  /// Takes the user to whatever fixes the issue on 代理.
  void followAlert() {
    final action = alert?.action;
    if (action == null) return;
    if (action == 'providers') {
      selectTab(2);
    } else if (action == 'activity') {
      selectTab(1);
    } else if (action.startsWith('fix:')) {
      selectTab(3);
      openGroupPage?.call(action.substring(4));
    } else if (action.startsWith('site:')) {
      _openSite(action.substring(5));
    }
  }

  /// Opens a provider's website to renew; Android opens only https, so
  /// another link is copied for the user to paste into a browser.
  Future<void> _openSite(String url) async {
    try {
      await Shell.instance.openURL(url);
    } catch (_) {
      await Clipboard.setData(ClipboardData(text: url));
      _toast(tr('已复制官网地址', 'Website address copied'));
    }
  }

  void addRule(RouteCfg r) async {
    final i = openConn;
    final c = i != null && i < conns.length ? conns[i] : null;
    set(() => openConn = null);
    if (_live && c != null && !await _send('addRule', {'host': c.host, 'route': r.id})) return;
    _toast(tr('已添加规则，走 {0}', 'Rule added, via {0}', [r.name]));
  }

  Future<void> closeMany(List<Conn> list) => _send('closeConns', {'ids': [for (final c in list) c.id]});

  void closeConn(Conn c) {
    set(() => openConn = null);
    if (_live) _send('closeConn', {'id': c.id});
  }

  int _toastId = 0;

  /// `ms` 0 keeps it up until the next toast replaces it.
  void _toast(String text, {int ms = 1600}) {
    final id = ++_toastId;
    set(() => toast = text);
    if (ms > 0) {
      _later(ms, () {
        if (id == _toastId) set(() => toast = null);
      });
    }
  }

  /// Runs a core call, showing a failure instead of throwing.
  Future<bool> _send(String method, Map<String, Object?> args) async {
    try {
      await Core.instance.call(method, args);
      return true;
    } catch (e) {
      _toast(Core.message(e));
      return false;
    }
  }

  // ---- Providers ----

  Future<bool> addProvider(String input) async => await addLink(input) == null;

  /// Shows what a bowel://add-provider link asks to add, and adds it with
  /// addLink once confirmed (pages/providers.dart linkSheet); set by main.
  void Function(String url, String host)? onAddLink;

  /// Opens a Bowel's code (https://bowel.dev/s#…) the camera scanned, to send
  /// this configuration there once confirmed (pages/nearby.dart); set by main.
  void Function(String link)? onNearbyLink;

  /// The bowel:// link Android opened the app with, if any. Any web page can
  /// open one, so it is only shown here: nothing is added until confirmed.
  Future<void> takeLink() async {
    final raw = await Shell.instance.takeLink();
    if (raw == null || raw.isEmpty) return;
    if (Nearby.isLink(raw)) {
      onNearbyLink?.call(raw);
      return;
    }
    final out = await ask('parseLink', {'input': raw});
    if (out is! Map) return;
    final why = out['error'] as String?;
    if (why != null) {
      _toast(why, ms: 5000);
      return;
    }
    onAddLink?.call(out['url'] as String, out['host'] as String? ?? '');
  }

  /// addProvider, saying why not: null when it was added.
  Future<String?> addLink(String input) async {
    final text = input.trim();
    if (text.isEmpty) return tr('内容为空', 'The content is empty');
    if (addBusy) return tr('正在添加上一个链接，请稍等', 'Still adding the last link. Wait a moment.');
    if (!_live) {
      final why = tr('内核没有启动，暂时不能添加', 'The core isn\'t running, so this can\'t be added yet');
      _toast(why, ms: 5000);
      return why;
    }
    addBusy = true;
    _toast(tr('正在添加', 'Adding'), ms: 0);
    try {
      await Core.instance.call('addProvider', {'input': text});
      providerField.clear();
      _toast(tr('已添加', 'Added'));
      return null;
    } catch (e) {
      // The link stays in the field so it can be read and retried.
      final why = Core.message(e);
      _toast(why, ms: 6000);
      return why;
    } finally {
      addBusy = false;
    }
  }

  /// Adds a link another device sent (the receive sheet), as a pasted one is
  /// added: into the add bar, or on the setup's first step into its field.
  /// Null when it was added, otherwise why not.
  Future<String?> receiveLink(String link) async {
    if (setup == 1) {
      set(() {
        setupField.text = link;
        setupLink = link;
      });
      await submitSetupLink();
      return setup == 1 ? setupError ?? tr('正在添加上一个链接，请稍等', 'Still adding the last link. Wait a moment.') : null;
    }
    providerField.text = link;
    return addLink(link);
  }

  void updateProvider(ProviderInfo p) async {
    if (!_live) return;
    _toast(tr('正在更新', 'Updating'), ms: 0);
    if (await _send('updateProvider', {'id': p.id})) _toast(tr('已更新', 'Updated'));
  }

  void updateAllProviders() async {
    _toast(tr('正在更新', 'Updating'), ms: 0);
    final failed = await ask('updateAll');
    if (failed == 0) {
      _toast(tr('已全部更新', 'All updated'));
    } else if (failed is int) {
      _toast(tr('{0} 个更新失败', '{0} failed to update', [failed]), ms: 4000);
    }
  }

  void deleteProvider(ProviderInfo p) {
    if (!_live) return;
    set(() => openProvider = null);
    _send('deleteProvider', {'id': p.id});
  }

  /// Removes node from its Provider. It stays out through the Provider's
  /// updates and comes back from the Provider's list of removed nodes, so
  /// this doesn't ask first.
  void hideNode(Node n) async {
    if (!_live) return;
    final picked = await ask('hideNode', {'node': _coreNames[n.name] ?? n.name});
    if (picked is! List) return;
    var msg = tr('已移除 {0}，订阅更新后也不会回来', 'Removed {0}; it stays removed when the subscription updates', [n.name]);
    if (picked.isNotEmpty) {
      msg += tr('。手动选了它的路由组：{0}', '. Route groups that picked it by hand: {0}', [picked.join(tr('、', ', '))]);
    }
    _toast(msg, ms: picked.isEmpty ? 2600 : 5000);
  }

  /// Brings back the node p's content calls name.
  void restoreNode(ProviderInfo p, String name) {
    if (_live) _send('restoreNode', {'id': p.id, 'name': name});
  }

  void setProviderEnabled(ProviderInfo p, bool on) {
    _send('setProviderEnabled', {'id': p.id, 'on': on});
  }

  /// Every how many minutes p updates by itself; 0 never.
  void setProviderAuto(ProviderInfo p, int minutes) {
    _send('setAutoUpdate', {'id': p.id, 'minutes': minutes});
  }

  /// Routes by p's own groups and rules, or by bowel's again for null.
  Future<bool> useRouting(ProviderInfo? p) async {
    final ok = await _send('useRouting', {'id': p?.id ?? ''});
    if (ok) {
      await refreshRouting();
      _toast(p == null ? tr('已改回 Bowel 路由', "Back on Bowel's routing") : tr('正在按它的路由分流', 'Routing by this config'));
    }
    return ok;
  }

  /// Points a group of the config in use, one the user chooses in, at member.
  Future<bool> selectMember(String group, String member) async {
    final ok = await _send('selectMember', {'name': group, 'node': member});
    if (ok) await refreshRouting();
    return ok;
  }

  /// Makes a composite node of chain, or with id changes that one; link is
  /// its landing when chain takes none from a provider ('' keeps the link a
  /// changed one has). Null when it's done, otherwise why not.
  Future<String?> saveComposite(Map<String, String> chain, String link, {String? id}) async {
    if (!_live) return tr('内核没有启动，暂时不能添加', 'The core isn\'t running, so this can\'t be added yet');
    try {
      if (id == null) {
        await Core.instance.call('addComposite', {'chain': chain, 'input': link});
        _toast(tr('已添加', 'Added'));
      } else {
        await Core.instance.call('editComposite', {'id': id, 'chain': chain, 'input': link});
        _toast(tr('已保存', 'Saved'));
      }
      return null;
    } catch (e) {
      return Core.message(e);
    }
  }

  Future<bool> renameProvider(ProviderInfo p, String name) => _send('renameProvider', {'id': p.id, 'name': name});

  /// Gives p the place of the provider at `to`, the ones between shifting by
  /// one, as on the desktop: their order is that of the nodes everywhere. The
  /// list changes at once, and comes back as it was if the core refuses.
  Future<void> moveProvider(ProviderInfo p, int to) async {
    final from = providers.indexWhere((q) => identical(q, p) || q.id.isNotEmpty && q.id == p.id);
    if (from < 0 || to < 0 || to >= providers.length || from == to) return;
    final target = providers[to].id;
    final open = openProvider != null && openProvider! < providers.length ? openProvider : null;
    final old = providers;
    set(() {
      providers = [...old]..removeAt(from);
      providers.insert(to, old[from]);
      if (open != null) openProvider = providers.indexWhere((q) => identical(q, old[open]));
    });
    if (!_live) return;
    if (!await _send('moveProvider', {'id': p.id, 'to': target})) {
      final view = await ask('view');
      if (view is Map) set(() => _applyView(view));
    }
  }

  /// Adds the YAML file the user picks.
  Future<void> addFile() async {
    final path = await _pick(Shell.instance.pickFile);
    if (path == null) return;
    if (setup == 1) {
      set(() => setupBusy = true);
      final ok = await _send('addFile', {'path': path});
      set(() {
        setupBusy = false;
        if (ok) setup = 2;
      });
      return;
    }
    _toast(tr('正在添加', 'Adding'), ms: 0);
    if (await _send('addFile', {'path': path})) _toast(tr('已添加', 'Added'));
  }

  /// Adds what the QR code in a picture says.
  Future<void> addFromImage() async {
    final path = await _pick(Shell.instance.pickImage, image: true);
    if (path == null) return;
    final out = await ask('decodeQR', {'path': path});
    if (out is! Map) return;
    if (out['error'] != null) {
      _toast(out['error'] as String, ms: 4000);
      return;
    }
    await addProvider(out['text'] as String);
  }

  Future<void> addFromClipboard() async {
    final text = (await Clipboard.getData('text/plain'))?.text?.trim() ?? '';
    if (text.isEmpty) {
      _toast(tr('剪贴板是空的', 'The clipboard is empty'));
      return;
    }
    providerField.text = text;
    await addProvider(text);
  }

  /// A file, or with [image] a picture, the user picks; null, said, when
  /// none came back. A device with nothing that picks (Android TV answers
  /// with a stub that closes at once) says so and stops offering it.
  Future<String?> _pick(Future<String?> Function() pick, {bool image = false}) async {
    try {
      final path = await pick();
      if (path == null) _toast(image ? tr('没有选择图片', 'No picture was chosen') : tr('没有选择文件', 'No file was chosen'));
      return path;
    } on MissingPluginException {
      _toast(tr('这台设备暂时不能选择文件', 'This device can\'t choose files yet'));
      return null;
    } on PlatformException catch (e) {
      if (e.code != 'nopicker') {
        _toast(Core.message(e), ms: 4000);
        return null;
      }
      set(() => image ? Shell.instance.images = false : Shell.instance.files = false);
      _toast(image ? tr('这台设备没有可以选择图片的应用', 'No app on this device can choose pictures') : tr('这台设备没有可以选择文件的应用', 'No app on this device can choose files'), ms: 4000);
      return null;
    } catch (e) {
      _toast(Core.message(e), ms: 4000);
      return null;
    }
  }

  /// Reads a QR code and adds it the same way a pasted link is added.
  Future<void> scanLink() async {
    final String? code;
    try {
      code = await Shell.instance.scanQR();
    } on MissingPluginException {
      if (setup == 1) {
        set(() => setupError = tr('这台设备暂时不能扫码，请粘贴链接', 'This device can\'t scan yet. Paste the link instead.'));
      } else {
        _toast(tr('这台设备暂时不能扫码', 'This device can\'t scan yet'));
      }
      return;
    }
    if (code == null) return;
    if (setup == 1) {
      setupField.text = code;
      setupLink = code;
      await submitSetupLink();
    } else {
      providerField.text = code;
      await addProvider(code);
    }
  }

  Future<void> submitSetupLink() async {
    if (setupBusy) return;
    final text = setupLink.trim();
    if (text.isEmpty || !_live) {
      set(() {
        setupError = null;
        setup = 2;
      });
      return;
    }
    set(() {
      setupBusy = true;
      setupError = null;
    });
    try {
      await Core.instance.call('addProvider', {'input': text});
      set(() {
        setupBusy = false;
        setup = 2;
      });
    } catch (e) {
      set(() {
        setupBusy = false;
        setupError = Core.message(e);
      });
    }
  }

  // ---- Updates ----

  /// This copy's version, where the app looks for a newer one itself: on
  /// Android. '' elsewhere, as the store updates the app on iOS.
  String appVersion = '';

  /// The version as 设置 and 关于 print it. Only Android reports its own.
  String get versionText => appVersion.isEmpty ? '0.1.0' : appVersion;

  /// A newer release, and the link that gets it.
  ({String version, String url})? update;
  bool updateChecking = false;

  /// 去下载 was tapped and the link is being made sure of.
  bool updateOpening = false;

  /// When a check last got an answer.
  DateTime? updateCheckedAt;

  /// The check under way.
  Future<bool>? _updateCheck;

  /// The version whose notice on 代理 was closed. 设置 goes on offering it.
  String updateDismissed = '';

  bool get updateNotice => update != null && update!.version != updateDismissed;

  // As the desktop's updateFirstCheck, updateEvery and updateRetry. The first
  // waits for the core, so that the check can go out through its nodes.
  static const updateFirstCheck = Duration(seconds: 20), updateEvery = Duration(hours: 6), updateRetry = Duration(minutes: 30);

  /// How old an answer may be and still be the one 去下载 opens, and the one
  /// the app keeps showing when it comes back to the front. Releases can
  /// come hours apart, and a link found before the newer one goes on
  /// getting the older file (#371).
  static const updateFresh = Duration(minutes: 5), updateStale = Duration(hours: 1);
  Timer? _updateTimer;

  /// Looks for a newer version for as long as the app is open.
  void scheduleUpdateChecks([Duration wait = updateFirstCheck]) {
    _updateTimer?.cancel();
    if (!_live || appVersion.isEmpty) return;
    _updateTimer = Timer(wait, () async => scheduleUpdateChecks(await checkUpdate() ? updateEvery : updateRetry));
  }

  /// Asks whether a newer version is out; false if that could not be asked.
  /// Only a check the user asked for says how it went: offline is no news.
  /// A check asked for while one is under way waits for that one's answer.
  Future<bool> checkUpdate({bool manual = false}) => _updateCheck ??= _checkUpdate(manual).whenComplete(() => _updateCheck = null);

  Future<bool> _checkUpdate(bool manual) async {
    set(() => updateChecking = true);
    try {
      final out = await Core.instance.call('checkUpdate', {'version': appVersion});
      update = out is Map ? (version: out['version'] as String, url: out['url'] as String) : null;
      updateCheckedAt = DateTime.now();
      if (manual) _toast(update == null ? tr('已是最新版本 {0}', '{0} is the latest version', [appVersion]) : tr('新版本 {0}', 'Version {0}', [update!.version]));
      return true;
    } catch (e) {
      if (manual) _toast(tr('检查更新失败：{0}', 'Could not check for updates: {0}', [Core.message(e)]), ms: 4000);
      return false;
    } finally {
      set(() => updateChecking = false);
    }
  }

  /// Opens the newest version's file in the browser, which downloads it.
  /// What was found some time ago is asked again first, as a newer release
  /// may be out since; when that can't be asked, what was found is opened.
  Future<void> openUpdate() async {
    if (update == null || updateOpening) return;
    final checked = updateCheckedAt;
    if (checked == null || DateTime.now().difference(checked) > updateFresh) {
      set(() => updateOpening = true);
      try {
        if (await checkUpdate() && update == null) {
          _toast(tr('已是最新版本 {0}', '{0} is the latest version', [appVersion]));
          return;
        }
      } finally {
        set(() => updateOpening = false);
      }
    }
    final found = update;
    if (found != null) Shell.instance.openURL(found.url);
  }

  /// Back in front after a while: what was found may be out of date.
  void _updateOnResume() {
    final checked = updateCheckedAt;
    if (checked != null && DateTime.now().difference(checked) > updateStale) scheduleUpdateChecks(Duration.zero);
  }

  void dismissUpdate() {
    final found = update;
    if (found == null) return;
    Shell.instance.setPref('updateDismissed', found.version);
    set(() => updateDismissed = found.version);
  }

  @override
  void dispose() {
    _updateTimer?.cancel();
    _lifecycle?.dispose();
    super.dispose();
  }

  // ---- What is on screen ----

  /// The rows on screen and how many show each: a node's delay on a route,
  /// or with no node the route's other sites. The core keeps these tested
  /// while the app is in front.
  final _shown = <(String, String), int>{};
  bool _front = true, _telling = false;
  String _told = '';
  AppLifecycleListener? _lifecycle;

  void show((String, String) row) {
    _shown[row] = (_shown[row] ?? 0) + 1;
    _tellShown();
  }

  void unshow((String, String) row) {
    final left = (_shown[row] ?? 1) - 1;
    left > 0 ? _shown[row] = left : _shown.remove(row);
    _tellShown();
  }

  /// The route whose other sites are on screen; '' when none are.
  String get _shownSites => !_front ? '' : _shown.keys.where((r) => r.$1.isEmpty).map((r) => r.$2).firstOrNull ?? '';

  /// Tells the core what is on screen, once for all a frame brought and
  /// took away, and only when that differs from what it was last told.
  void _tellShown() {
    if (!_live || _telling) return;
    _telling = true;
    scheduleMicrotask(() {
      _telling = false;
      final args = {
        'nodes': [
          if (_front)
            for (final (node, route) in _shown.keys)
              if (node.isNotEmpty) {'node': _coreNames[node] ?? node, 'route': route},
        ],
        'sites': _shownSites,
      };
      if ('$args' == _told) return;
      _told = '$args';
      Core.instance.call('viewing', args).then((_) {}, onError: (_) {
        _told = ''; // not told, then: the next change says it all again
      });
    });
  }

  // ---- What the core pushes ----

  /// Connects to the native host and starts from its current state.
  Future<void> attachCore() async {
    final core = Core.instance;
    core.onEmit = (name, value) {
      switch (name) {
        case 'view':
          _applyView(value as Map);
          // a route's other sites come with its page's data, which is asked for
          if (_shownSites.isNotEmpty) refreshRouting();
        case 'tick':
          _applyTick(value as Map);
        case 'conns':
          _applyConns(value as List);
        case String n when n.startsWith('nearby'):
          Nearby.instance.event(n, value);
      }
    };
    await core.start();
    if (!core.live) return;
    _lifecycle = AppLifecycleListener(onStateChange: (state) {
      _front = state == AppLifecycleState.resumed;
      _tellShown();
      if (_front) {
        _updateOnResume();
        takeLink();
      }
    });
    _clearSamples();
    await core.call('conns', {'on': true});
    final view = await core.call('view');
    if (view is Map) {
      language = view['language'] as String? ?? 'zh';
      _syncTabTitles();
      _applyView(view);
    }
    scheduleUpdateChecks();
    takeLink();
  }

  void _clearSamples() {
    nodes = const [];
    conns = const [];
    logs = const [];
    providers = const [];
    topApps = const [];
    trafficStack = const [];
    stats = const Stats();
    userRules = 0;
    coreText = '';
    share = {for (final r in routes) r.id: 0.0};
    trafficRoutes = [for (final r in routes) r.id];
    on = false;
    openProvider = null;
  }

  void _applyView(Map v) {
    final vpn = v['vpn'] as String;
    final wasOn = on;
    final nowOn = vpn == 'on';

    mode = v['mode'] as String? ?? mode;
    final raised = v['issue'] as Map?;
    alert = raised == null ? null : Alert(raised['level'] as String? ?? 'warn', raised['text'] as String? ?? '', raised['detail'] as String?, raised['action'] as String?, raised['label'] as String?);
    userRules = v['userRules'] as int? ?? 0;
    appRules = v['appRules'] as bool? ?? false;
    lan = v['lan'] as int? ?? 0;
    imported = v['imported'] as Map?;
    final at = v['you'] as Map?;
    you = at == null ? null : Place((at['lat'] as num).toDouble(), (at['lon'] as num).toDouble(), at['city'] as String? ?? '');
    coreText = v['core'] as String? ?? '';
    _applyNodes(v['nodes'] as List? ?? const []);
    _applyProviders(v['providers'] as List? ?? const []);
    _applyRoutes(v['routes'] as List? ?? const []);
    final count = v['ruleCount'] as int? ?? 0;
    modes = [
      ('rule', tr('规则', 'Rules'), tr('按规则把流量分到不同路由。日常就用这个。', 'Splits traffic across routes by rules. The everyday choice.'), tr('{0} 条规则 · {1} 条路由', '{0} rules · {1} routes', [count, routes.length])),
      ('global', tr('全局', 'Global'), tr('所有流量都走节点，规则暂停。', 'All traffic goes through a node. Rules pause.'), tr('所有流量走节点', 'All traffic through a node')),
      ('direct', tr('直连', 'Direct'), tr('所有流量直接连接，不经过任何节点。', 'All traffic connects directly, through no node.'), tr('不经过任何节点', 'Through no node')),
    ];

    void status() {
      on = nowOn;
      // The VPN just came up: let the built-in Tailscale bring itself up too
      // (the bridge checks that it is on and AutoLogin is set), so 登录 is not
      // needed on the Tailscale page each time.
      if (nowOn && !wasOn) _send('tailnetKick', {});
      issue = vpn == 'error';
      issueText = issue ? v['vpnError'] as String? : null;
      if (vpn == 'connecting' || vpn == 'disconnecting') {
        pending = 'take';
      } else if (_vpn != vpn && pending == 'take') {
        pending = null;
      }
      // the opened hero stays: its big button is how you turn it back on
      if (wasOn && !nowOn && x != 'hero') {
        x = null;
        sub = null;
      }
      _vpn = vpn;
    }

    if (wasOn != nowOn) {
      _morph(status);
    } else {
      status();
      notifyListeners();
    }
    _refreshLogs();
  }

  /// A page name for a node whose own is taken. A pasted link's node already
  /// goes by its Provider's name, so naming the Provider again says nothing.
  String _distinctName(String name, String provider) {
    final out = name == provider ? name : '$name · $provider';
    if (!_coreNames.containsKey(out)) return out;
    var i = 2;
    while (_coreNames.containsKey('$out $i')) {
      i++;
    }
    return '$out $i';
  }

  void _applyNodes(List list) {
    _coreNames.clear();
    final names = <String, String>{}; // the core's name → the page's
    final out = <Node>[];
    for (final raw in list) {
      final n = raw as Map;
      final core = n['name'] as String;
      final providerName = n['providerName'] as String? ?? '';
      var name = n['display'] as String? ?? core;
      if (_coreNames.containsKey(name)) name = _distinctName(name, providerName);
      _coreNames[name] = core;
      names[core] = name;
      final where = n['where'] as Map? ?? const {};
      final bars = (n['h'] as List? ?? const []).cast<int>();
      out.add(Node(
        name,
        (where['country'] as String? ?? '').toLowerCase(),
        where['city'] as String? ?? '',
        n['source'] as String? ?? '未知',
        n['type'] as String? ?? '',
        providerName,
        n['tested'] == true ? n['delay'] as int? ?? 0 : -1,
        [...List.filled(10 - bars.length.clamp(0, 10), 2), ...bars],
        providerId: n['provider'] as String? ?? '',
        routes: (n['routes'] as Map?)?.cast<String, int>(),
        refused: {...(n['refused'] as List? ?? const []).cast<String>()},
        lat: _placed(where) ? (where['lat'] as num?)?.toDouble() : null,
        lon: _placed(where) ? (where['lon'] as num?)?.toDouble() : null,
        ip: n['ip'] as String? ?? '',
        asn: n['asn'] as int? ?? 0,
        org: n['org'] as String? ?? '',
      ));
    }
    nodes = out;
    _nodeNames = names;
  }

  Map<String, String> _nodeNames = const {};

  /// A node's name in these pages, from its name in the core.
  String shownNode(String core) => _nodeNames[core] ?? core;

  void _applyProviders(List list) {
    final open = openProvider;
    final openId = open != null && open < providers.length ? providers[open].id : null;
    providers = [
      for (final raw in list) _providerOf(raw as Map),
    ];
    // The open one stays open where it went: providers move.
    final at = openId == null || openId.isEmpty ? -1 : providers.indexWhere((p) => p.id == openId);
    if (at >= 0) {
      openProvider = at;
    } else if (open != null && open >= providers.length) {
      openProvider = null;
    }
  }

  ProviderInfo _providerOf(Map p) {
    final name = p['name'] as String;
    final kind = switch (p['kind']) { 'subscription' => tr('订阅', 'Subscription'), 'link' => tr('节点链接', 'Node link'), 'composite' => tr('复合节点', 'Composite node'), _ => tr('文件', 'File') };
    final count = p['nodes'] as int? ?? 0;
    final used = p['used'] as int? ?? 0, total = p['total'] as int? ?? 0, expire = p['expire'] as int? ?? 0;
    final enabled = p['enabled'] as bool? ?? true;
    final warnKind = switch (p['warnKind']) {
      'expired' => tr('已过期', 'Expired'),
      'spent' => tr('流量用完了', 'Out of data'),
      'quota' => tr('流量快用完了', 'Almost out of data'),
      'expire' => tr('快到期了', 'Expires soon'),
      _ => null,
    };
    final own = nodes.where((n) => n.providerId == p['id']);
    return ProviderInfo(
      id: p['id'] as String,
      name: name,
      kind: kind,
      long: count > 20 && enabled,
      nodes: count,
      used: total > 0 ? (used * 100 / total).round().clamp(0, 100) : null,
      usage: total > 0 ? tr('已用 {0} / {1}', '{0} of {1} used', [sizeText(used), sizeText(total)]) : null,
      expires: expire > 0 ? tr('{0} 到期', 'Expires {0}', [DateTime.fromMillisecondsSinceEpoch(expire * 1000).toString().substring(0, 10)]) : null,
      updated: updatedText(p['updated'] as int? ?? 0),
      tones: [for (final n in own) latTone(n.delay)],
      warn: (p['error'] as String?) ?? warnKind,
      enabled: enabled,
      autoUpdate: p['autoUpdateMinutes'] as int? ?? (p['autoUpdate'] as int? ?? 0) * 60,
      source: p['source'] as String? ?? '',
      usedBy: (p['usedBy'] as List? ?? const []).cast<String>(),
      hidden: (p['hidden'] as List? ?? const []).cast<String>(),
      subscription: p['kind'] == 'subscription',
      shareable: p['kind'] == 'subscription' || p['kind'] == 'link',
      routing: p['routing'] is Map ? ProviderRouting.from(p['routing'] as Map) : null,
      chain: p['chain'] is Map ? ProviderChain.from(p['chain'] as Map) : null,
    );
  }

  /// How long ago something was fetched: 2 小时前更新.
  String updatedText(int ms) {
    if (ms <= 0) return '';
    final ago = DateTime.now().difference(DateTime.fromMillisecondsSinceEpoch(ms));
    if (ago.inMinutes < 1) return tr('刚刚更新', 'Updated just now');
    if (ago.inHours < 1) return tr('{0} 分钟前更新', 'Updated {0} min ago', [ago.inMinutes]);
    if (ago.inDays < 1) return tr('{0} 小时前更新', 'Updated {0} h ago', [ago.inHours]);
    return ago.inDays == 1 ? tr('昨天更新', 'Updated yesterday') : tr('{0} 天前更新', 'Updated {0} days ago', [ago.inDays]);
  }

  void _applyRoutes(List list) {
    if (list.isEmpty) return;
    final rules = <String, String>{};
    final next = <RouteCfg>[];
    RouteCfg? blocked;
    for (final raw in list) {
      final v = raw as Map;
      final id = v['id'] as String;
      final detail = v['detail'] as String? ?? '';
      final count = v['rules'] as int? ?? 0;
      final ruleWord = tr('{0} 条规则', count == 1 ? '{0} rule' : '{0} rules', [count]);
      rules[id] = count > 0 ? (detail.isEmpty ? ruleWord : '$ruleWord · $detail') : detail;
      final known = routes.where((r) => r.id == id);
      final isDirect = v['direct'] as bool? ?? false;
      final r = known.isNotEmpty ? known.first : RouteCfg(id, v['name'] as String? ?? id, isDirect ? null : tr('未连接', 'Not connected'), auto: true);
      r.name = v['name'] as String? ?? r.name;
      final policy = v['policy'] as String? ?? '';
      r.policy = policy.isEmpty ? 'auto' : policy;
      r.broken = v['broken'] as String?;
      r.locked = v['locked'] == true;
      if (v['reject'] == true) {
        blocked = r;
        continue;
      }
      next.add(r);
      r.direct = isDirect;
      if (r.direct) continue;
      final core = v['node'] as String? ?? '';
      if (core.isNotEmpty) {
        r.node = _nodeNames[core] ?? core;
        r.auto = v['auto'] as bool? ?? r.auto;
      } else if (r.locked && r.broken != null) {
        // A locked group with no node that works refuses while the VPN is
        // on: the node it was on last is not where its traffic goes.
        r.node = on ? tr('没有可用节点，正在拦下', 'No usable node, refusing') : tr('未连接', 'Not connected');
      } else if (!_seenView || r.node == null) { // or back from going direct
        r.node = tr('未连接', 'Not connected');
        r.auto = true;
      }
    }
    final same = next.length == routes.length && next.indexed.every((e) => routes[e.$1].id == e.$2.id);
    routes = next;
    reject = blocked;
    if (!same) {
      trafficStack = const [];
      trafficRoutes = [for (final r in routes) r.id];
      if (sub != null && !routes.any((r) => r.id == sub)) sub = null;
    }
    share = {for (final r in routes) r.id: share[r.id] ?? 0};
    rulesOf = {for (final r in [...routes, ?blocked]) r.id: rules[r.id] ?? ''};
    _seenView = true;
  }

  void _applyTick(Map t) {
    final byRoute = (t['byRoute'] as Map? ?? const {}).cast<String, Object?>();
    final rates = [for (final r in routes) (byRoute[r.id] as int?) ?? 0];
    final total = rates.fold(0, (a, b) => a + b);
    if (total > 0) {
      share = {for (final (i, r) in routes.indexed) r.id: rates[i] / total};
    }
    trafficStack = [
      ...trafficStack.skip(trafficStack.length >= 46 ? 1 : 0),
      [for (final b in rates) b.toDouble()],
    ];
    final ranges = t['ranges'] as Map?;
    if (ranges != null) {
      weekBytes = (ranges['week'] as Map).cast<String, int>();
      monthBytes = (ranges['month'] as Map).cast<String, int>();
    }
    final today = t['today'] as Map?;
    if (today != null) todayShare = {for (final e in today.entries) e.key as String: (e.value as num).toDouble()};
    stats = Stats(
      down: t['down'] as int? ?? 0,
      up: t['up'] as int? ?? 0,
      today: (t['todayDown'] as int? ?? 0) + (t['todayUp'] as int? ?? 0),
      month: t['monthDown'] as int? ?? 0,
      active: t['active'] as int? ?? 0,
    );
    notifyListeners();
  }

  void _applyConns(List list) {
    if (openConn != null || paused) return; // an open row doesn't move under the finger
    conns = [for (final raw in list) _connOf(raw as Map)];
    final byRate = conns.where((c) => c.status == 'active').toList();
    final rates = {for (final raw in list) (raw as Map)['id'] as String: (raw['downRate'] as int? ?? 0) + (raw['upRate'] as int? ?? 0)};
    byRate.sort((a, b) => rates[b.id]!.compareTo(rates[a.id]!));
    topApps = [for (final c in byRate.take(5)) (_site(c.host), c.host, c.route, c.rate)];
  }

  String _site(String host) {
    final parts = host.split('.');
    return parts.length > 1 ? parts.sublist(parts.length - 2).join('.') : host;
  }

  Conn _connOf(Map c) {
    final routeId = c['route'] as String? ?? '';
    final known = ruleTargets.where((r) => r.id == routeId);
    final status = c['status'] as String? ?? 'closed';
    final down = c['downRate'] as int? ?? 0, up = c['upRate'] as int? ?? 0;
    final start = c['start'] as int? ?? 0, end = c['end'] as int? ?? 0;
    final host = c['host'] as String? ?? '';
    final span = Duration(milliseconds: (end > 0 ? end : DateTime.now().millisecondsSinceEpoch) - start);
    final node = c['node'] as String? ?? '';
    return Conn(
      id: c['id'] as String? ?? '',
      host: host,
      app: _site(host),
      route: known.isEmpty ? 'direct' : routeId,
      routeName: known.isEmpty ? tr('直连', 'Direct') : known.first.name,
      node: node == 'DIRECT' ? '' : node,
      rate: switch (status) { 'failed' => tr('失败', 'Failed'), 'closed' => tr('已关闭', 'Closed'), 'blocked' => tr('已拦截', 'Blocked'), _ => '${sizeText(down + up)}/s' },
      dur: status == 'failed' || status == 'blocked' ? '' : '${span.inMinutes}:${(span.inSeconds % 60).toString().padLeft(2, '0')}',
      status: status,
      rule: c['rule'] as String? ?? '',
      ruleType: c['ruleType'] as String? ?? '',
      payload: c['payload'] as String? ?? '',
      ip: c['ip'] as String? ?? '',
      net: c['net'] as String? ?? '',
      port: c['port'] as int? ?? 0,
      total: status == 'blocked' ? '—' : '↓ ${sizeText(c['down'] as int? ?? 0)} · ↑ ${sizeText(c['up'] as int? ?? 0)}',
      err: c['err'] as String?,
      speed: down + up,
      bytes: (c['down'] as int? ?? 0) + (c['up'] as int? ?? 0),
    );
  }

  Future<void> _refreshLogs() async {
    if (paused) return;
    try {
      final list = await Core.instance.call('logs');
      if (list is! List) return;
      logs = [
        for (final raw in list)
          (() {
            final m = raw as Map;
            final t = DateTime.fromMillisecondsSinceEpoch(m['time'] as int);
            final stamp = '${t.minute.toString().padLeft(2, '0')}:${t.second.toString().padLeft(2, '0')}';
            return (stamp, m['level'] as String, m['text'] as String);
          })(),
      ];
    } catch (_) {
      // the log list simply stays as it was
    }
  }

  /// A skin brings its own theme color, as it does on the desktop.
  void setSkin(String id) {
    Shell.instance.setPref('skin', id);
    Shell.instance.setPref('accent', '');
    set(() {
      skin = id;
      accent = '';
    });
  }

  void setAppearance(String v) {
    Shell.instance.setPref('appearance', v);
    set(() => appearance = v);
  }

  void setAccent(String v) {
    Shell.instance.setPref('accent', v);
    set(() => accent = v);
  }

  void setSkinStill(bool v) {
    Shell.instance.setPref('skinStill', v ? '1' : '0');
    set(() => skinStill = v);
  }

  void setTwisted(bool v) {
    Shell.instance.setPref('borders', v ? 'twisted' : 'straight');
    set(() => twisted = v);
  }

  /// Whether to draw in dark, given what the system is set to.
  bool wantsDark(Brightness system) => appearance == 'system' ? system == Brightness.dark : appearance == 'dark';

  void finishSetup({required bool take}) {
    Shell.instance.setPref('setupDone', '1');
    if (_live) {
      set(() => setup = 0);
      if (take) _setVPN(true);
      return;
    }
    set(() {
      setup = 0;
      on = take;
    });
  }
}
