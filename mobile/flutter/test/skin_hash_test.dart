import 'dart:typed_data';

import 'package:bowel/skin/pack.dart';
import 'package:flutter_test/flutter_test.dart';

/// hash(i) as skins.go computes it, as float32 bits. flutter_hash_test.go
/// checks this table against Go's own hash, so the two can't drift apart.
const goHash = [
  (0, 0x3f6a8588),
  (1, 0x3f106f69),
  (2, 0x3f5460aa),
  (7, 0x3f7126e9),
  (40, 0x3e48b439),
  (70, 0x3e53dd98),
  (99, 0x3ed69446),
  (300, 0x3f18adac),
  (340, 0x3f794af5),
  (1000, 0x3ec38866),
  (12345, 0x3edb2fec),
  (65535, 0x3e9df3b6),
  (65536, 0x3ec3a29c),
  (1048576, 0x3f3c985f),
  (2147483647, 0x3efff2e5),
  (-1, 0x3ea08312),
  (-300, 0x3f71de6a),
  (4294967295, 0x3ea08312),
  (4294967296, 0x3f6a8588),
];

/// Go's checksum of hash(i) for i in [-5000, 200000):
/// sum = sum*1000003 + float32bits(hash(i)), in uint64.
const goChecksum = 0xd84ad6282e565926;

int _bits(double v) => (Float32List(1)..[0] = v).buffer.asUint32List()[0];

void main() {
  test('hash matches the Go engine bit for bit', () {
    for (final (i, bits) in goHash) {
      expect(_bits(hash(i)), bits, reason: 'hash($i)');
    }
    var sum = 0;
    for (var i = -5000; i < 200000; i++) {
      sum = sum * 1000003 + _bits(hash(i));
    }
    expect(sum, goChecksum);
  });

  test('hash is in [0, 1) and steady', () {
    for (var i = 0; i < 1000; i++) {
      expect(hash(i), inInclusiveRange(0, .9999));
      expect(hash(i), hash(i));
    }
  });
}
