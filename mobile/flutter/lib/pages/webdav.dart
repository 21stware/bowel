import 'package:flutter/widgets.dart';

import '../app/i18n.dart';
import '../app/shell.dart';
import '../app/state.dart';
import '../ui/skin.dart';
import 'rows.dart';
import 'sheet.dart';

/// WebDAV 备份与恢复: put the configuration on a WebDAV server and take it
/// back. The file is the same one the desktop writes (internal/backup), so
/// the two ends restore each other.
class WebdavPage extends StatefulWidget {
  const WebdavPage({super.key, required this.app});
  final AppState app;

  @override
  State<WebdavPage> createState() => _WebdavPageState();
}

class _WebdavPageState extends State<WebdavPage> {
  Map? _d;
  bool _busy = false;
  String _filePass = '';

  AppState get app => widget.app;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    final d = await app.ask('webdav');
    if (d is Map && mounted) setState(() => _d = d);
  }

  Map<String, Object?> get _cfg => {
        'url': _d?['url'] ?? '',
        'user': _d?['user'] ?? '',
        'dir': _d?['dir'] ?? '',
        'autoMinutes': _d?['autoMinutes'] ?? 0,
      };

  Future<void> _set(Map<String, Object?> patch) async {
    await app.send('setWebdav', {
      'webdav': {..._cfg, ...patch},
    });
    await _load();
  }

  Future<void> _backup() async {
    if (_busy) return;
    setState(() => _busy = true);
    final r = await app.ask('webdavBackup');
    if (!mounted) return;
    setState(() => _busy = false);
    if (r is Map && (r['name'] ?? '') == '') {
      app.say(tr('配置没有变化，服务器上已经是最新的', 'Nothing changed: the server already holds this configuration'));
    } else if (r is Map) {
      app.say(tr('已备份到 WebDAV（{0}，{1} 字节）', 'Backed up to WebDAV ({0}, {1} bytes)', [r['name'] ?? '', r['bytes'] ?? 0]));
    }
  }

  String _previewBody(Map pv) {
    final n = (pv['providers'] as int?) ?? 0;
    final add = (pv['added'] as int?) ?? 0;
    final rem = (pv['removed'] as int?) ?? 0;
    final sets = (pv['ruleSets'] as int?) ?? 0;
    final rules = (pv['rules'] as int?) ?? 0;
    if (pv['mode'] == 'compatible') {
      return tr('兼容模式：只补本机没有的 Provider，不改现有设置和规则。文件含 {0} 个 Provider（{1} 个本机没有）、{2} 个规则集、{3} 条规则。',
          'Merge: adds only the Providers this device lacks; existing settings and rules stay. The file holds {0} Providers ({1} new here), {2} rule sets and {3} rules.', [n, add, sets, rules]);
    }
    return tr('覆盖模式：用文件替换本机的 Provider、规则和规则集。文件含 {0} 个 Provider（新增 {1}、移除 {2}）、{3} 个规则集、{4} 条规则。',
        "Overwrite: replaces this device's Providers, rules and rule sets with the file's. The file holds {0} Providers ({1} new, {2} removed), {3} rule sets and {4} rules.", [n, add, rem, sets, rules]);
  }

  Future<void> _restore(String mode) async {
    if (_busy) return;
    final pv = await app.ask('webdavPreview', {'mode': mode});
    if (!mounted || pv is! Map) return;
    confirmSheet(app, tr('恢复配置', 'Restore configuration'), tr('恢复', 'Restore'), () async {
      if (!mounted) return;
      setState(() => _busy = true);
      final r = await app.ask('webdavRestore', {'mode': mode});
      if (!mounted) return;
      setState(() => _busy = false);
      await _load();
      if (r is Map && r['ok'] == true) {
        app.say(mode == 'compatible'
            ? tr('已从 WebDAV 恢复（兼容：只补了本机没有的 Provider）', 'Restored from WebDAV (merge: only the Providers this device lacked were added)')
            : tr('已从 WebDAV 恢复配置', 'Configuration restored from WebDAV'));
      }
    }, body: _previewBody(pv));
  }

  Future<void> _export() async {
    if (_busy) return;
    setState(() => _busy = true);
    final r = await app.ask('exportBundle', {'password': _filePass});
    if (!mounted) return;
    setState(() => _busy = false);
    if (r is! Map) return;
    final path = r['path'] as String? ?? '';
    if (path.isEmpty) return;
    final name = 'bowel-${DateTime.now().toIso8601String().substring(0, 10)}.bowel';
    final saved = await Shell.instance.saveFile(name, path);
    if (saved != null && saved.isNotEmpty) app.say(tr('已导出到 {0}', 'Exported to {0}', [saved]));
  }

  Future<void> _undo() async {
    if (_busy) return;
    setState(() => _busy = true);
    final r = await app.ask('undoImport');
    if (!mounted) return;
    setState(() => _busy = false);
    await _load();
    if (r is Map && r['ok'] == true) {
      app.say(tr('已撤销上次导入', 'The last import is undone'));
    }
  }

  Future<void> _import(String mode) async {
    if (_busy) return;
    final path = await Shell.instance.pickFile();
    if (path == null) return;
    final pv = await app.ask('bundlePreview', {'path': path, 'password': _filePass, 'mode': mode});
    if (!mounted || pv is! Map) return;
    confirmSheet(app, tr('导入配置', 'Import configuration'), tr('导入', 'Import'), () async {
      if (!mounted) return;
      setState(() => _busy = true);
      final r = await app.ask('importBundleFile', {'path': path, 'password': _filePass, 'mode': mode});
      if (!mounted) return;
      setState(() => _busy = false);
      // The import left something to undo: show the row for it.
      await _load();
      if (r is Map && r['ok'] == true) {
        app.say(mode == 'compatible'
            ? tr('已导入（兼容：只补了本机没有的 Provider）', 'Imported (merge: only the Providers this device lacked were added)')
            : tr('已导入配置', 'Configuration imported'));
      }
    }, body: _previewBody(pv));
  }

  @override
  Widget build(BuildContext context) {
    final l = Skin.of(context);
    final d = _d;
    if (d == null) return SubPage(title: tr('备份与恢复', 'Backup and restore'), children: const []);
    final url = (d['url'] as String?) ?? '';
    final user = (d['user'] as String?) ?? '';
    final dir = (d['dir'] as String?) ?? '';
    final autoMin = (d['autoMinutes'] as num?)?.toInt() ?? 0;
    final hasPw = d['hasPassword'] == true;
    final hasBpw = d['hasBackupPassword'] == true;
    final note = l.text(13, color: l.mute, lh: 18);
    return SubPage(title: tr('备份与恢复', 'Backup and restore'), children: [
      Padding(
        padding: const EdgeInsets.fromLTRB(16, 4, 16, 6),
        child: Text(
            tr('把设置、Provider、规则和规则集备份到本地文件或你的 WebDAV 服务器，换机时恢复',
                'Back up the settings, Providers, rules and rule sets to a local file or your own WebDAV server, and restore them on another machine'),
            style: note),
      ),
      section(l, tr('本地文件', 'Local file'), top: 4, [
        navRow(l, tr('配置文件密码', 'Configuration file password'), _filePass.isEmpty ? tr('未设置', 'Not set') : tr('已设置', 'Set'),
            sub: tr('可选。填了，导出的文件就用它加密；导入加密的文件时也填在这里', 'Optional. With one, an exported file is encrypted with it, and it opens an encrypted file on import'),
            onTap: () => inputSheet(app, tr('配置文件密码', 'Configuration file password'), (v) => setState(() => _filePass = v), initial: _filePass, keyboard: TextInputType.visiblePassword, secret: true)),
        navRow(l, tr('导出配置', 'Export configuration'), '',
            sub: tr('存成一个 .bowel 文件，换手机或重装时用；本机设置不在里面', "Saves a .bowel file for another phone or a reinstall; this device's own settings stay out"),
            onTap: _busy ? null : _export),
        navRow(l, tr('导入配置（兼容）', 'Import configuration (merge)'), '',
            sub: tr('只补文件里本机没有的 Provider，不覆盖、不删除；设置和规则集都不动', 'Adds the Providers this device lacks; nothing here is replaced or deleted, and the settings and rule sets stay'),
            onTap: _busy ? null : () => _import('compatible')),
        navRow(l, tr('导入配置（覆盖）', 'Import configuration (overwrite)'), '',
            sub: tr('用文件替换本机的 Provider、规则和规则集；本机设置保留', "Replaces this device's Providers, rules and rule sets with the file's; its own settings stay"),
            onTap: _busy ? null : () => _import('overwrite')),
        if (d['canUndo'] == true)
          navRow(l, tr('撤销上次导入', 'Undo the last import'), '',
              sub: tr('把配置恢复成上次导入或恢复之前的样子；再点一次就是那次导入', 'Puts the configuration back as it was before the last import or restore; doing it again is that import'),
              onTap: _busy ? null : _undo),
      ]),
      section(l, tr('WebDAV', 'WebDAV'), top: 4, [
        navRow(l, tr('服务器地址', 'WebDAV URL'), url.isEmpty ? tr('未设置', 'Not set') : url,
            sub: tr('如 https://dav.example.com/dav；有的服务商要求「应用密码」', 'e.g. https://dav.example.com/dav; some services want an app password'),
            onTap: () => inputSheet(app, tr('服务器地址', 'WebDAV URL'), (v) => _set({'url': v.trim()}), initial: url, hint: 'https://dav.example.com/dav', keyboard: TextInputType.url)),
        navRow(l, tr('用户名', 'User'), user.isEmpty ? tr('未设置', 'Not set') : user,
            sub: tr('WebDAV 登录用户名，通常是邮箱', 'WebDAV user, usually an email address'),
            onTap: () => inputSheet(app, tr('用户名', 'User'), (v) => _set({'user': v.trim()}), initial: user)),
        navRow(l, tr('密码', 'Password'), hasPw ? tr('已设置', 'Set') : tr('未设置', 'Not set'),
            sub: tr('WebDAV 登录密码，有的服务商要求「应用密码」；留空则保留已保存的', 'WebDAV password, an app password where the service asks for one; empty keeps the saved one'),
            onTap: () => inputSheet(app, tr('密码', 'Password'), (v) => _set({'password': v}), keyboard: TextInputType.visiblePassword, secret: true)),
        navRow(l, tr('远端目录', 'Remote folder'), dir.isEmpty ? tr('未设置', 'Not set') : dir,
            sub: tr('WebDAV 上的子目录，留空用根目录', 'Folder on the server; empty for the root'),
            onTap: () => inputSheet(app, tr('远端目录', 'Remote folder'), (v) => _set({'dir': v.trim()}), initial: dir, hint: 'bowel')),
        navRow(l, tr('备份文件密码', 'Backup file password'), hasBpw ? tr('已设置', 'Set') : tr('未设置', 'Not set'),
            sub: tr('可选。填了，上传的备份就用它加密；留空则保留已保存的', 'Optional. With one, the uploaded backup is encrypted; empty keeps the saved one'),
            onTap: () => inputSheet(app, tr('备份文件密码', 'Backup file password'), (v) => _set({'backupPassword': v}), keyboard: TextInputType.visiblePassword, secret: true)),
        if (hasBpw)
          navRow(l, tr('清除备份文件密码', 'Clear backup file password'), '',
              sub: tr('删掉已保存的备份文件密码；之后上传的备份不再加密', 'Remove the saved backup password; later uploads are not encrypted'),
              onTap: () => confirmSheet(app, tr('清除备份文件密码', 'Clear backup file password'), tr('清除', 'Clear'), () => _set({'clearBackupPassword': true}))),
        navRow(l, tr('自动备份间隔', 'Auto-backup interval'), '${autoMin ~/ 60} h',
            sub: tr('小时（0–720）；0 或留空表示只在手动点击时备份', 'Hours (0–720); 0 or empty means only when you click'),
            onTap: () => inputSheet(app, tr('自动备份间隔', 'Auto-backup interval'), (v) {
                  final n = int.tryParse(v.trim()) ?? 0;
                  _set({'autoMinutes': (n < 0 ? 0 : (n > 720 ? 720 : n)) * 60});
                }, initial: '${autoMin ~/ 60}', keyboard: TextInputType.number)),
        navRow(l, tr('恢复（兼容）', 'Restore (merge)'), '',
            sub: tr('只补本地没有的 Provider，不覆盖、不删除；设置和规则集都不动', 'Adds the Providers the local side lacks; nothing local is replaced or deleted, and the settings and rule sets stay'),
            onTap: _busy ? null : () => _restore('compatible')),
        navRow(l, tr('恢复（覆盖）', 'Restore (overwrite)'), '',
            sub: tr('用备份替换本地 Provider、规则集和设置', 'Replaces local Providers, rule sets and settings with the backup'),
            onTap: _busy ? null : () => _restore('overwrite')),
        navRow(l, tr('备份到 WebDAV', 'Back up to WebDAV'), '',
            sub: tr('把当前配置上传到 WebDAV（latest.bowel + 一份带时间的副本）', 'Uploads the configuration (latest.bowel and a timestamped copy)'),
            onTap: _busy ? null : _backup),
      ]),
      const SizedBox(height: 18),
    ]);
  }
}
