import 'dart:async';
import 'dart:io';

import 'package:flutter/material.dart' show Icons;
import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';

import '../app/i18n.dart';
import '../app/state.dart';
import '../ui/atoms.dart';
import '../ui/focus.dart';
import '../ui/skin.dart';
import 'frame.dart';
import 'rows.dart';
import 'sheet.dart';

/// 局域网, on Android: the phone's proxy shared with the computers on its
/// Wi-Fi or hotspot, which set it by hand. A hotspot's traffic doesn't pass
/// through the VPN, so this is how a laptop on it goes by bowel.
class LanPage extends StatefulWidget {
  const LanPage({super.key, required this.app});
  final AppState app;

  @override
  State<LanPage> createState() => _LanPageState();
}

/// An address of the phone that a computer can reach, and the network it is on.
class LanAddr {
  const LanAddr(this.kind, this.ip);

  /// wifi, hotspot, usb, bluetooth or ethernet.
  final String kind;
  final String ip;

  String get label => switch (kind) {
        'hotspot' => tr('热点', 'Hotspot'),
        'usb' => tr('USB 共享', 'USB tethering'),
        'bluetooth' => tr('蓝牙共享', 'Bluetooth tethering'),
        'ethernet' => tr('有线', 'Ethernet'),
        _ => 'Wi-Fi',
      };
}

/// What network an interface of the phone is on, by its name; null for
/// those no computer reaches the phone by: the mobile network, the VPN's
/// own, loopback.
String? lanKind(String name, String ip) {
  final n = name.toLowerCase();
  if (RegExp(r'^(ap|swlan|softap|wigig)\d*').hasMatch(n) || RegExp(r'^wlan[1-9]').hasMatch(n)) return 'hotspot';
  if (n.startsWith('wlan')) return ip.startsWith('192.168.43.') ? 'hotspot' : 'wifi';
  if (n.startsWith('rndis') || n.startsWith('usb') || n.startsWith('ncm')) return 'usb';
  if (n.startsWith('bt-pan') || n.startsWith('bnep')) return 'bluetooth';
  if (n.startsWith('eth')) return 'ethernet';
  return null;
}

/// Whether ip is in a network a LAN has: 10/8, 172.16/12, 192.168/16.
bool lanPrivate(String ip) {
  final p = ip.split('.').map(int.tryParse).toList();
  if (p.length != 4 || p.contains(null)) return false;
  return p[0] == 10 || p[0] == 172 && p[1]! >= 16 && p[1]! < 32 || p[0] == 192 && p[1] == 168;
}

/// The phone's addresses a computer can use, the hotspot's first: a laptop
/// on it is what this is mostly for.
Future<List<LanAddr>> lanAddrs() async {
  final out = <LanAddr>[];
  try {
    for (final i in await NetworkInterface.list(type: InternetAddressType.IPv4)) {
      for (final a in i.addresses) {
        final kind = lanKind(i.name, a.address);
        if (kind != null && lanPrivate(a.address)) out.add(LanAddr(kind, a.address));
      }
    }
  } catch (_) {
    // Nothing to list: the page says there is no network.
  }
  out.sort((a, b) => (a.kind == 'hotspot' ? 0 : 1).compareTo(b.kind == 'hotspot' ? 0 : 1));
  return out;
}

/// The login shown and edited on this page: the first entry of Authentication.
({String user, String pass}) lanLogin(List<String> auth) {
  if (auth.isEmpty) return (user: '', pass: '');
  final login = auth.first;
  final i = login.indexOf(':');
  return i < 0 ? (user: login, pass: '') : (user: login.substring(0, i), pass: login.substring(i + 1));
}

class _LanPageState extends State<LanPage> {
  Map? _s; // settings
  List<LanAddr> _addrs = const [];
  Timer? _poll;

  AppState get app => widget.app;
  bool get _on => _s?['allowLan'] == true;
  int get _port => _s?['mixedPort'] as int? ?? 7899;
  List<String> get _auth => [for (final a in (_s?['authentication'] as List?) ?? const []) '$a'];
  List<String> get _allowed => [for (final a in (_s?['lanAllowedIps'] as List?) ?? const []) '$a'];

  @override
  void initState() {
    super.initState();
    _load();
    // A hotspot or Wi-Fi comes and goes while the page is open.
    _poll = Timer.periodic(const Duration(seconds: 3), (_) => _loadAddrs());
  }

  @override
  void dispose() {
    _poll?.cancel();
    super.dispose();
  }

  Future<void> _loadSettings() async {
    if (!mounted) return;
    final s = await app.ask('settings');
    if (s is Map && mounted) setState(() => _s = s);
  }

  Future<void> _load() async {
    await _loadSettings();
    await _loadAddrs();
  }

  Future<void> _loadAddrs() async {
    final a = await lanAddrs();
    if (mounted) setState(() => _addrs = a);
  }

