import 'package:bowel/pages/lan.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  test('interfaces are named for the network a computer reaches the phone on', () {
    expect(lanKind('wlan0', '192.168.1.23'), 'wifi');
    expect(lanKind('wlan0', '192.168.43.1'), 'hotspot'); // the classic hotspot network on the one radio
    expect(lanKind('wlan1', '10.75.120.1'), 'hotspot');
    expect(lanKind('ap0', '192.168.225.1'), 'hotspot');
    expect(lanKind('swlan0', '192.168.43.1'), 'hotspot');
    expect(lanKind('rndis0', '192.168.42.129'), 'usb');
    expect(lanKind('bt-pan', '192.168.44.1'), 'bluetooth');
    expect(lanKind('eth0', '192.168.0.5'), 'ethernet');
    for (final none in ['tun0', 'rmnet_data0', 'ccmni1', 'lo', 'dummy0', 'p2p0', 'v4-rmnet_data0']) {
      expect(lanKind(none, '10.0.0.2'), isNull, reason: none);
    }
  });

  test('only a LAN\'s addresses are offered', () {
    for (final ip in ['10.1.2.3', '172.16.0.1', '172.31.255.1', '192.168.43.1']) {
      expect(lanPrivate(ip), isTrue, reason: ip);
    }
    for (final ip in ['172.32.0.1', '198.18.0.1', '100.64.1.2', '8.8.8.8', 'fe80::1', '']) {
      expect(lanPrivate(ip), isFalse, reason: ip);
    }
  });
}
