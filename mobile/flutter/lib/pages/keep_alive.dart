import 'package:flutter/widgets.dart';

import '../app/i18n.dart';
import '../app/shell.dart';
import '../app/state.dart';
import '../ui/skin.dart';
import 'rows.dart';

/// 后台保活, on Android: what keeps the VPN from being stopped while bowel
/// is in the background. Most of it lives in the system's settings, so the
/// page asks again whenever the user comes back from there.
/// The makers whose phones run ColorOS.
const _colorOS = {'oppo', 'oneplus', 'realme'};

class KeepAlivePage extends StatefulWidget {
  const KeepAlivePage({super.key, required this.app});
  final AppState app;

  @override
  State<KeepAlivePage> createState() => _KeepAlivePageState();
}

class _KeepAlivePageState extends State<KeepAlivePage> {
  late final AppLifecycleListener _life;

  AppState get app => widget.app;

  @override
  void initState() {
    super.initState();
    app.refreshKeepAlive();
    _life = AppLifecycleListener(onResume: app.refreshKeepAlive);
  }

  @override
  void dispose() {
    _life.dispose();
    super.dispose();
  }

  Future<void> _open(Future<bool> Function() open) async {
    if (!await open()) app.say(tr('没有找到这个设置页面', 'No settings page for this was found'));
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: app,
      builder: (context, _) {
        final l = Skin.of(context);
        final s = app.keepAlive;
        final always = s?.alwaysOn;
        return SubPage(title: tr('后台保活', 'Keep running in background'), children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 4, 16, 6),
            child: Text(
                tr('有些手机会在后台停掉 Bowel，VPN 也随之断开。下面这些设置让它一直运行。',
                    'Some phones stop Bowel in the background, and the VPN with it. These settings keep it running.'),
                style: l.text(13, color: l.mute, lh: 18)),
          ),
          section(l, tr('系统', 'System'), top: 4, [
            navRow(l, tr('电池优化', 'Battery optimization'), s == null ? '' : (s.batteryExempt ? tr('已允许后台运行', 'Allowed in background') : tr('受限制', 'Restricted')),
                sub: tr('允许 Bowel 不受电池优化限制', 'Let Bowel run without battery optimization'), onTap: () => _open(Shell.instance.requestBatteryExempt)),
            if (s?.autostart == true)
              navRow(l, tr('自启动与后台管理', 'Autostart and background'), '',
                  sub: _colorOS.contains(s?.vendor)
                      // ColorOS keeps its switch on a page no other app may open:
                      // bowel's App info is as close as it gets.
                      ? tr('手机自带的管理会停掉 Bowel，也不让它自己重新启动。在打开的应用信息里进入耗电管理，选择允许后台活动', "The phone's own manager stops Bowel and keeps it from starting again. In the App info that opens, go to Battery usage and choose Allow background activity.")
                      : tr('即使关了电池优化，手机自带的管理也可能停掉 Bowel。在这里允许它自启动和后台运行', "Even with battery optimization off, the phone's own manager can stop Bowel. Allow it to start on its own and run in the background here."),
                  onTap: () => _open(Shell.instance.openAutostart)),
            navRow(l, tr('始终开启 VPN', 'Always-on VPN'), always == null ? tr('系统设置', 'System Settings') : (always ? tr('已开启', 'On') : tr('未开启', 'Off')),
                sub: tr('系统级，开机即接管', 'System-wide, on from startup'), onTap: Shell.instance.openVPNSettings),
          ]),
          section(l, 'Bowel', [
            toggleRow(l, tr('开机后恢复 VPN', 'Restore after restart'), app.restoreOnBoot, () => app.setRestoreOnBoot(!app.restoreOnBoot),
                sub: tr('VPN 开着时关机或更新 Bowel，之后自动重新连上', 'If the VPN was on when the phone shut down or Bowel updated, it reconnects by itself')),
            toggleRow(l, tr('从最近任务中隐藏', 'Hide from Recents'), app.hideFromRecents, () => app.setHideFromRecents(!app.hideFromRecents),
                sub: tr('有些系统清理最近任务时会连 VPN 一起关掉；隐藏后要从桌面或通知回到 Bowel', 'Some phones stop the VPN when Recents is cleared. Once hidden, return to Bowel from the home screen or the notification.')),
          ]),
          const SizedBox(height: 18),
        ]);
      },
    );
  }
}
