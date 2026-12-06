import 'dart:io' show Platform;

import 'package:flutter/widgets.dart';

import '../app/i18n.dart';
import '../app/shell.dart';
import '../app/state.dart';
import '../ui/atoms.dart';
import '../ui/focus.dart';
import '../ui/skin.dart';
import '../skin/registry.dart';
import 'frame.dart';
import 'keep_alive.dart';
import 'lan.dart';
import 'nearby.dart';
import 'options.dart';
import 'receive.dart';
import 'routing.dart';
import 'rows.dart';
import 'sheet.dart';
import 'skins.dart';
import 'tailnet.dart';
import 'webdav.dart';

/// 设置, with its own stack of pages: swiping back stays in this tab, and the
/// system tab bar stays over them.
class SettingsPage extends StatefulWidget {
  const SettingsPage({super.key, required this.app});

  final AppState app;

  @override
  State<SettingsPage> createState() => _SettingsPageState();
}

class _SettingsPageState extends State<SettingsPage> {
  @override
  void initState() {
    super.initState();
    final app = widget.app;
    app.openGroupPage = (id, {service}) {
      final nav = app.settingsNav.currentState;
      if (nav == null) return;
      nav.popUntil((r) => r.isFirst);
      nav.push(routeOf(RoutesPage(app: app)));
      // a config's own groups are all on 路由组; bowel's group page edits what is paused
      if (app.imported == null) nav.push(routeOf(GroupPage(app: app, id: id, service: service)));
    };
    app.openRoutesPage = () {
      final nav = app.settingsNav.currentState;
      if (nav == null) return;
      nav.popUntil((r) => r.isFirst);
      nav.push(routeOf(RoutesPage(app: app)));
    };
  }

  @override
  Widget build(BuildContext context) {
    // A focused row stands out past the page's sides; a page sliding in
    // shows no further out than that.
    return ClipRect(
      clipper: const SideRoomClip(),
      child: Navigator(
        key: widget.app.settingsNav,
        clipBehavior: Clip.none,
        onGenerateRoute: (_) => routeOf(_SettingsHome(app: widget.app)),
      ),
    );
  }
}

class _SettingsHome extends StatefulWidget {
  const _SettingsHome({required this.app});
  final AppState app;

  @override
  State<_SettingsHome> createState() => _SettingsHomeState();
}

class _SettingsHomeState extends State<_SettingsHome> {
  Widget _skins(BuildContext context, Look l) {
    final dark = widget.app.wantsDark(MediaQuery.platformBrightnessOf(context));
    final ids = SkinRegistry.instance.ids;
    return Padding(
      padding: const EdgeInsets.only(top: 10, bottom: 6),
      child: LayoutBuilder(builder: (context, c) {
        final w = (c.maxWidth - 16) / 3;
        return Wrap(spacing: 8, runSpacing: 8, children: [
          for (final id in ids) SizedBox(width: w, child: _skin(l, id, Look.of(id, dark))),
        ]);
      }),
    );
  }

  Widget _appearance(Look l) {
    final app = widget.app;
    final k = SkinRegistry.instance.of(app.skin);
    if (!k.hasLight || !k.hasDark) {
      return navRow(l, tr('颜色模式', 'Color mode'), !k.hasLight ? tr('这款皮肤只有深色', 'This skin is dark only') : tr('这款皮肤只有浅色', 'This skin is light only'));
    }
    final names = {'system': tr('跟随系统', 'System'), 'light': tr('浅色', 'Light'), 'dark': tr('深色', 'Dark')};
    return navRow(l, tr('颜色模式', 'Color mode'), names[app.appearance]!, onTap: () => pickSheet<String>(app, tr('颜色模式', 'Color mode'), [for (final e in names.entries) PickOption(e.key, e.value)], app.setAppearance, value: app.appearance));
  }

