import 'dart:async';
import 'dart:io' show Platform;

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';

import 'core.dart';
import 'i18n.dart';
import 'receive.dart' show lanAddress;
import 'shell.dart';

/// A Bowel on the same network.
class NearbyDevice {
  const NearbyDevice({required this.id, required this.name, required this.kind, required this.addr});

  factory NearbyDevice.of(Map m) => NearbyDevice(id: '${m['id'] ?? ''}', name: '${m['name'] ?? ''}', kind: '${m['kind'] ?? ''}', addr: '${m['addr'] ?? m['Addr'] ?? ''}');

  final String id, name, kind, addr;

  /// What it is, under its name.
  String get kindText => switch (kind) {
        'mac' => 'macOS',
        'windows' => 'Windows',
        'linux' => 'Linux',
        'ios' => 'iPhone',
        'tv' => 'Android TV',
        'android' => 'Android',
        _ => 'Bowel',
      };

  /// The address without its port, as shown.
  String get host {
    final i = addr.lastIndexOf(':');
    return i < 0 ? addr : addr.substring(0, i);
  }
}

/// What an offer sent here holds (internal/nearby Summary).
class NearbyOffer {
  NearbyOffer(Map m)
      : id = '${m['id']}',
        from = NearbyDevice.of(m['from'] as Map? ?? const {}),
        qr = m['via'] == 'qr',
        providers = [for (final p in ((m['summary'] as Map?)?['providers'] as List?) ?? const []) '$p'],
        fresh = ((m['summary'] as Map?)?['new'] as num?)?.toInt() ?? 0,
        rules = ((m['summary'] as Map?)?['rules'] as num?)?.toInt() ?? 0,
        ruleSets = ((m['summary'] as Map?)?['ruleSets'] as num?)?.toInt() ?? 0;

  final String id;
  final NearbyDevice from;

  /// Sent by scanning this device's code, not picked from a list.
  final bool qr;
  final List<String> providers;
  final int fresh, rules, ruleSets;
}

/// 附近的 Bowel on a phone or a TV: Go serves and sends offers
/// (mobile/bridge/nearby.go), the host announces this device and finds the
/// others (Android's NsdManager). This keeps what the pages show.
class Nearby extends ChangeNotifier {
  Nearby._();
  static final instance = Nearby._();

  static const _channel = MethodChannel('bowel/nearby');

  /// Set by the app: shows an offer that came, and says things.
  void Function(NearbyOffer offer)? onOffer;
  void Function(String id)? onGone;
  void Function(String text, {bool done})? onSay;

  bool started = false;
  String id = '', name = '', kind = '', ver = '';
  int port = 0;

  /// The name is one set here, not the device's own.
  bool custom = false;

  /// The Wi-Fi's name, when the system says it; else [lan], the network's
  /// addresses as 192.168.1.x.
  String? wifi;
  String? lan;

  /// The address a phone sends to, for the code this device shows.
  String? addr;

  List<NearbyDevice> found = const [];
  bool searched = false, searching = false;

  /// The one ours waits on, and the offer waiting here.
  NearbyDevice? sending;
  NearbyOffer? offer;

  String get link => addr == null ? '' : 'https://bowel.dev/s#$addr';

  bool get _host => !kIsWeb && (Platform.isAndroid || Platform.isIOS);

  /// Starts serving, and announces this device.
  Future<void> start() async {
    if (started || !_host || !Core.instance.live) return;
    started = true;
    String own = '';
    try {
      own = await _channel.invokeMethod<String>('deviceName') ?? '';
    } catch (_) {}
    final k = Platform.isIOS ? 'ios' : (Shell.instance.tv ? 'tv' : 'android');
    try {
      final info = await Core.instance.call('nearbyStart', {'kind': k, 'name': own});
      if (info is Map) _take(info);
    } catch (e) {
      debugPrint('nearby: $e');
      started = false;
      return;
    }
    await _announce();
    unawaited(refreshNetwork());
  }

  void _take(Map info) {
    id = '${info['id'] ?? ''}';
    name = '${info['name'] ?? ''}';
    kind = '${info['kind'] ?? ''}';
    ver = '${info['ver'] ?? ''}';
    port = (info['port'] as num?)?.toInt() ?? 0;
    custom = info['custom'] == true;
    notifyListeners();
  }

  Future<void> _announce() async {
    try {
      await _channel.invokeMethod('register', {'port': port, 'id': id, 'name': name, 'kind': kind, 'ver': ver});
    } catch (e) {
      debugPrint('nearby: announce: $e');
    }
  }