  Future<void> _set(Map<String, Object?> patch) async {
    await app.send('setSettings', {'patch': patch});
    await _loadSettings();
  }

  Future<void> _copy(String text) async {
    await Clipboard.setData(ClipboardData(text: text));
    app.say(tr('已复制', 'Copied'));
  }

  void _editLogin(String user, String pass) {
    app.showSheet((_) => _LanLoginSheet(app: app, user: user, pass: pass, onSaved: _loadSettings));
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: app,
      builder: (context, _) {
        final l = Skin.of(context);
        final title = tr('局域网', 'LAN');
        if (_s == null) return SubPage(title: title, children: const []);
        final note = l.text(13, color: l.mute, lh: 18);
        final (:user, :pass) = lanLogin(_auth);
        return SubPage(title: title, children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 4, 16, 6),
            child: Text(
                tr('让同一个 Wi-Fi 或连着手机热点的电脑把手机当代理用：在电脑的系统代理里填下面的地址、端口和密码，它的流量就按手机上的规则和节点走。只有设了代理的程序会走 bowel。',
                    'Lets a computer on the same Wi-Fi, or on the phone\'s hotspot, use the phone as its proxy: set the address, port and password below as the computer\'s system proxy, and its traffic goes by the phone\'s rules and nodes. Only programs that use the proxy go by bowel.'),
                style: note),
          ),
          section(l, tr('共享', 'Sharing'), top: 4, [
            toggleRow(l, tr('允许局域网连接', 'Allow LAN connections'), _on, () async {
              await app.send('setLan', {'on': !_on});
              await _load();
            }, sub: !_on ? tr('未开启', 'Off') : (app.on ? tr('生效中', 'Active') : tr('VPN 开启后生效', 'Takes effect once VPN is on'))),
          ]),
          if (_on) ...[
            section(l, tr('电脑上这样填', 'On the computer'), [
              if (_addrs.isEmpty)
                Padding(
                  padding: const EdgeInsets.symmetric(vertical: 10),
                  child: Text(tr('手机还没有连上 Wi-Fi，也没有开热点。', 'The phone is on no Wi-Fi and has no hotspot on.'), style: note),
                ),
              for (final a in _addrs)
                navRow(l, '${a.ip}:$_port', tr('复制', 'Copy'), sub: a.label, onTap: () => _copy('${a.ip}:$_port')),
              navRow(l, tr('用户名', 'User name'), user, onTap: user.isEmpty ? null : () => _copy(user)),
              navRow(l, tr('密码', 'Password'), pass, onTap: pass.isEmpty ? null : () => _copy(pass)),
              Padding(
                padding: const EdgeInsets.only(top: 8),
                child: Text(
                    tr('类型选 HTTP 或 SOCKS5，用同一个端口。热点关掉重开后，手机的地址可能会变。', 'Pick HTTP or SOCKS5: both use the same port. The phone\'s address may change when the hotspot is turned off and on.'),
                    style: note),
              ),
              Padding(
                padding: const EdgeInsets.only(top: 10),
                child: Wrap(spacing: 8, runSpacing: 8, children: [
                  Btn(tr('修改用户名和密码', 'Change login'), minH: 40, onTap: () => _editLogin(user, pass)),
                  Btn(tr('换一个密码', 'New password'), minH: 40, kind: BtnKind.plain, onTap: () => confirmSheet(app, tr('换一个密码', 'New password'), tr('换', 'Change'), () async {
                        await app.send('renewLan');
                        await _loadSettings();
                      }, body: tr('用着旧密码的电脑会连不上，要填新的密码。', 'Computers using the old password will lose the connection until they have the new one.'))),
                ]),
              ),
            ]),
            section(l, tr('高级', 'Advanced'), [
              navRow(l, tr('端口', 'Port'), '$_port', onTap: () => inputSheet(app, tr('端口', 'Port'), (v) {
                    final p = int.tryParse(v.trim());
                    if (p == null) {
                      app.say(tr('端口要填数字', 'The port must be a number'));
                      return;
                    }
                    _set({'mixedPort': p});
                  }, initial: '$_port', keyboard: TextInputType.number, note: tr('1024 到 65535 之间', 'Between 1024 and 65535'))),
              navRow(l, tr('允许的地址', 'Allowed addresses'), tr('{0} 条', '{0}', [_allowed.length]),
                  sub: tr('只有这些网段的设备能连', 'Only devices in these networks may connect'),
                  onTap: () => inputSheet(app, tr('允许的地址', 'Allowed addresses'), (t) => _set({'lanAllowedIps': [for (final x in t.split('\n')) if (x.trim().isNotEmpty) x.trim()]}),
                      initial: _allowed.join('\n'), maxLines: 8, note: tr('每行一个网段，如 192.168.0.0/16。默认只放行局域网的地址。', 'One network a line, as 192.168.0.0/16. By default only LAN addresses get in.'))),
            ]),
          ],
          const SizedBox(height: 18),
        ]);
      },
    );
  }
}

