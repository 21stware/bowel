# mygo v1.0.0-beta.7 + Bowel 的补丁

原样拷自 `github.com/egoist/mygo@v1.0.0-beta.7`（33150e181），只改下面这些（go.mod 里 replace 到这里）。上游误提交的三个测试二进制 `ui.test`、`mygo.test`、`text.test`（共 63 MB）没拷。升级 mygo 时把这些补丁带过去，或者等它们进了上游再去掉 replace。

0.11.1 上的「着色器超出 60 个 varying 时 PACKED 重链」已由上游 #2689 收进 1.0（着色器正好 60 个），不再带。beta.5 收进了 SIGSYS 处理（#3006）和 armv7 浮点参数（#3007），这两条也不再带。beta.6 收进了 Linux Vulkan 首帧不等不透明通用管线、编完还堆（#3064），这条也不再带。beta.7 没有收进下表里的任何一条，补丁原样带过来；`ui/engine.go` 上游在同一处加了 `madeIn`，和 #2980 的 `spatial` 两个字段都留着。

| 文件 | 改了什么 | 为什么 |
|---|---|---|
| internal/text/raster.go | makeRoom 留住最近 360 帧用过的字形，图集最大 2048² | 原来只留本帧的，滚回/再进页面要全部重光栅；安卓每个字形一次 JNI DrawText（0.2–0.4ms） |
| internal/text/paint_android.go | `positions` 返回 1（整像素） | 与安卓 Paint 默认一致；横向移动的文字不用每字光栅 4 份 |
| internal/text/paint_android.go | `paintWeight`：安卓上字重比要求的重一级，到粗体为止（400→500、500→600、600/650→700，700 及以上不变） | 桌面字重在手机/电视的 Roboto 上发虚发灰；只改安卓的 Paint 引擎，桌面不变（统一字重，pilot 会话加） |
| internal/text/shadow.go (+_test) | σ≥3 的文字阴影用三遍盒式模糊 | 大阴影高斯模糊每字 ~11ms → 0.6ms |
| internal/mobile/android/app/src/main/res/values-v31/themes.xml | Android 12+ 的系统启动画面不放图标（`windowSplashScreenAnimatedIcon` 透明），只留背景色 | 系统默认在冷启动时把 app 图标放在中间，接着 Bowel 自己的开场（线条 logo）又画一遍，像闪了两次（pilot 会话加） |
| internal/gpu/gl/{egl_android,gl}.go (+damage_test.go), ui/gpu_android.go | 安卓 EGL 默认整帧重画（保留 `Unchanged` 静止跳过），不再默认请求 `EGL_BUFFER_PRESERVED` 局部重绘；仅在显式设 `MYGO_PARTIAL=1` 且驱动支持 `EGL_EXT_buffer_age` 且 age 为 1 时按上一帧变化区域重画 | 设了 `EGL_BUFFER_PRESERVED` 后按规范 `EGL_BUFFER_AGE_EXT` 固定返回 1，而部分高通 Adreno/Mali 驱动在三缓冲 SurfaceView 上仍会轮转旧缓冲，导致切 Tab 底部动画时整屏闪回旧页；且高刷机每帧全屏拷贝反而掉帧。默认退回上游整帧绘制彻底消除闪屏与拷贝开销 |
| internal/mobile/android/mygo/src/main/java/dev/mygo/SurfaceWindow.kt | 遥控器的 `DPAD_CENTER`、`BUTTON_A`、`NUMPAD_ENTER` 映射成 Enter；surfaceCreated 里 `requestFocus()` | 电视遥控器的 OK 键原来没映射；冷启动后第一下方向键被系统拿去给视图分配焦点，要按两下。0.11.1 上属于电视空间焦点那组，Kotlin 这半与引擎无关，先带上 |
| cmd/mygo/config.go, cmd/mygo/android.go (+android_tv_test.go), packages/cli/index.d.ts, docs/configuration.md | 新配置 `android.tvBanner`（320x180dp 的 PNG 或 vector .xml）：拷成 `res/drawable/mygo_tv_banner`，manifest 加 `android:banner`、`LEANBACK_LAUNCHER`，以及 leanback、touchscreen 两条 `uses-feature required=false`。不设时 manifest 与原来一样 | Android TV 桌面上看得到 app（Flutter 版原有的能力）；mygo 原来只生成普通 LAUNCHER（电视移植，tv 会话加） |
| cmd/mygo/config.go, cmd/mygo/android.go (+android_launcher_test.go), packages/cli/index.d.ts, docs/configuration.md | 新配置 `android.launcherAlias`（完整类名）：设了时 MyGoActivity 不再带 MAIN/LAUNCHER（及 LEANBACK_LAUNCHER），改由它后面一个同名的 `<activity-alias android:targetActivity="dev.mygo.MyGoActivity">` 带，桌面上只有一个图标；`android.appLinks` 的一项可以带路径（`bowel.dev/s`），intent filter 加 `android:path`，只开这个路径。两者都不设/不带路径时 manifest 与原来逐字相同 | 替换 Flutter 版（com.oboo.bowel.MainActivity）的原地升级：桌面图标、固定快捷方式按组件名记，组件没了就被桌面删掉；`https://bowel.dev/s#地址`（附近的 Bowel 的二维码）照 Flutter 版只认 /s，bowel.dev 的其他页面仍在浏览器打开（Flutter 功能对齐会话加） |
| ui/spatial.go (+spatial_test.go), ui/engine.go, ui/input.go, ui/textinput.go, internal/uimigrate/uiapi.go, docs/ui/input.md | 上游 #2980（未合，egoist/mygo `feat/spatial-focus` c38c69f56，加上同一分支后来的两个平局修复 4ae41d5fc「距离差不到 1/16 像素算平局、页面里靠前的赢」和 3aab37574「边缘差不到 1/16 像素算相接」）原样带进来：`Context.SetSpatialFocus(true)` 后方向键按元素位置移焦点，OK 点按，文本框、菜单按钮、滑块各自拿该拿的方向键。uiapi.go 用 `go test ./internal/uimigrate -update` 重新生成（多了 `SetSpatialFocus`）；PR 里 SurfaceWindow.kt 把 DPAD_CENTER 映射成 Enter 的那行没带，上面那条已经有 | 电视遥控器在 1.0 上要靠它拿焦点（ui_tv_shell.go、ui_tv_focus.go 直接调）；#2980 合进上游 tag 后升级时删掉这条 |
| cmd/mygo/config.go, ios.go, mobile_dev.go (+mobile_config_test.go), packages/cli/index.d.ts, docs/configuration.md, docs/mobile/building.md（及 docs-zh） | 上游 egoist/mygo#2991 原样搬来：新配置 `ios.identifier`，iOS 构建和它的开发版（`<identifier>.dev`）用它当包 ID，别的平台仍用顶层 `identifier`，照 `android.identifier`（#2404）的做法 | iOS 版已发的包 ID 是 `com.oboo.bowel`，顶层是 `dev.moho.app`；改顶层会连带改桌面三端的数据目录、钥匙串和更新，不改则 iOS 装成另一个 app，不能原地升级 Flutter 版（iOS 移植，port-mobile-ios 会话加）。上游合并后去掉 |
| cmd/mygo/config.go, ios.go (+ios_sign_test.go), packages/cli/index.d.ts, docs/configuration.md, docs/mobile/building.md（及 docs-zh） | 上游 egoist/mygo#2992 原样搬来：`ios.distribution` 可设 `unsigned`，真机构建不找描述文件、不签名，直接出 .ipa（app 和扩展都不签） | Bowel 的 CI 一直发未签名的 .ipa（原来是 `flutter build ios --no-codesign`），给用户自己签或侧载；mygo 原来真机构建一定先找描述文件，找不到就报错，CI 上没有 Oboo 的证书（iOS 移植，port-mobile-ios 会话加）。上游合并后去掉 |
| internal/styleattr/{attr,units,units32,units64}.go, ui/{style,styleunits}.go (+styleunits_test.go, styletable_test.go) | 上游 egoist/mygo#3240（81107e65e，beta.11 收进）原样搬来：样式单元按 32 位和 64 位各生成一份（units32.go、units64.go），`go test ./ui -run TestStyleUnits -update` 照 Bowel 这份 cstyle 重新生成 | 原来只有 64 位的一份，armv7（和 386）上 ui 包一初始化就 panic「Style is not made of whole words」，0.5.0 起 armv7 安装包点开没反应（#522 索尼电视）。升到 beta.11 时去掉这条 |
| ui/transition.go (+match_test.go `TestFlyInsideOneThatGlides`) | `slide` 之后 `carryFlights`：一个元素被布局挪走、靠 Position 过渡滑过去时，它里面正在飞的 Match 元素（Fly）把位移加进自己的 Position 轨道，从当前显示的位置接着飞 | 飞行中的元素按「静止位置 + 自己的偏移」画，不跟外层的滑动；外层在它飞到一半时又被挪走，它的静止位置立刻变了，会有一帧出现在窗口另一头。Bowel 上是主页格子快速连点（如 应用 展开 80 ms 内再点 地图）时分组名、出口跳 300 DIP（`TestSharedPiecesMonkey` 测出）。还没提上游 |

