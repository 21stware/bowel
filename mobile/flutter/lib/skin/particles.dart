import 'dart:math' as math;
import 'dart:typed_data';
import 'dart:ui' as ui;

import 'package:flutter/painting.dart';

import 'pack.dart';
import 'paint.dart';

// `particles`: a field of falling things, from a fixed set of shapes. Dots,
// most of a field, go to the GPU as raw points in a few batches by size and
// alpha; the few stars, petals and squares are paths.

double _lerp(List<double> r, double t) => r[0] + (r[1] - r[0]) * t;

/// Draws [it] over [area] (local units) at the scene's time.
void drawParticles(Canvas c, SkinDraw d, Map it, Size area) {
  List<double> range(String key, List<double> or) {
    final x = d.value(it[key]);
    if (x is List && x.length == 2) return [d.number(x[0]), d.number(x[1])];
    if (x is num) return [x.toDouble(), x.toDouble()];
    return or;
  }

  final col = d.colorOf(it['color']);
  if (col == null) return;
  final dips = d.s.area.size;
  final density = math.max(1500.0, d.number(it['density'], 4200));
  final n = math.min(2000, (dips.width * dips.height / density).floor());
  final shapes = [for (final s in (it['shapes'] as List? ?? const ['dot'])) '$s'];
  final starAbove = d.number(it['starAbove'], 2);
  // the shape of most: the first that isn't a star
  final base = shapes.firstWhere((s) => s != 'star6', orElse: () => shapes.isEmpty ? 'dot' : shapes.first);
  final size = range('size', [1, 2]), speed = range('speed', [10, 40]), sway = range('sway', [4, 12]), alpha = range('alpha', [.3, .8]);
  final spin = d.number(it['spin']);
  final fall = it['fall'] as String? ?? 'down';
  final vertical = fall == 'down' || fall == 'up';
  final along = vertical ? area.height : area.width, across = vertical ? area.width : area.height;
  final sign = fall == 'up' || fall == 'left' ? -1.0 : 1.0;
  final t = d.s.time;

  // 4 sizes × 4 alphas of dots
  final buckets = List.generate(16, (_) => <double>[]);
  final others = <(String, Offset, double, double, double)>[];
  for (var p = 0; p < n; p++) {
    final depth = hash(p * 5 + 1), r = _lerp(size, depth * depth);
    final m = r * 3, span = along + 2 * m;
    var a = (hash(p * 5 + 2) * span + _lerp(speed, depth) * t) % span;
    if (sign < 0) a = span - a;
    a -= m;
    final ph = hash(p * 5 + 3) * math.pi * 2;
    final b = (hash(p * 5 + 4) * across + math.sin(t / 1.1 + ph) * _lerp(sway, depth)) % across;
    final at = vertical ? Offset(b, a) : Offset(a, b);
    final al = _lerp(alpha, depth).clamp(0.0, 1.0);
    final shape = depth > starAbove && shapes.contains('star6') ? 'star6' : base;
    if (shape == 'dot') {
      final sb = ((r - size[0]) / math.max(.001, size[1] - size[0]) * 3.999).floor().clamp(0, 3);
      final ab = ((al - alpha[0]) / math.max(.001, alpha[1] - alpha[0]) * 3.999).floor().clamp(0, 3);
      buckets[sb * 4 + ab].addAll([at.dx, at.dy]);
    } else {
      others.add((shape, at, r, al, ph + spin * t));
    }
  }
  for (var sb = 0; sb < 4; sb++) {
    for (var ab = 0; ab < 4; ab++) {
      final pts = buckets[sb * 4 + ab];
      if (pts.isEmpty) continue;
      final r = size[0] + (size[1] - size[0]) * (sb + .5) / 4, al = alpha[0] + (alpha[1] - alpha[0]) * (ab + .5) / 4;
      c.drawRawPoints(
          ui.PointMode.points,
          Float32List.fromList(pts),
          Paint()
            ..color = col.withValues(alpha: col.a * al)
            ..strokeWidth = r * 2
            ..strokeCap = StrokeCap.round);
    }
  }
  for (final (shape, at, r, al, turn) in others) {
    final paint = Paint()..color = col.withValues(alpha: col.a * al);
    c.save();
    c.translate(at.dx, at.dy);
    c.rotate(turn);
    switch (shape) {
      case 'star6':
        paint
          ..style = PaintingStyle.stroke
          ..strokeWidth = math.max(.6, r * .45)
          ..strokeCap = StrokeCap.round;
        final l = r * 2.2;
        for (var k = 0; k < 3; k++) {
          final a = k * math.pi / 3;
          c.drawLine(Offset(math.cos(a) * l, math.sin(a) * l), Offset(-math.cos(a) * l, -math.sin(a) * l), paint);
        }
      case 'petal':
        c.drawOval(Rect.fromCenter(center: Offset.zero, width: r * 2.4, height: r * 1.4), paint);
      case 'square':
        c.drawRect(Rect.fromCenter(center: Offset.zero, width: r * 2, height: r * 2), paint);
    }
    c.restore();
  }
}