class _LanLoginSheet extends StatefulWidget {
  const _LanLoginSheet({required this.app, required this.user, required this.pass, required this.onSaved});

  final AppState app;
  final String user, pass;
  final Future<void> Function() onSaved;

  @override
  State<_LanLoginSheet> createState() => _LanLoginSheetState();
}

class _LanLoginSheetState extends State<_LanLoginSheet> {
  late final _user = TextEditingController(text: widget.user);
  late final _pass = TextEditingController(text: widget.pass);
  String? _err;
  bool _busy = false;
  bool _showPassword = false;

  @override
  void dispose() {
    _user.dispose();
    _pass.dispose();
    super.dispose();
  }

  void _clearErr() {
    if (_err != null) setState(() => _err = null);
  }

  Future<void> _submit() async {
    if (_busy) return;
    final app = widget.app;
    final onSaved = widget.onSaved;
    final sheetId = app.sheetId;
    setState(() {
      _busy = true;
      _err = null;
    });
    final err = await app.setLanLogin(_user.text, _pass.text);
    if (err == null) {
      if (mounted && app.sheet != null && app.sheetId == sheetId) app.closeSheet();
      unawaited(onSaved());
      return;
    }
    if (!mounted || app.sheet == null || app.sheetId != sheetId) return;
    setState(() {
      _busy = false;
      _err = err;
    });
  }

  @override
  Widget build(BuildContext context) {
    final l = Skin.of(context);
    Widget field(String label, TextEditingController controller, {bool autofocus = false, bool password = false, TextInputType? keyboardType, ValueChanged<String>? onSubmitted}) => Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Padding(padding: const EdgeInsets.only(top: 10, bottom: 4), child: eyebrow(l, label)),
            Container(
              constraints: const BoxConstraints(minHeight: 44),
              padding: EdgeInsets.fromLTRB(12, password ? 0 : 11, password ? 0 : 12, password ? 0 : 11),
              decoration: BoxDecoration(color: l.paper2, borderRadius: l.br(11)),
              child: Row(children: [
                Expanded(child: BareField(
                  hint: label,
                  label: label,
                  controller: controller,
                  autofocus: autofocus,
                  obscureText: password && !_showPassword,
                  keyboardType: keyboardType,
                  onChanged: (_) => _clearErr(),
                  onSubmitted: onSubmitted,
                )),
                if (password)
                  TextFieldTapRegion(
                    child: Tap(
                      label: _showPassword ? tr('隐藏密码', 'Hide password') : tr('显示密码', 'Show password'),
                      onTap: () => setState(() => _showPassword = !_showPassword),
                      child: SizedBox.square(dimension: 48, child: Icon(_showPassword ? Icons.visibility_off : Icons.visibility, size: 20, color: l.ink2)),
                    ),
                  ),
              ]),
            ),
          ],
        );
    return Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
      Text(tr('修改用户名和密码', 'Change login'), style: l.text(15, weight: 700, lh: 21)),
      Flexible(
        child: ClipRect(
          clipper: const SideRoomClip(),
          child: ListView(shrinkWrap: true, clipBehavior: Clip.none, keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag, children: [
            Padding(
              padding: const EdgeInsets.only(top: 2),
              child: Text(
                  tr('改了之后，用着旧用户名或密码的电脑会连不上，要填新的。',
                      'Computers using the old user name or password will lose the connection until they have the new one.'),
                  style: l.text(12.5, color: l.mute, lh: 17)),
            ),
            field(tr('用户名', 'User name'), _user, autofocus: true),
            field(tr('密码', 'Password'), _pass, password: true, keyboardType: TextInputType.visiblePassword, onSubmitted: (_) => _submit()),
            if (_err != null) Padding(padding: const EdgeInsets.only(top: 8), child: Text(_err!, style: l.text(12.5, color: l.signalT, lh: 17))),
          ]),
        ),
      ),
      const SizedBox(height: 12),
      Row(children: [
        Expanded(child: Btn(tr('取消', 'Cancel'), expand: true, minH: 44, onTap: _busy ? null : widget.app.closeSheet)),
        const SizedBox(width: 8),
        Expanded(
          child: Btn(
            tr('保存', 'Save'),
            kind: BtnKind.accent,
            expand: true,
            minH: 44,
            onTap: _busy ? null : _submit,
            child: _busy ? Shim(active: true, child: Text(tr('保存', 'Save'), maxLines: 1, style: l.text(14, weight: 600, color: l.onAccent, lh: 19))) : null,
          ),
        ),
      ]),
    ]);
  }
}
