import 'dart:async';

import 'package:flutter/services.dart' show MissingPluginException;
import 'package:flutter/widgets.dart';

import '../app/i18n.dart';
import '../app/nearby.dart';
import '../app/shell.dart';
import '../app/state.dart';
import '../ui/atoms.dart';
import '../ui/focus.dart';
import '../ui/skin.dart';
import 'frame.dart' show hairBottom;
import 'receive.dart' show QRPainter, bridgeQR;
import 'rows.dart';
import 'sheet.dart';

/// Sets up 附近的 Bowel's prompts: what came, what came of ours. Called once
/// the core runs.
void attachNearby(AppState app) {
  final n = Nearby.instance;
  n.onOffer = (o) => nearbyOfferSheet(app, o);
  n.onSay = (text, {done = false}) {
    // On a TV the person is across the room: what came of it stays up
    // until they go back.
    if (done && Shell.instance.tv) {
      nearbyResultSheet(app, text);
    } else {
      app.say(text, ms: done ? 3500 : 1600);
    }
  };
  n.start();
}

/// The network, at the top right: the Wi-Fi's name, else its addresses.
class NetChip extends StatelessWidget {
  const NetChip({super.key, this.big = false});
  final bool big;

  @override
  Widget build(BuildContext context) {
    final l = Skin.of(context);
    final n = Nearby.instance;
    final (kind, name) = n.wifi != null ? ('Wi-Fi', n.wifi!) : (n.lan != null ? (tr('局域网', 'Network'), n.lan!) : (tr('没有连上局域网', 'Not on a local network'), ''));
    return Container(
      padding: EdgeInsets.symmetric(horizontal: big ? 16 : 12, vertical: big ? 8 : 5),
      decoration: BoxDecoration(color: l.accent.withValues(alpha: .16), borderRadius: l.br(999), border: Border.all(color: l.accent.withValues(alpha: .45))),
      child: Row(mainAxisSize: MainAxisSize.min, children: [
        Text(kind, style: l.text(big ? 13 : 11, weight: 600, color: l.mute, lh: big ? 18 : 15)),
        if (name.isNotEmpty) ...[
          SizedBox(width: big ? 8 : 6),
          Text(name, style: l.text(big ? 19 : 14, weight: 800, lh: big ? 24 : 19)),
        ],
      ]),
    );
  }
}

/// 附近的 Bowel: this configuration sent to another on the network, and, on
/// a TV, the code a phone scans to send here.
class NearbyPage extends StatefulWidget {
  const NearbyPage({super.key, required this.app});
  final AppState app;

  @override
  State<NearbyPage> createState() => _NearbyPageState();
}

class _NearbyPageState extends State<NearbyPage> {
  final n = Nearby.instance;
  List<String>? _rows;
  String _rowsOf = '';
  Timer? _net;

  @override
  void initState() {
    super.initState();
    n.start().then((_) {
      if (!n.searched) n.search();
      _code();
    });
    _code();
    n.refreshNetwork().then((_) => _code());
    // The Wi-Fi comes and goes while the page is open.
    _net = Timer.periodic(const Duration(seconds: 8), (_) => n.refreshNetwork().then((_) => _code()));
  }

  @override
  void dispose() {
    _net?.cancel();
    super.dispose();
  }

  Future<void> _code() async {
    if (!Shell.instance.tv) return;
    final link = n.link;
    if (link == _rowsOf) return;
    _rowsOf = link;
    final rows = link.isEmpty ? null : await bridgeQR(link);
    if (mounted && link == _rowsOf) setState(() => _rows = rows);
  }

  void _toAddress() => inputSheet(widget.app, tr('对方的地址', "The other one's address"), (v) async {
        final d = await n.hello(v);
        if (d != null) n.send(d);
      }, hint: '192.168.1.x', note: tr('对方 Bowel 附近页上的局域网地址', "The network address on the other Bowel's Nearby page"), action: tr('发送', 'Send'), keyboard: TextInputType.url);