  Widget _accents(Look l) {
    final app = widget.app;
    final own = skinAccent(app.skin, true);
    final names = [tr('青柠', 'Lime'), tr('靛蓝', 'Indigo'), tr('珊瑚', 'Coral'), tr('青绿', 'Teal'), tr('桃红', 'Pink'), tr('墨色', 'Ink')];
    bool isOn(String hex) => app.accent.isEmpty ? accentColor(hex, true) == own || _hexOf(hex) == own : app.accent.toLowerCase() == hex.toLowerCase();
    final preset = accentPresets.any((p) => isOn(p.$1));
    Widget dot(String label, Color fill, bool on, VoidCallback tap, {Widget? child}) => Tap(
          onTap: tap,
          label: label,
          child: SizedBox(
            width: 44,
            height: 44,
            child: Center(
              child: Container(
                width: 32,
                height: 32,
                padding: const EdgeInsets.all(3),
                decoration: BoxDecoration(shape: BoxShape.circle, border: Border.all(color: on ? l.ink : const Color(0x00000000), width: 1.5)),
                child: Container(alignment: Alignment.center, decoration: BoxDecoration(shape: BoxShape.circle, color: fill, border: Border.all(color: l.hair)), child: child),
              ),
            ),
          ),
        );
    return Padding(
      padding: const EdgeInsets.only(top: 10, bottom: 2),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Text(tr('主题色', 'Theme color'), style: l.text(15, lh: 21)),
        const SizedBox(height: 2),
        Row(mainAxisAlignment: MainAxisAlignment.spaceBetween, children: [
          for (final (i, p) in accentPresets.indexed) dot(names[i], p.$1 == 'ink' ? l.ink : accentColor(p.$1, l.isDark)!, isOn(p.$1), () => app.setAccent(p.$1)),
          dot(tr('自定义', 'Custom'), preset ? l.paper2 : (accentColor(app.accent, l.isDark) ?? l.paper2), !preset, () {
            inputSheet(app, tr('主题色', 'Theme color'), (v) {
              var hex = v.trim().toUpperCase();
              if (hex.isNotEmpty && !hex.startsWith('#')) hex = '#$hex';
              if (!validAccent(hex)) {
                app.say(tr('主题色要写成 #RRGGBB', 'The theme color must be #RRGGBB'));
                return;
              }
              app.setAccent(hex);
            }, hint: '#RRGGBB', initial: app.accent == 'ink' ? '' : app.accent);
          }, child: preset ? Text('#', style: l.text(13, weight: 700, color: l.ink2, lh: 16)) : null),
        ]),
      ]),
    );
  }

  Color? _hexOf(String hex) => hex == 'ink' ? null : Color(0xFF000000 | int.parse(hex.substring(1), radix: 16));

  Widget _skin(Look l, String id, Look p) {
    final on = widget.app.skin == id;
    return Tap(
      onTap: () => widget.app.setSkin(id),
      label: skinName(id),
      child: Container(
        constraints: const BoxConstraints(minHeight: 66),
        padding: const EdgeInsets.all(9),
        decoration: BoxDecoration(
          color: p.paper,
          borderRadius: BorderRadius.circular(10),
          border: Border.all(color: on ? l.ink : l.hair, width: on ? 2 : 1),
        ),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Row(children: [
            for (final c in [p.accent, p.route('default'), p.route('media')]) ...[Square(c, size: 11), const SizedBox(width: 3)],
          ]),
          const SizedBox(height: 7),
          Text(skinName(id), style: p.text(13, weight: 600, display: true, lh: 18)),
        ]),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final app = widget.app;
    return ListenableBuilder(
      listenable: app,
      builder: (context, _) {
        final l = Skin.of(context);
        final android = Platform.isAndroid;
        final out = app.vpnExcluded.split(',').where((s) => s.isNotEmpty).length;
        return ColoredBox(
          color: l.paper,
          child: ListPage(
            title: tr('设置', 'Settings'),
            marginTop: 0,
            list: (bottom) => ListView(padding: EdgeInsets.only(bottom: bottom), clipBehavior: Clip.none, children: [
              // A TV's remote is slow to type with: a phone's browser does that.
              if (Shell.instance.tv)
                section(l, tr('手机', 'Phone'), top: 8, [
                  navRow(l, tr('在手机上设置', 'Set up from a phone'), '', sub: tr('用手机浏览器添加 Provider、规则，改 Tailscale 和内核选项', "Add Providers and rules, and change Tailscale and core options, in a phone's browser"), onTap: () => phoneSettingsSheet(app)),
                ]),
              section(l, tr('接管', 'Connection'), top: 8, [
                toggleRow(l, 'VPN', app.on, app.toggleTake, sub: app.on ? tr('生效中', 'Active') : tr('已关闭', 'Off')),
                if (android) ...[
                  navRow(l, tr('不走 Bowel 的 App', 'Apps that skip Bowel'), out == 0 ? tr('无', 'None') : tr('{0} 个', '{0}', [out]), sub: tr('排除列表：这些 App 直接联网，不经过 VPN', 'Exclusion list: these apps connect directly, outside the VPN'), onTap: () => pushPage(context, AppsPage(app: app))),
                  navRow(l, tr('后台保活', 'Keep running in background'), app.keepAlive?.batteryExempt == false ? tr('需要设置', 'Needs setup') : '', sub: tr('电池优化、自启动、始终开启 VPN', 'Battery optimization, autostart, always-on VPN'), onTap: () => pushPage(context, KeepAlivePage(app: app))),
                  navRow(l, 'Tailscale', '', sub: tr('不用官方 App 访问 tailnet', 'Reach your tailnet without the Tailscale app'), onTap: () => pushPage(context, TailnetPage(app: app))),
                  navRow(l, tr('局域网', 'LAN'), app.lan > 0 ? tr('已开启', 'On') : '', sub: tr('让同一网络里的电脑把手机当代理用', 'Lets computers on the same network use the phone as their proxy'), onTap: () => pushPage(context, LanPage(app: app))),
                ] else
                  toggleRow(l, tr('断线后自动接管', 'Reconnect automatically'), app.vpnOnDemand, () => app.setOnDemand(!app.vpnOnDemand), sub: tr('网络恢复或切换后自动重连，下次开启 VPN 时生效', 'Reconnects when the network returns or changes. Applies the next time VPN turns on.')),
              ]),
              section(l, tr('外观', 'Appearance'), [
                _skins(context, l),
                navRow(l, tr('皮肤库', 'Skin gallery'), tr('{0} 款', '{0}', [SkinRegistry.instance.ids.length]), sub: tr('下载、更新和删除皮肤', 'Download, update and delete skins'), onTap: () => pushPage(context, SkinGalleryPage(app: app))),
                _appearance(l),
                navRow(l, tr('边框', 'Borders'), app.twisted ? tr('弯曲', 'Twisted') : tr('笔直', 'Straight'), onTap: () => pickSheet<bool>(app, tr('边框', 'Borders'), [PickOption(false, tr('笔直', 'Straight')), PickOption(true, tr('弯曲', 'Twisted'))], app.setTwisted, value: app.twisted)),
                _accents(l),
                // only for a skin with something that moves
                if (SkinRegistry.instance.of(app.skin).moves)
                  toggleRow(l, tr('皮肤动效', 'Skin motion'), !app.skinStill, () => app.setSkinStill(!app.skinStill), sub: tr('飘雪、闪烁的彩灯这类会动的装饰；关掉后静止不动，不再占用 CPU', 'Decorations that move, as falling snow and twinkling lights; off, they hold still and use no CPU')),
              ]),
              section(l, tr('路由与规则', 'Routes and rules'), [
                navRow(l, tr('路由组', 'Route groups'), tr('{0} 个', '{0}', [app.ruleTargets.length]), onTap: () => pushPage(context, RoutesPage(app: app))),
                navRow(l, tr('我的规则', 'My rules'), app.imported != null ? tr('已暂停', 'Paused') : tr('{0} 条', '{0}', [app.userRules]), sub: app.appRules ? tr('让某个域名、关键词、IP 段或 App 走指定路由', 'Send a domain, keyword, IP range or app through a chosen route') : tr('让某个域名、关键词或 IP 段走指定路由', 'Send a domain, keyword or IP range through a chosen route'), onTap: () => pushPage(context, MyRulesPage(app: app))),
              ]),
              section(l, tr('备份与恢复', 'Backup and restore'), [
                navRow(l, tr('附近的 Bowel', 'Nearby Bowel'), '', sub: Shell.instance.tv ? tr('手机扫码把配置发到这台电视，或把这台的发给别人', "A phone scans to send its configuration here, or send this one's") : tr('把配置发给同一网络里的 Bowel', 'Send the configuration to a Bowel on the same network'), onTap: () => pushPage(context, NearbyPage(app: app))),
                navRow(l, tr('备份与恢复', 'Backup and restore'), '', onTap: () => pushPage(context, WebdavPage(app: app))),
              ]),
              section(l, tr('通用', 'General'), [
                navRow(l, tr('语言', 'Language'), languageNames[language]!, onTap: () => pickSheet<String>(app, tr('语言', 'Language'), [for (final c in languages) PickOption(c, languageNames[c]!)], app.setLanguage, value: language)),
                navRow(l, tr('内核选项', 'Core options'), app.coreText, onTap: () => pushPage(context, OptionsPage(app: app))),
                if (app.update != null) navRow(l, tr('新版本 {0}', 'Version {0}', [app.update!.version]), app.updateOpening ? tr('正在检查…', 'Checking…') : tr('去下载', 'Download'), dot: l.accent, onTap: app.openUpdate),
                if (app.appVersion.isNotEmpty) navRow(l, tr('检查更新', 'Check for updates'), app.updateChecking ? tr('正在检查…', 'Checking…') : '', onTap: () => app.checkUpdate(manual: true)),
                navRow(l, tr('关于与开源许可', 'About and licenses'), app.versionText, onTap: () => pushPage(context, AboutPage(app: app))),
              ]),
              const SizedBox(height: 18),
            ]),
          ),
        );
      },
    );
  }
}
