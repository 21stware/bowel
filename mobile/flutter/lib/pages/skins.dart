import 'package:flutter/widgets.dart';

import '../app/core.dart';
import '../app/i18n.dart';
import '../app/state.dart';
import '../skin/gallery.dart';
import '../skin/pack.dart';
import '../skin/registry.dart';
import '../ui/atoms.dart';
import '../ui/skin.dart';
import 'frame.dart';
import 'rows.dart';
import 'sheet.dart';

/// 皮肤库: the skins on the phone (built in, or downloaded from the
/// gallery: use one, delete a downloaded one, or take a built-in back to
/// its bundled version), and the gallery's packs with their covers, to
/// download or update.
class SkinGalleryPage extends StatefulWidget {
  const SkinGalleryPage({super.key, required this.app, this.gallery});
  final AppState app;

  /// The gallery to use; [SkinGallery.instance] by default.
  final SkinGallery? gallery;

  @override
  State<SkinGalleryPage> createState() => _SkinGalleryPageState();
}

class _SkinGalleryPageState extends State<SkinGalleryPage> {
  SkinGallery get g => widget.gallery ?? SkinGallery.instance;
  AppState get app => widget.app;
  SkinRegistry get reg => g.reg;

  bool? _here; // whether this phone has a gallery: a host to download with
  List<GalleryPack>? _packs;
  Object? _error;
  final _busy = <String>{};