  /// The network's name and this device's address on it.
  Future<void> refreshNetwork() async {
    String? w;
    try {
      w = await _channel.invokeMethod<String>('wifi');
    } catch (_) {}
    final a = await lanAddress();
    wifi = w;
    if (a == null) {
      lan = addr = null;
    } else {
      final p = a.address.split('.');
      lan = p.length == 4 ? '${p[0]}.${p[1]}.${p[2]}.x' : a.address;
      addr = port == 0 ? null : '${a.address}:$port';
    }
    notifyListeners();
  }

  /// Asks the network who is there.
  Future<void> search() async {
    if (searching) return;
    searching = searched = true;
    notifyListeners();
    try {
      final out = await _channel.invokeMethod<List>('browse', {'ms': 2500, 'self': id});
      found = [for (final m in out ?? const []) if (m is Map) NearbyDevice.of(m)];
    } catch (e) {
      debugPrint('nearby: browse: $e');
    }
    searching = false;
    notifyListeners();
  }

  Future<void> setName(String v) async {
    try {
      final info = await Core.instance.call('nearbySetName', {'name': v});
      if (info is Map) _take(info);
      await _announce();
    } catch (e) {
      onSay?.call(Core.message(e));
    }
  }

  /// Offers this configuration to d; the answer comes as an event.
  Future<void> send(NearbyDevice d, {bool qr = false}) async {
    if (sending != null) return;
    try {
      await Core.instance.call('nearbySend', {'host': d.addr, 'via': qr ? 'qr' : 'list', 'name': d.name});
      sending = d;
      notifyListeners();
    } catch (e) {
      onSay?.call(Core.message(e));
    }
  }

  Future<void> cancel() async {
    try {
      await Core.instance.call('nearbyCancel');
    } catch (_) {}
    sending = null;
    notifyListeners();
  }

  /// Who is at a scanned code or a typed address; null, said, when nothing.
  Future<NearbyDevice?> hello(String input) async {
    try {
      final d = await Core.instance.call('nearbyHello', {'input': input});
      return d is Map ? NearbyDevice.of(d) : null;
    } catch (e) {
      onSay?.call(Core.message(e));
      return null;
    }
  }

  /// Answers the offer waiting here: merge, overwrite or reject.
  Future<void> answer(String how) async {
    final o = offer;
    if (o == null) return;
    offer = null;
    notifyListeners();
    try {
      await Core.instance.call('nearbyAnswer', {'id': o.id, 'op': how});
      if (how != 'reject') onSay?.call(tr('正在接收', 'Taking it'));
    } catch (e) {
      onSay?.call(Core.message(e));
    }
  }

  /// What Go pushes: "nearbyOffer", "nearbyGone", "nearbyDone", "nearbySent".
  void event(String name, Object? value) {
    final m = value is Map ? value : const {};
    switch (name) {
      case 'nearbyOffer':
        offer = NearbyOffer(m);
        notifyListeners();
        onOffer?.call(offer!);
      case 'nearbyGone':
        if (offer?.id == m['id']) {
          offer = null;
          notifyListeners();
          onGone?.call('${m['id']}');
          onSay?.call(tr('对方撤回了发来的配置', 'The sender withdrew it'));
        }
      case 'nearbyDone':
        final from = '${(m['from'] as Map?)?['name'] ?? ''}';
        final err = m['error'];
        if (err != null) {
          onSay?.call('$err', done: true);
        } else {
          onSay?.call(m['answer'] == 'overwrite' ? tr('已换成 {0} 的配置', "Now using {0}'s configuration", [from]) : tr('已合并 {0} 的配置', "Merged {0}'s configuration", [from]), done: true);
        }
      case 'nearbySent':
        sending = null;
        notifyListeners();
        final to = '${m['to'] ?? ''}';
        final err = m['error'];
        final text = err != null
            ? '$err'
            : switch (m['answer']) {
                'merge' || 'overwrite' => tr('{0} 已接收', '{0} took it', [to]),
                'busy' => tr('{0} 正在处理别的配置，稍后再发', '{0} is answering another offer; send again later', [to]),
                'expired' => tr('{0} 没有回应', "{0} didn't answer", [to]),
                _ => tr('{0} 没有接收', '{0} turned it down', [to]),
              };
        onSay?.call(text, done: true);
    }
  }

  /// Whether text is a Bowel's code (https://bowel.dev/s#…).
  static bool isLink(String text) {
    final t = text.trim().toLowerCase();
    return t.startsWith('https://bowel.dev/s#') || t.startsWith('bowel://send#');
  }
}