| cmd/mygo/installscript.go (+installscript_test.go) | 生成的 install.sh 在 Linux 上先查 GTK：`ldconfig -p` 里 libgtk-4.so.1 指向的文件名带版本（libgtk-4.so.1.600.9 是 4.6.9），低于 4.14、或只有 GTK 3 没有 GTK 4 时不装，说这台是哪个 GTK、要升到哪些系统；看不出（没有 ldconfig、没有缓存、文件名不合规则）或一个 GTK 都没有（服务器）照装。在宿主机上跑 install.sh 的两个测试换成假 ldconfig，不再看跑测试那台机器的 GTK | 1.0 起 Linux 要 GTK 4.14（internal/linux 的 checkGTKVersion），老脚本在 Ubuntu 22.04（GTK 4.6.9）上照装、报成功，打开没窗口，只在 stderr 留一行。和 Bowel 更新器的检查（app_update_system.go）同一条线。还没提上游 |
| ui/touch.go, ui/inputmore.go (+back_dialog_test.go `TestBackClosesAnOverlayByItsShortcut`) | `tellBack` 告诉系统窗口要不要返回键时，把浮层的 `OverlayShortcut`（Escape 或 Back）也算上：从 `overlayKey` 拆出只挑不跑的 `overlayFor`，加 `overlayTakes` | 手机的 `mobile.Sheet`、`mobile.Drawer` 靠 `OverlayShortcut(KeyEscape)` 关，原来不算，根页面开着弹层时 Android 以为 app 不要返回、直接退到后台，弹层还开着（第四轮验证 N15）；按键本身一直能关弹层，只是系统不来问。mygo main 904a74239 同样。还没提上游 |
| ui/framerate.go, ui/window.go (+repaint_test.go `TestAnimationFrameRateBackgroundUpdateKeeps60Hz`) | `windowHost.refreshRate()` 缓存屏幕刷新率 2 秒并在 `SurfaceResize`/`SurfaceShown` 失效；非输入事件触发的后台更新（`e.handling == 0`）在当前已处于 ≥60Hz 节流时不再立刻 `unpace` 切回 0 | 之前每次 `AnimationFrameRate` 都调系统 API（Windows 上每秒 60 次 `EnumDisplaySettingsW`）；Bowel 每秒 `setTick` 还会把 ProMotion 面板每秒 60Hz↔120Hz 来回切引发 VRR 闪烁。还没提上游 |
| internal/darwin/surface.go | `SetFrameRate` 记录 `pacedHz`，`RequestFrame` 用 `2 * max(s.refresh(), 1/pacedHz)` 判断是否长时间暂停 | 120Hz 屏上 `2*s.refresh()` 仅 16.67ms，导致 ≤40fps 的节流绘制每帧都绕过 `CADisplayLink` 走非 VSync 的 `drawSoon()`。还没提上游 |
| internal/scene/atlas.go, ui/path.go (+atlas_test.go `TestAtlasTallNarrowStripsShareShelf`) | `Atlas.alloc` 对细长竖条（`ph >= 128 && pw*2 <= ph`）放宽行高复用到 `4x`，并在无法开新行时回退到已有可容纳的更高行；`drawPath` 对无变换的细长竖条（`h > pathTile && w*2 < h`）直接切片 | 之前几条 9px 宽的竖向边框切块（高 511/352/257/221px）各自独占一整行，11KB 像素就能撑爆 4096×4096 图集并触发 54ms/101MB 的 CPU `pathSpill`。还没提上游 |
| internal/windows/surface.go, internal/windows/window.go, internal/scene/atlas.go, internal/text/raster.go, ui/path_spill.go, ui/window.go (+occluded_test.go `TestOccludedWindowReclaimsGPUAndAtlases`) | Windows `surface.Occluded()` 把 `w.hidden` 算进遮挡，`wmShowWindow` 变化时补发 `SurfaceHidden`/`SurfaceShown`；窗口隐藏超过 5 秒后自动释放 `h.gpu`（含 D3D11/Metal 交换链与共享设备租约）、软件缓冲、`pathSpill` 并在全部窗口不可见时把 `MaskAtlas`/`ColorAtlas` 收缩回初始尺寸，再次显示时按需重建 | Windows 关窗口进托盘后原来不会触发 `SurfaceHidden`，且隐藏窗口一直占着 D3D11/Metal 纹理与 MB 级图集缓冲，导致关窗口进托盘内存丝毫不降（Bowel #490）。还没提上游 |
| content.go (+content_test.go) | 只在浮动窗口和面板上注册窗口级 Escape 处理 | Android 先派发 Escape 让弹层关闭，没人处理才派发 Back。普通窗口注册空操作会吞掉 Escape，松开返回手势后子页留在原处 |

## 还没搬过来的（0.11.1 副本里有，1.0 引擎上要重写）

下面几组改的是 0.11.1 的立即模式 `ui`，1.0 换了引擎，补丁打不上，要在新引擎上重写，先提上游：

- 电视遥控空间焦点里 #2980 之外的部分：`Element.FocusEntry`、墨色胶囊焦点、`Tester.FocusedRect`（0.11.1 的 ui/spatial.go 等）。按方向移焦点本身已由上表 #2980 带上。
- 安卓 fling 样条、松手速度、EdgeEffect 回弹（ui/touch.go、ui/fling_spline.go）
- 安卓/iOS 页面推入和预测返回动画（ui/router.go、ui/router_style.go）
- Sheet/Drawer 起步、M3 动画、`DraggableOptions.Band`（ui/mobile/sheet.go、bars.go、ui/draggable.go）
- Mali 上按批次类别用精简程序、不透明批次关混合（internal/gpu/gl，原来建在 PACKED 上）
- 手机缩放 1～1.09 不重光栅（ui/rasterscale.go）
