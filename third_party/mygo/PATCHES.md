# mygo v1.0.0-beta.4 + Bowel 的补丁

原样拷自 `github.com/egoist/mygo@v1.0.0-beta.4`（12323e499），只改下面这些（go.mod 里 replace 到这里）。上游误提交的三个测试二进制 `ui.test`、`mygo.test`、`text.test`（共 63 MB）没拷。升级 mygo 时把这些补丁带过去，或者等它们进了上游再去掉 replace。

0.11.1 上的「着色器超出 60 个 varying 时 PACKED 重链」已由上游 #2689 收进 1.0（着色器正好 60 个），不再带。

| 文件 | 改了什么 | 为什么 |
|---|---|---|
| internal/mobile/sigsys_android.c | 库加载时装一个 SIGSYS 处理：seccomp 拦下的系统调用改成返回 ENOSYS（arm/arm64/x86/x86_64 设返回寄存器），别的 SIGSYS 交还原来的处理（debuggerd） | Go 第一次起子进程时调用 pidfd_open（os.checkPidfd），Android 12 以下 seccomp 不许、发 SIGSYS；可执行文件的 runtime 会忽略它（golang/go#69065），但 app 是共享库，runtime 不接管 SIGSYS，debuggerd 直接杀掉 app：Android 10 电视（armv7）一启动就崩（电视移植，tv 会话加） |
| internal/gpu/gl/load_android.go | 只在 32 位 ARM（`GOARCH=arm`）上：`glClearColor`、`glUniform2f`、`glUniform1f` 换成按整数位传 float 的包装（`softFloatArgs`）。arm64、桌面不经过这段 | Android 的 armeabi-v7a 库是 softfp ABI，浮点参数从 r0–r3 读；purego 在 Go 的硬浮点 GOARM=7 下把 float32 放进 VFP 寄存器，库读到的全是 0：清屏色成了透明、视口缩放 uniform 为 0 把所有顶点压到原点，Mali-G52 电视（Android 10，armv7）整屏透明（电视移植，tv-gpu 会话加） |
| internal/text/raster.go | makeRoom 留住最近 360 帧用过的字形，图集最大 2048² | 原来只留本帧的，滚回/再进页面要全部重光栅；安卓每个字形一次 JNI DrawText（0.2–0.4ms） |
| internal/text/paint_android.go | `positions` 返回 1（整像素） | 与安卓 Paint 默认一致；横向移动的文字不用每字光栅 4 份 |
| internal/text/paint_android.go | `paintWeight`：安卓上字重比要求的重一级，到粗体为止（400→500、500→600、600/650→700，700 及以上不变） | 桌面字重在手机/电视的 Roboto 上发虚发灰；只改安卓的 Paint 引擎，桌面不变（统一字重，pilot 会话加） |
| internal/text/shadow.go (+_test) | σ≥3 的文字阴影用三遍盒式模糊 | 大阴影高斯模糊每字 ~11ms → 0.6ms |
| internal/mobile/android/app/src/main/res/values-v31/themes.xml | Android 12+ 的系统启动画面不放图标（`windowSplashScreenAnimatedIcon` 透明），只留背景色 | 系统默认在冷启动时把 app 图标放在中间，接着 Bowel 自己的开场（线条 logo）又画一遍，像闪了两次（pilot 会话加） |
| internal/gpu/gl/egl_android.go, ui/gpu_android.go | 安卓 EGL 选能在交换后保留缓冲的配置（`EGL_SWAP_BEHAVIOR_PRESERVED_BIT`，没有就退回任意配置），surface 上设 `EGL_BUFFER_PRESERVED`，`Window.Preserved` 说明是否生效；生效时 `windowRenderer` 打开 `gl.Renderer.Partial`，每个新 surface 都 Invalidate，帧只重画变化区域（与 Linux 的 GtkGLArea 相同的路径）。`MYGO_PARTIAL=0` 仍可关 | 原来安卓上有变化就整屏重画：Mali-G52 电视按一次方向键整屏一帧 GPU 约 66–105 ms；之后焦点左右移动一帧约 24 ms、页签约 2 ms（电视性能，mygo-android 会话加）。1.0 自己也有只画局部（#2924），两者叠起来对不对由上游 PR 核对 |
| internal/mobile/android/mygo/src/main/java/dev/mygo/SurfaceWindow.kt | 遥控器的 `DPAD_CENTER`、`BUTTON_A`、`NUMPAD_ENTER` 映射成 Enter；surfaceCreated 里 `requestFocus()` | 电视遥控器的 OK 键原来没映射；冷启动后第一下方向键被系统拿去给视图分配焦点，要按两下。0.11.1 上属于电视空间焦点那组，Kotlin 这半与引擎无关，先带上 |
| cmd/mygo/config.go, cmd/mygo/android.go (+android_tv_test.go), packages/cli/index.d.ts, docs/configuration.md | 新配置 `android.tvBanner`（320x180dp 的 PNG 或 vector .xml）：拷成 `res/drawable/mygo_tv_banner`，manifest 加 `android:banner`、`LEANBACK_LAUNCHER`，以及 leanback、touchscreen 两条 `uses-feature required=false`。不设时 manifest 与原来一样 | Android TV 桌面上看得到 app（Flutter 版原有的能力）；mygo 原来只生成普通 LAUNCHER（电视移植，tv 会话加） |
| cmd/mygo/config.go, cmd/mygo/android.go (+android_launcher_test.go), packages/cli/index.d.ts, docs/configuration.md | 新配置 `android.launcherAlias`（完整类名）：设了时 MyGoActivity 不再带 MAIN/LAUNCHER（及 LEANBACK_LAUNCHER），改由它后面一个同名的 `<activity-alias android:targetActivity="dev.mygo.MyGoActivity">` 带，桌面上只有一个图标；`android.appLinks` 的一项可以带路径（`bowel.dev/s`），intent filter 加 `android:path`，只开这个路径。两者都不设/不带路径时 manifest 与原来逐字相同 | 替换 Flutter 版（com.oboo.bowel.MainActivity）的原地升级：桌面图标、固定快捷方式按组件名记，组件没了就被桌面删掉；`https://bowel.dev/s#地址`（附近的 Bowel 的二维码）照 Flutter 版只认 /s，bowel.dev 的其他页面仍在浏览器打开（Flutter 功能对齐会话加） |
| ui/spatial.go (+spatial_test.go), ui/engine.go, ui/input.go, ui/textinput.go, internal/uimigrate/uiapi.go, docs/ui/input.md | 上游 #2980（未合，egoist/mygo `feat/spatial-focus` c38c69f56，加上同一分支后来的两个平局修复 4ae41d5fc「距离差不到 1/16 像素算平局、页面里靠前的赢」和 3aab37574「边缘差不到 1/16 像素算相接」）原样带进来：`Context.SetSpatialFocus(true)` 后方向键按元素位置移焦点，OK 点按，文本框、菜单按钮、滑块各自拿该拿的方向键。uiapi.go 那段因为本副本的方法表少了 `ShapeRichText` 手工合；PR 里 SurfaceWindow.kt 把 DPAD_CENTER 映射成 Enter 的那行没带，上面那条已经有 | 电视遥控器在 1.0 上要靠它拿焦点（ui_tv_shell.go、ui_tv_focus.go 直接调）；#2980 合进上游 tag 后升级时删掉这条 |
| cmd/mygo/config.go, ios.go, mobile_dev.go (+mobile_config_test.go), packages/cli/index.d.ts, docs/configuration.md, docs/mobile/building.md（及 docs-zh） | 上游 egoist/mygo#2991 原样搬来：新配置 `ios.identifier`，iOS 构建和它的开发版（`<identifier>.dev`）用它当包 ID，别的平台仍用顶层 `identifier`，照 `android.identifier`（#2404）的做法 | iOS 版已发的包 ID 是 `com.oboo.bowel`，顶层是 `dev.moho.app`；改顶层会连带改桌面三端的数据目录、钥匙串和更新，不改则 iOS 装成另一个 app，不能原地升级 Flutter 版（iOS 移植，port-mobile-ios 会话加）。上游合并后去掉 |
| cmd/mygo/config.go, ios.go (+ios_sign_test.go), packages/cli/index.d.ts, docs/configuration.md, docs/mobile/building.md（及 docs-zh） | 上游 egoist/mygo#2992 原样搬来：`ios.distribution` 可设 `unsigned`，真机构建不找描述文件、不签名，直接出 .ipa（app 和扩展都不签） | Bowel 的 CI 一直发未签名的 .ipa（原来是 `flutter build ios --no-codesign`），给用户自己签或侧载；mygo 原来真机构建一定先找描述文件，找不到就报错，CI 上没有 Oboo 的证书（iOS 移植，port-mobile-ios 会话加）。上游合并后去掉 |
| internal/gpu/vulkan/pipelines.go, trim.go (+frames_test.go) | 没有缓存时，第一帧不等写不透明核心的通用管线：先用叠加的通用管线画（像素一样，float16 本来就这样画），写不透明的那条在后台编；管线编完、后台没活了调一次 glibc 的 `malloc_trim(0)` | Linux 上 1.0 改用 Vulkan，新 home 第一次启动驱动要编两条大通用着色器（各约 0.9 s）再编约 20 条小的：首帧 1.7–3.1 s、空闲内存 410–610 MB（0.11 GL 是 0.3 s、270 MB）；驱动编完释放的内存 glibc 留在进程里，Bowel 常驻托盘就一直占着。要提上游 |


## 还没搬过来的（0.11.1 副本里有，1.0 引擎上要重写）

下面几组改的是 0.11.1 的立即模式 `ui`，1.0 换了引擎，补丁打不上，要在新引擎上重写，先提上游：

- 电视遥控空间焦点里 #2980 之外的部分：`Element.FocusEntry`、墨色胶囊焦点、`Tester.FocusedRect`（0.11.1 的 ui/spatial.go 等）。按方向移焦点本身已由上表 #2980 带上。
- 安卓 fling 样条、松手速度、EdgeEffect 回弹（ui/touch.go、ui/fling_spline.go）
- 安卓/iOS 页面推入和预测返回动画（ui/router.go、ui/router_style.go）
- Sheet/Drawer 起步、M3 动画、`DraggableOptions.Band`（ui/mobile/sheet.go、bars.go、ui/draggable.go）
- Mali 上按批次类别用精简程序、不透明批次关混合（internal/gpu/gl，原来建在 PACKED 上）
- 手机缩放 1～1.09 不重光栅（ui/rasterscale.go）