  /// Why the last download of a pack failed, shown on its card.
  final _failed = <String, String>{};

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    final here = await g.dir() != null;
    if (!mounted) return;
    setState(() {
      _here = here;
      _error = null;
    });
    if (!here) return;
    try {
      final packs = await g.index(app.versionText);
      if (mounted) setState(() => _packs = packs);
    } catch (e) {
      if (mounted) setState(() => _error = e);
    }
  }

  void _use(String id) => app.setSkin(id);

  Future<void> _install(GalleryPack p) async {
    setState(() {
      _busy.add(p.id);
      _failed.remove(p.id);
    });
    try {
      await g.install(app.versionText, p.id);
      app.say(p.state == 'update' ? tr('已更新到 {0}', 'Updated to {0}', [p.version]) : tr('已下载 {0}', '{0} downloaded', [p.name(language)]));
      await _load();
    } catch (e) {
      if (mounted) setState(() => _failed[p.id] = errorText(e));
    } finally {
      if (mounted) setState(() => _busy.remove(p.id));
    }
  }

  void _remove(String id) {
    final name = skinName(id);
    final builtin = reg.isBuiltin(id);
    confirmSheet(
      app,
      builtin ? tr('恢复内置的{0}', 'Go back to the built-in {0}', [name]) : tr('删除{0}', 'Delete {0}', [name]),
      builtin ? tr('恢复', 'Go back') : tr('删除', 'Delete'),
      () async {
        setState(() => _busy.add(id));
        try {
          await g.remove(app.versionText, id);
          // a deleted pack can't stay selected; a built-in's own version takes over
          if (app.skin == id && reg[id] == null) app.setSkin(fallbackSkin);
          app.say(builtin ? tr('已恢复内置版本', 'Back to the built-in version') : tr('已删除', 'Deleted'));
          await _load();
        } catch (e) {
          app.say(errorText(e), ms: 4000);
        } finally {
          if (mounted) setState(() => _busy.remove(id));
        }
      },
      body: builtin
          ? tr('删掉从皮肤库下载的 {0}，用 App 自带的 {1}。', 'Deletes version {0} from the gallery and uses the app\'s own {1}.', [reg[id]?.version ?? '', reg.builtinVersion(id) ?? ''])
          : tr('从手机上删掉这款皮肤。以后可以再从皮肤库下载。', 'Takes this skin off the phone. You can download it from the gallery again.'),
    );
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: Listenable.merge([app, reg]),
      builder: (context, _) {
        final l = Skin.of(context);
        final dark = app.wantsDark(MediaQuery.platformBrightnessOf(context));
        final note = l.text(13, color: l.mute, lh: 18);
        return SubPage(title: tr('皮肤库', 'Skin gallery'), children: [
          section(l, tr('手机上的皮肤', 'On this phone'), top: 4, [
            for (final id in reg.ids) _mine(l, id, dark),
            for (final e in reg.errors.entries)
              Padding(
                padding: const EdgeInsets.only(top: 8),
                child: Text(tr('没能读取 {0}：{1}', 'Could not read {0}: {1}', [e.key.split('/').last, e.value]), style: note),
              ),
          ]),
          section(l, tr('皮肤库', 'Gallery'), [
            if (_here == false)
              Padding(padding: const EdgeInsets.symmetric(vertical: 10), child: Text(tr('这里没有皮肤库。', 'There is no gallery here.'), style: note))
            else if (_error != null)
              Padding(
                padding: const EdgeInsets.symmetric(vertical: 10),
                child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                  Text(tr('皮肤库没有打开：{0}', 'The gallery did not open: {0}', [errorText(_error!)]), style: note),
                  const SizedBox(height: 8),
                  Btn(tr('重试', 'Try again'), kind: BtnKind.plain, minH: 36, onTap: _load),
                ]),
              )
            else if (_packs == null)
              const Padding(padding: EdgeInsets.symmetric(vertical: 14), child: Skeleton())
            else if (_packs!.isEmpty)
              Padding(padding: const EdgeInsets.symmetric(vertical: 10), child: Text(tr('皮肤库里还没有皮肤。', 'The gallery has no skins yet.'), style: note))
            else ...[
              Padding(
                padding: const EdgeInsets.only(top: 2),
                child: Text(tr('皮肤只是数据，不运行代码。下载前会核对皮肤库的签名和每个文件。', 'Skins are data only and run no code. Each download is checked against the gallery\'s signature, file by file.'), style: note),
              ),
              for (final p in _packs!) _pack(l, p, dark),
            ],
          ]),
          const SizedBox(height: 18),
        ]);
      },
    );
  }

  /// 使用中, or a button to use it.
  Widget _useButton(Look l, String id) => app.skin == id
      ? Padding(
          padding: const EdgeInsets.symmetric(horizontal: 6),
          child: Row(mainAxisSize: MainAxisSize.min, children: [Ic('check', size: 14, color: l.ink), const SizedBox(width: 4), Text(tr('使用中', 'In use'), style: l.text(13, weight: 600, lh: 18))]),
        )
      : Btn(tr('使用', 'Use'), kind: BtnKind.outline, minH: 34, padH: 12, fontSize: 13, onTap: () => _use(id));

  /// A skin on the phone.
  Widget _mine(Look l, String id, bool dark) {
    final p = reg[id]!;
    final look = Look.of(id, dark);
    final builtin = reg.isBuiltin(id), installed = reg.isInstalled(id);
    final kind = builtin && installed
        ? tr('内置，已更新到 {0}', 'Built in, updated to {0}', [p.version])
        : installed
            ? tr('已下载 · {0}', 'Downloaded · {0}', [p.version])
            : tr('内置 · {0}', 'Built in · {0}', [p.version]);
    return hairBottom(
      l,
      Container(
        constraints: const BoxConstraints(minHeight: 54),
        padding: const EdgeInsets.symmetric(vertical: 6),
        child: Row(children: [
          for (final c in [look.accent, look.route('default'), look.route('media')]) ...[Square(c, size: 11), const SizedBox(width: 3)],
          const SizedBox(width: 8),
          Expanded(child: rowLabel(l, skinName(id), kind)),
          if (installed) ...[
            Btn(builtin ? tr('恢复', 'Go back') : tr('删除', 'Delete'), kind: BtnKind.plain, minH: 34, padH: 10, fontSize: 13, onTap: _busy.contains(id) ? null : () => _remove(id)),
            const SizedBox(width: 4),
          ],
          _useButton(l, id),
        ]),
      ),
    );
  }

  /// A pack in the gallery: its cover, what it is, and what can be done.
  Widget _pack(Look l, GalleryPack p, bool dark) {
    final busy = _busy.contains(p.id);
    final failed = _failed[p.id];
    final here = reg[p.id] != null;
    final Widget action = switch (p.state) {
      _ when busy => Btn(tr('下载中…', 'Downloading…'), kind: BtnKind.plain, minH: 34, padH: 12, fontSize: 13, onTap: null, child: Shim(active: true, child: Text(tr('下载中…', 'Downloading…'), style: l.text(13, weight: 600, lh: 18)))),
      'install' => Btn(failed != null ? tr('重试', 'Try again') : tr('下载', 'Download'), kind: BtnKind.accent, minH: 34, padH: 12, fontSize: 13, onTap: () => _install(p)),
      'update' => Btn(tr('更新到 {0}', 'Update to {0}', [p.version]), kind: BtnKind.accent, minH: 34, padH: 12, fontSize: 13, onTap: () => _install(p)),
      'installed' || 'builtin' when here => _useButton(l, p.id),
      'tooNew' => Btn(tr('需要新版 App', 'Needs a newer app'), kind: BtnKind.plain, minH: 34, padH: 12, fontSize: 13, onTap: null),
      _ => Btn(p.state == 'builtin' ? tr('内置', 'Built in') : tr('已下载', 'Downloaded'), kind: BtnKind.plain, minH: 34, padH: 12, fontSize: 13, onTap: null),
    };
    final meta = [
      p.version,
      if (p.author.isNotEmpty) p.author,
      if (p.zipSize > 0) _size(p.zipSize),
      if (!p.light) tr('只有深色', 'Dark only') else if (!p.dark) tr('只有浅色', 'Light only'),
    ].join(' · ');
    final notes = p.notes(language);
    return Padding(
      padding: const EdgeInsets.only(top: 12),
      child: Container(
        decoration: BoxDecoration(color: l.card, borderRadius: BorderRadius.circular(12), border: Border.all(color: l.hair)),
        clipBehavior: Clip.antiAlias,
        child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
          AspectRatio(aspectRatio: 16 / 10, child: _cover(l, p, dark)),
          // the download's progress: the bridge says only when it is done
          SizedBox(height: 3, child: busy ? Shim(active: true, child: ColoredBox(color: l.accent)) : ColoredBox(color: l.hair)),
          Padding(
            padding: const EdgeInsets.fromLTRB(12, 10, 12, 12),
            child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
              Row(crossAxisAlignment: CrossAxisAlignment.end, children: [
                Expanded(
                  child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                    Text(p.name(language), style: l.text(15, weight: 600, lh: 21)),
                    if (notes.isNotEmpty) Text(notes, maxLines: 2, overflow: TextOverflow.ellipsis, style: l.text(12.5, color: l.mute, lh: 17)),
                    Text(meta, style: l.text(12, color: l.faint, lh: 17)),
                  ]),
                ),
                const SizedBox(width: 10),
                action,
              ]),
              if (failed != null)
                Padding(
                  padding: const EdgeInsets.only(top: 8),
                  child: Text(tr('没能下载：{0}', 'Download failed: {0}', [failed]), maxLines: 3, overflow: TextOverflow.ellipsis, style: l.text(12.5, color: l.warn, lh: 17)),
                ),
            ]),
          ),
        ]),
      ),
    );
  }

  Widget _cover(Look l, GalleryPack p, bool dark) {
    final accent = hexColor(p.accent) ?? l.accent;
    final none = ColoredBox(color: Color.lerp(l.paper2, accent, .35)!, child: Center(child: Square(accent, size: 18)));
    final url = p.cover(dark);
    if (url == null) return none;
    return Image.network(url, fit: BoxFit.cover, alignment: Alignment.topCenter, errorBuilder: (_, _, _) => none, frameBuilder: (_, child, frame, sync) => sync || frame != null ? child : none);
  }

  static String _size(int b) => b < 1024 * 1024 ? '${(b / 1024).ceil()} KB' : '${(b / 1024 / 1024).toStringAsFixed(1)} MB';
}

/// What a failed gallery call says, for a toast or the page.
String errorText(Object e) => switch (e) {
      StateError() => e.message,
      SkinError() => e.message,
      _ => Core.message(e),
    };