  void _rename() => inputSheet(widget.app, tr('这台设备的名字', "This device's name"), n.setName, initial: n.name, note: tr('附近的 Bowel 看到的名字', 'The name the Bowels nearby see'));

  List<Widget> _share(Look l) => [
        if (n.sending != null) _waiting(l),
        for (final d in n.found)
          navRow(l, d.name, n.sending?.id == d.id ? tr('等待确认', 'Waiting') : tr('发送配置', 'Send'), sub: '${d.kindText} · ${d.host}', onTap: n.sending != null ? null : () => n.send(d)),
        if (n.found.isEmpty)
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 10),
            child: Text(n.searching ? tr('正在搜索…', 'Searching…') : tr('没有找到。对方要开着 Bowel，并连在同一个网络。', 'None found. The other device needs Bowel open, on the same network.'), style: l.text(13, color: l.mute, lh: 18)),
          ),
        navRow(l, n.searching ? tr('搜索中…', 'Searching…') : tr('重新搜索', 'Search again'), '', onTap: n.searching ? null : n.search),
        navRow(l, tr('直接输入地址', 'Send to an address'), '', sub: tr('没搜到时，填对方的局域网地址', "When it isn't found: the other one's address"), onTap: _toAddress),
      ];

  Widget _waiting(Look l) => Container(
        margin: const EdgeInsets.only(top: 8, bottom: 4),
        padding: const EdgeInsets.fromLTRB(13, 8, 8, 8),
        decoration: BoxDecoration(color: l.paper2, borderRadius: l.br(12)),
        child: Row(children: [
          Expanded(child: Shim(active: true, child: Text(tr('已发给 {0}，等对方确认', 'Sent to {0}, waiting for them to confirm', [n.sending!.name]), style: l.text(13.5, lh: 19)))),
          Btn(tr('取消', 'Cancel'), minH: 36, padH: 12, onTap: n.cancel),
        ]),
      );

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: Listenable.merge([widget.app, n]),
      builder: (context, _) {
        final l = Skin.of(context);
        return Shell.instance.tv ? _tv(l) : _phone(l);
      },
    );
  }

  Widget _phone(Look l) {
    return SubPage(title: tr('附近的 Bowel', 'Nearby Bowel'), children: [
      Padding(
        padding: const EdgeInsets.fromLTRB(16, 4, 16, 6),
        child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Expanded(child: Text(tr('把配置发给同一个局域网里的 Bowel，对方确认后接收。', 'Send this configuration to a Bowel on the same network; it is taken once they confirm.'), style: l.text(13, color: l.mute, lh: 18))),
          const SizedBox(width: 10),
          const NetChip(),
        ]),
      ),
      if (Shell.instance.camera)
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
          child: Btn(tr('扫码发送', 'Scan to send'), kind: BtnKind.accent, expand: true, minH: 46, leading: Ic('scan', size: 17, color: l.onAccent), onTap: () => nearbyScan(widget.app)),
        ),
      section(l, tr('附近的 Bowel', 'Nearby'), _share(l)),
      section(l, tr('这台手机', 'This phone'), [
        navRow(l, tr('名字', 'Name'), n.name, sub: tr('附近的 Bowel 看到的', 'What the Bowels nearby see'), onTap: _rename),
        if (n.addr != null) navRow(l, tr('地址', 'Address'), n.addr!, sub: tr('对方搜不到这台手机时，可以填这个', "For the other one to type when it can't find this phone")),
      ]),
      const SizedBox(height: 18),
    ]);
  }

  /// A TV: the code first, with a word on what it does; who to send to
  /// further down, a press of ↓ away. Back, the remote's or the dock's,
  /// leaves.
  Widget _tv(Look l) {
    final code = Container(
      width: 236,
      height: 236,
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(color: const Color(0xFFFFFFFF), borderRadius: l.br(16)),
      child: _rows != null ? CustomPaint(painter: QRPainter(_rows!)) : null,
    );
    return SubPage(title: tr('附近的 Bowel', 'Nearby Bowel'), children: [
      Padding(
        padding: const EdgeInsets.fromLTRB(16, 6, 16, 8),
        child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
          code,
          const SizedBox(width: 28),
          Expanded(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              const NetChip(big: true),
              const SizedBox(height: 22),
              Text(tr('用装了 Bowel、连着同一 Wi-Fi 的手机扫码', 'Scan with a phone that has Bowel, on the same Wi-Fi'), style: l.text(22, weight: 700, lh: 30)),
              const SizedBox(height: 8),
              Text(tr('相机、微信扫一扫都可以', 'The camera or WeChat will do'), style: l.text(16, color: l.mute, lh: 22)),
              if (n.addr == null) ...[
                const SizedBox(height: 10),
                Text(tr('这台电视没有连上局域网', "This TV isn't on a local network"), style: l.text(15, color: l.signalT, lh: 21)),
              ],
            ]),
          ),
        ]),
      ),
      section(l, tr('分享给别人', 'Share with others'), _share(l), top: 22),
      section(l, tr('这台电视', 'This TV'), [
        navRow(l, tr('名字', 'Name'), n.name, onTap: _rename),
      ]),
      const SizedBox(height: 18),
    ]);
  }
}

