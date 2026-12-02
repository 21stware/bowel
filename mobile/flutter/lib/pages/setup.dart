import 'dart:io' show Platform;
import 'dart:math' as math;

import 'package:flutter/widgets.dart';

import '../app/i18n.dart';
import '../app/shell.dart';
import '../app/state.dart';
import '../ui/atoms.dart';
import '../ui/focus.dart';
import '../ui/skin.dart';
import 'frame.dart';
import 'receive.dart';
import 'sheet.dart';

class SetupPage extends StatelessWidget {
  const SetupPage({super.key, required this.app});

  final AppState app;

  @override
  Widget build(BuildContext context) {
    final l = Skin.of(context);
    final f = Frame.of(context);
    final kb = MediaQuery.viewInsetsOf(context).bottom;
    // A TV is 540 tall: the steps close up there to fit, logo and all.
    final short = MediaQuery.sizeOf(context).height < 600;
    final gap = short ? 4.0 : 8.0, gapWide = short ? 10.0 : 22.0;
    final bottom = math.max(math.max(short ? 14.0 : 30.0, f.barInset + 12), kb + 12);
    final android = Platform.isAndroid;
    final dev = Shell.instance;
    final h = l.text(34, weight: 700, display: true, lh: 41);
    final p = l.text(15, color: l.ink2, lh: 22);

    Widget big(String text, BtnKind kind, VoidCallback onTap) => Btn(text, kind: kind, minH: short ? 46 : 52, fontSize: 16, expand: true, onTap: onTap);
    Widget half(String text, String icon, VoidCallback onTap) => Expanded(child: Btn(text, expand: true, leading: Ic(icon, size: 17, color: l.ink), onTap: onTap));

    // What the step says scrolls; its buttons stay at the bottom, above
    // the keyboard when it's up, where the field and its text no longer
    // fit beside it.
    final List<Widget> body, actions;
    if (app.setup == 1) {
      body = [
        eyebrow(l, tr('第 1 步，共 2 步', 'Step 1 of 2')),
        SizedBox(height: gap),
        Text(tr('添加节点', 'Add nodes'), style: h),
        SizedBox(height: gap),
        Text(
            dev.tv
                ? tr('从手机发送一个订阅链接或节点链接，或者在这里输入。', 'Send a subscription or node link from a phone, or type it here.')
                : dev.camera
                    ? tr('粘贴一个订阅链接、节点链接，或者扫描二维码。', 'Paste a subscription or node link, or scan a QR code.')
                    : tr('粘贴一个订阅链接或节点链接，或者从手机发送。', 'Paste a subscription or node link, or send one from a phone.'),
            style: p),
        SizedBox(height: gapWide),
        Container(
          constraints: BoxConstraints(minHeight: short ? 96 : 128),
          padding: const EdgeInsets.all(12),
          decoration: BoxDecoration(color: l.paper2, borderRadius: l.br(12)),
          child: BareField(hint: 'https://…  vmess://…  trojan://…', label: tr('订阅或节点链接', 'Subscription or node link'), controller: app.setupField, onChanged: (v) => app.setupLink = v, maxLines: null, keyboardType: TextInputType.multiline),
        ),
        const SizedBox(height: 10),
        LayoutBuilder(builder: (context, c) {
          // Only what this device can do: a TV has no camera to scan with
          // and often no file picker, so sending from a phone comes first
          // there, wide enough that Down from the field lands on it.
          final others = [
            if (dev.camera) half(tr('扫描二维码', 'Scan QR code'), 'scan', app.scanLink),
            if (dev.files) half(tr('选择文件', 'Choose file'), 'file', app.addFile),
          ];
          final phone = Btn(tr('从手机发送链接', 'Send a link from a phone'), kind: dev.tv ? BtnKind.outline : BtnKind.quiet, expand: true, onTap: () => receiveSheet(app));
          final spaced = [for (final o in others) ...[const SizedBox(width: 8), o]];
          if (others.isEmpty) return phone;
          if (dev.tv) return Row(children: [Expanded(flex: 3, child: phone), ...spaced]);
          // One row where it's wide, as on a tablet.
          if (c.maxWidth >= 600) return Row(children: [...spaced.skip(1), const SizedBox(width: 8), Expanded(child: phone)]);
          return Column(children: [Row(children: [...spaced.skip(1)]), const SizedBox(height: 8), phone]);
        }),
        if (app.setupError != null) ...[
          const SizedBox(height: 10),
          Text(app.setupError!, style: l.text(13.5, color: l.signalT, lh: 19)),
        ],
      ];
      actions = [
        // where Back from step 2 puts the focus
        FocusMark('next', child: big(app.setupBusy ? tr('正在添加', 'Adding') : tr('继续', 'Continue'), BtnKind.accent, app.submitSetupLink)),
      ];
    } else {
      Widget point(String a, String b) => hairBottom(
            l,
            Container(
              width: double.infinity,
              padding: EdgeInsets.symmetric(vertical: short ? 5 : 12),
              child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                Text(a, style: l.text(15, lh: 22)),
                Text(b, style: l.text(13, color: l.mute, lh: 18)),
              ]),
            ),
          );
      body = [
        eyebrow(l, tr('第 2 步，共 2 步', 'Step 2 of 2')),
        SizedBox(height: gap),
        Text(tr('接管流量', 'Turn on VPN'), style: h),
        SizedBox(height: gap),
        Text(tr('Bowel 通过系统 VPN 接管这台设备的流量，并按规则分流。', 'Bowel uses the system VPN to carry this device\'s traffic and split it by rules.'), style: p),
        SizedBox(height: gapWide),
        point(tr('系统会询问一次', 'The system asks once'), android ? tr('确认 Bowel 可以建立 VPN 连接', 'Confirm that Bowel can set up a VPN connection') : tr('允许 Bowel 添加 VPN 配置，需要面容或密码', 'Allow Bowel to add a VPN configuration, with Face ID or your passcode')),
        point(tr('流量只经过你添加的节点', 'Traffic only goes through nodes you add'), tr('Bowel 没有自己的服务器', 'Bowel has no servers of its own')),
        // A TV has no Quick Settings tile, and hides the notification.
        point(
            tr('随时可以关闭', 'Turn it off any time'),
            dev.tv
                ? tr('在 App 内随时关闭', 'In the app, whenever you like')
                : android
                    ? tr('App 内、快捷设置磁贴或常驻通知', 'In the app, the Quick Settings tile or the notification')
                    : tr('App 内或系统设置的 VPN 页面', 'In the app or on the VPN page in Settings')),
      ];
      actions = [
        big(tr('允许并接管', 'Allow and turn on'), BtnKind.accent, () => app.finishSetup(take: true)),
        const SizedBox(height: 4),
        big(tr('先跳过', 'Skip for now'), BtnKind.plain, () => app.finishSetup(take: false)),
      ];
    }
    // The tabs, which hold the other sheets, aren't up yet: this page has
    // its own, for the receive sheet, and Back closes it.
    return PopScope(
      canPop: app.sheet == null,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop) app.closeSheet();
      },
      child: Stack(fit: StackFit.expand, children: [
        Padding(
          padding: EdgeInsets.fromLTRB(20, f.top + 26, 20, bottom),
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Expanded(
              child: ClipRect(
                clipper: const SideRoomClip(),
                child: SingleChildScrollView(
                  clipBehavior: Clip.none,
                  child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                    if (kb == 0) ...const [LogoTile(size: 48), SizedBox(height: 20)],
                    ...body,
                    const SizedBox(height: 12),
                  ]),
                ),
              ),
            ),
            ...actions,
          ]),
        ),
        SheetHost(app: app),
      ]),
    );
  }
}
