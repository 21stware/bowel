import 'dart:io';
import 'dart:ui' as ui;

import 'package:flutter/foundation.dart';
import 'package:flutter/painting.dart';
import 'package:flutter/services.dart';
import 'package:flutter_svg/flutter_svg.dart';

import 'pack.dart';
import 'registry.dart';

/// A pack's picture, ready to draw: a PNG or WebP, or an SVG.
class SkinImage {
  SkinImage.raster(ui.Image this._raster) : _svg = null;
  SkinImage.svg(PictureInfo this._svg) : _raster = null;

  final ui.Image? _raster;
  final PictureInfo? _svg;

  Size get size => _raster != null ? Size(_raster.width.toDouble(), _raster.height.toDouble()) : _svg!.size;

  /// Draws it into [box] as [fit] says: fill, contain, cover or tile.
  void paint(Canvas c, Rect box, String fit, Alignment align, double alpha) {
    final s = size;
    if (s.isEmpty || box.isEmpty) return;
    c.save();
    c.clipRect(box);
    if (alpha < 1) c.saveLayer(box, Paint()..color = Color.fromRGBO(0, 0, 0, alpha));
    if (fit == 'tile') {
      for (var y = box.top; y < box.bottom; y += s.height) {
        for (var x = box.left; x < box.right; x += s.width) {
          _draw(c, Rect.fromLTWH(x, y, s.width, s.height));
        }
      }
    } else {
      final fs = applyBoxFit(switch (fit) { 'contain' => BoxFit.contain, 'cover' => BoxFit.cover, _ => BoxFit.fill }, s, box.size);
      _draw(c, align.inscribe(fs.destination, box));
    }
    if (alpha < 1) c.restore();
    c.restore();
  }

  void _draw(Canvas c, Rect dst) {
    if (_raster != null) {
      c.drawImageRect(_raster, Offset.zero & size, dst, Paint()..filterQuality = FilterQuality.medium);
      return;
    }
    c.save();
    c.translate(dst.left, dst.top);
    c.scale(dst.width / size.width, dst.height / size.height);
    c.drawPicture(_svg!.picture);
    c.restore();
  }
}

/// The pictures packs name, loaded once each. A drawing asks for one with
/// [get]; the first time it isn't there yet, and everything listening
/// repaints when it is.
class SkinImages extends ChangeNotifier {
  SkinImages._();
  static final instance = SkinImages._();

  final _done = <String, SkinImage?>{};

  /// How many pictures have arrived; a drawing recorded before the last
  /// one may be missing it.
  int get loaded => _loaded;
  int _loaded = 0;

  SkinImage? get(SkinPack pack, String src) {
    final key = '${pack.asset ?? pack.dir}|$src';
    if (_done.containsKey(key)) return _done[key];
    _done[key] = null;
    _load(pack, src).then((img) {
      _done[key] = img;
      if (img != null) {
        _loaded++;
        notifyListeners();
      }
    });
    return null;
  }

  static Future<SkinImage?> _load(SkinPack pack, String src) async {
    // a pack's own folder only: no way up, no absolute paths
    if (src.contains('..') || src.startsWith('/') || src.contains('\\')) return null;
    try {
      final Uint8List bytes;
      if (pack.asset != null) {
        bytes = (await rootBundle.load(builtinAsset(pack.asset!, src))).buffer.asUint8List();
      } else {
        bytes = await File('${pack.dir}/$src').readAsBytes();
      }
      if (src.toLowerCase().endsWith('.svg')) {
        return SkinImage.svg(await vg.loadPicture(SvgBytesLoader(bytes), null));
      }
      final codec = await ui.instantiateImageCodec(bytes);
      return SkinImage.raster((await codec.getNextFrame()).image);
    } catch (e) {
      debugPrint('skin ${pack.id}: $src: $e');
      return null;
    }
  }
}