/// Scans a Bowel's code and sends there.
Future<void> nearbyScan(AppState app) async {
  final String? code;
  try {
    code = await Shell.instance.scanQR(aim: tr('对准另一台 Bowel 上的二维码', "Point at the code on the other Bowel"));
  } on MissingPluginException {
    app.say(tr('这台设备暂时不能扫码', "This device can't scan yet"));
    return;
  }
  if (code == null) return;
  if (!Nearby.isLink(code)) {
    app.say(tr('这不是 Bowel 的码', "That isn't a Bowel code"), ms: 3000);
    return;
  }
  await nearbyOpenLink(app, code);
}

/// A Bowel's code, scanned here or opened from the camera: asks, then sends.
Future<void> nearbyOpenLink(AppState app, String link) async {
  final n = Nearby.instance;
  await n.start();
  final d = await n.hello(link);
  if (d == null) return;
  confirmSheet(app, tr('把配置发给 {0}？', 'Send the configuration to {0}?', [d.name]), tr('发送', 'Send'), () => n.send(d, qr: true),
      body: tr('订阅、规则和其他设置都会发过去，{0} 确认后才会接收。', 'Subscriptions, rules and the other settings all go; {0} takes them once it confirms.', [d.kindText]));
}

/// What came of something, on a TV: stays until the person goes back.
void nearbyResultSheet(AppState app, String text) {
  app.showSheet((context) {
    final l = Skin.of(context);
    return Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
      Text(text, style: l.text(18, weight: 700, lh: 25)),
      const SizedBox(height: 16),
      FocusMark('picked', child: Btn(tr('好', 'OK'), kind: BtnKind.accent, expand: true, minH: 46, onTap: app.closeSheet)),
    ]);
  });
}

/// An offer sent here: who, what it holds, merge or overwrite. Closing it
/// any way but 接收 turns it down.
void nearbyOfferSheet(AppState app, NearbyOffer o) => app.showSheet((_) => _OfferSheet(app: app, offer: o));

class _OfferSheet extends StatefulWidget {
  const _OfferSheet({required this.app, required this.offer});
  final AppState app;
  final NearbyOffer offer;

  @override
  State<_OfferSheet> createState() => _OfferSheetState();
}

class _OfferSheetState extends State<_OfferSheet> {
  String _mode = 'merge';
  bool _answered = false;
  final n = Nearby.instance;

  @override
  void initState() {
    super.initState();
    n.addListener(_gone);
  }

  // withdrawn or expired there: nothing to answer
  void _gone() {
    if (n.offer?.id != widget.offer.id && !_answered) {
      _answered = true;
      widget.app.closeSheet();
    }
  }

  @override
  void dispose() {
    n.removeListener(_gone);
    if (!_answered && n.offer?.id == widget.offer.id) n.answer('reject');
    super.dispose();
  }

  void _answer(String how) {
    _answered = true;
    widget.app.closeSheet();
    n.answer(how);
  }

  @override
  Widget build(BuildContext context) {
    final l = Skin.of(context);
    final o = widget.offer;
    final tv = Shell.instance.tv;
    Widget line(String k, String v) => hairBottom(
          l,
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 7),
            child: Row(children: [
              Expanded(child: Text(k, style: l.text(13.5, color: l.mute, lh: 19))),
              Text(v, style: l.text(13.5, weight: 600, lh: 19)),
            ]),
          ),
        );
    Widget choice(String mode, String title, String desc) {
      final on = _mode == mode;
      return Expanded(
        child: Tap(
          onTap: () => setState(() => _mode = mode),
          radius: 12,
          label: title,
          child: Container(
            padding: const EdgeInsets.fromLTRB(12, 10, 12, 10),
            decoration: BoxDecoration(color: on ? l.paper2 : null, borderRadius: l.br(12), border: Border.all(color: on ? l.ink : l.hair, width: on ? 1.5 : 1)),
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text(title, style: l.text(15, weight: 800, lh: 21)),
              const SizedBox(height: 2),
              Text(desc, style: l.text(12, color: l.mute, lh: 16)),
            ]),
          ),
        ),
      );
    }

    final subs = tr('{0} 个', '{0}', [o.providers.length]) + (o.fresh > 0 ? tr(' · {0} 个你没有', ' · {0} new to you', [o.fresh]) : '');
    return Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
      Text(o.from.name, style: l.text(tv ? 22 : 18, weight: 700, lh: tv ? 29 : 24)),
      const SizedBox(height: 2),
      Text('${o.from.kindText} · ${o.qr ? tr('扫了你的码，想把配置发给你', 'scanned your code and wants to send you its configuration') : tr('想把配置发给你', 'wants to send you its configuration')}', style: l.text(13.5, color: l.ink2, lh: 19)),
      const SizedBox(height: 8),
      Flexible(
        child: SingleChildScrollView(
          child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
            line(tr('订阅', 'Subscriptions'), subs),
            line(tr('规则', 'Rules'), tr('{0} 条', '{0}', [o.rules])),
            line(tr('规则集', 'Rule sets'), tr('{0} 个', '{0}', [o.ruleSets])),
            line(tr('其他设置', 'Other settings'), tr('DNS、嗅探、外观等', 'DNS, sniffing, looks…')),
            const SizedBox(height: 6),
            Text(tr('这台设备自己的设置（端口、VPN、局域网共享等）不会变。', "This device's own settings (ports, VPN, LAN sharing and the like) stay."), style: l.text(12, color: l.mute, lh: 17)),
            const SizedBox(height: 10),
            Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
              choice('merge', tr('合并', 'Merge'), tr('只添加你没有的订阅，原来的都不动', 'Adds only the subscriptions you lack')),
              const SizedBox(width: 8),
              choice('overwrite', tr('覆盖', 'Overwrite'), tr('换成对方的配置，可在备份与恢复里撤销', 'Takes theirs; undo it in Backup and restore')),
            ]),
          ]),
        ),
      ),
      const SizedBox(height: 14),
      Row(children: [
        Expanded(child: Btn(tr('拒绝', 'Decline'), expand: true, minH: 46, onTap: () => _answer('reject'))),
        const SizedBox(width: 8),
        Expanded(child: FocusMark('picked', child: Btn(tr('接收', 'Accept'), kind: BtnKind.accent, expand: true, minH: 46, onTap: () => _answer(_mode)))),
      ]),
    ]);
  }
}
