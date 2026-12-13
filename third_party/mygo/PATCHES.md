# mygo v1.0.0-beta.11 + Bowel 的补丁

原样拷自 `github.com/egoist/mygo@v1.0.0-beta.11`（391364077），只改下面列出的补丁（`go.mod` 仍 replace 到这里）。上游误提交的测试二进制 `ui.test`、`mygo.test`、`text.test` 没拷。

beta.11 已收进 #3240（32 位样式单元），所以删除 Bowel #523 带来的 `units32.go`、`units64.go` 和相关生成结果。beta.8 已收进 #3136、#3157、#3165，beta.9 已收进 #2982、#2983、#2984，beta.10 已收进 #3194（替代 Bowel 的 content.go Escape 补丁），beta.11 已收进 #2986、#2987、#2988、#2989、#2991、#2992。beta.11 仍未收进 #2980 和 #3008，#2985 的合并提交晚于 beta.11，因此这三组继续带着。

| 文件 | 状态 | 改了什么和原因 | 上游依据或处理 |
|---|---|---|---|
| ui/{theme,text,richtext,engine}.go | 仍需保留 | 桌面字号按窗口主题放大控件及富文本的显式字号，原有偏好只改默认字号 | Bowel #549 |
| internal/text/raster.go | 已删 | 保留最近 360 帧字形的图集逻辑 | #2982，beta.9 已收，删除补丁 |
| internal/text/paint_android.go | 仍需保留，已带过去 | Android 字重比要求重一级，最高到粗体。手机和电视上的 Roboto 小字避免发虚发灰 | Bowel 自己的取舍，不提上游 |
| internal/text/paint_android.go | 已删 | Android 整像素字形定位 | #2983，beta.9 已收，删除补丁 |
| internal/text/shadow.go | 已删 | 大文字阴影使用三遍盒式模糊 | #2984，beta.9 已收，删除补丁 |
| internal/mobile/android/app/src/main/res/values-v31/themes.xml | 已删 | Android 12 启动画面隐藏 app 图标 | #2988，beta.11 已收，`mygo.json` 使用 `android.hideSplashIcon: true` |
| internal/gpu/gl/{egl_android,gl}.go (+damage_test.go), ui/gpu_android.go | 仍需保留，已带过去 | 默认整帧重画，只有 `MYGO_PARTIAL=1`、驱动支持 buffer age 且 age 为 1 时局部重画，避免部分 Adreno/Mali 三缓冲闪回旧页 | #3008 仍开放，补丁保留 |
| internal/mobile/android/mygo/src/main/java/dev/mygo/SurfaceWindow.kt | 已删 | 电视遥控器 OK 键和首次方向键处理 | #2989，beta.11 已收，删除补丁 |
| cmd/mygo/config.go, cmd/mygo/android.go (+android_tv_test.go), packages/cli/index.d.ts, docs/configuration.md | 仍需保留，已带过去 | `android.tvBanner` 让 Android TV 启动器显示 Bowel | #2985 的合并提交 `21e88ebd4` 晚于 beta.11，已手动带入 |
| cmd/mygo/config.go, cmd/mygo/android.go (+android_launcher_test.go), packages/cli/index.d.ts, docs/configuration.md | 已删 | `android.launcherAlias` 和带路径的 app link | #2986、#2987，beta.11 已收，删除补丁 |
| ui/spatial.go (+spatial_test.go), ui/engine.go, ui/input.go, ui/textinput.go, internal/uimigrate/uiapi.go, docs/ui/input.md | 仍需保留，已带过去 | `Context.SetSpatialFocus(true)` 的电视空间焦点，以及平局和相接边缘的修复 | #2980 仍开放，保留并重新生成 `uiapi.go` |
| cmd/mygo/config.go, ios.go, mobile_dev.go (+mobile_config_test.go), packages/cli/index.d.ts, docs/configuration.md, docs/mobile/building.md（及 docs-zh） | 已删 | `ios.identifier` | #2991，beta.11 已收，删除补丁 |
| cmd/mygo/config.go, ios.go (+ios_sign_test.go), packages/cli/index.d.ts, docs/configuration.md, docs/mobile/building.md（及 docs-zh） | 已删 | `ios.distribution: unsigned` | #2992，beta.11 已收，删除补丁 |
| internal/styleattr/{attr,units,units32,units64}.go, ui/{style,styleunits}.go (+styleunits_test.go, styletable_test.go) | 已删 | 32 位样式单元生成 | #3240，beta.11 已收，删除补丁 |
| ui/transition.go (+match_test.go) | 已删 | `carryFlights` 避免祖先重新布局时飞行元素跳动 | #3136，beta.8 已收，删除补丁 |
| cmd/mygo/installscript.go (+installscript_test.go) | 已删 | Linux 安装脚本检查 GTK 4.14 | #3157，beta.8 已收，删除补丁 |
| ui/touch.go, ui/inputmore.go (+back_dialog_test.go) | 已删 | Android 返回键先关闭 Sheet 或 Drawer | #3165，beta.8 已收，删除补丁 |
| ui/framerate.go, ui/window.go (+repaint_test.go) | 仍需保留，已带过去 | 缓存刷新率并避免后台更新把已处于 60Hz 以上的节流立刻切回 0 | beta.11 未包含 Bowel 的性能取舍，保留 |
| internal/darwin/surface.go | 仍需保留，已带过去 | `SetFrameRate` 记录节流频率，低帧率窗口使用正确的 CADisplayLink 暂停判断 | beta.11 未包含，保留 |
| ui/path.go (+path_crowd_test.go) | Bowel 新增 | 图集还没长到 4096² 时，文字没位置就先扩图，不再把大路径提前交给 CPU（之后约 120 帧都走 CPU）。Linux 自带字体在 2 倍缩放下展开首页格子会触发 | beta.11 和上游 main 都未包含，待提上游 |
| internal/reactive/{scope,reactive,owner}.go, ui/engine.go (+ui/current_window_test.go) | Bowel 新增 | 绑定、memo、Watch、Effect 记住自己在哪个窗口里建的，重算时 `ui.Current` 就是那个窗口。原来在触发它的窗口里重算：托盘面板的处理函数没返回时主窗口变尺寸，主窗口会按面板的 320 宽排成手机布局，之后只跟着面板走 | beta.12 和上游 main（334756b54）都未包含，待提上游 |
| internal/scene/atlas.go, ui/path.go (+atlas_test.go) | 仍需保留，已带过去 | 细长竖条复用图集 shelf，并在合适时直接切片，减少 path spill | beta.11 未包含，保留 |
| internal/windows/surface.go, internal/windows/window.go, internal/scene/atlas.go, internal/text/raster.go, ui/path_spill.go, ui/window.go (+occluded_test.go) | 仍需保留，已带过去 | 托盘隐藏窗口触发遮挡事件，隐藏 5 秒后释放 GPU、软件缓冲、spill 和空闲图集 | Bowel #490 的修复，beta.11 未包含，保留 |
| ui/window.go, ui/engine.go (+occluded_test.go, closed_window_test.go) | Bowel 新增 | 窗口要的帧 5 秒没来（切到别的工作区、被挡住或最小化），就只排版、不绘制地走一遍，结束离场动画并释放已经移除的元素；以前这些元素只在画帧时释放，窗口看不见多久就攒多久，Linux 上最后让 GC 占满 CPU | Bowel #566，beta.11 和上游 main 都未包含，待提上游 |
| ui/touch.go, ui/virtual.go (+touch_refresh_test.go) | Bowel 新增 | 手指拖动或滚轮滑动虚拟列表时数据刚好刷新，行高重新估算带来的位置变化不再算成滚动距离，避免列表在中段被拉伸、松手后弹回而不是惯性滑动，也避免滚一格跳过几十行 | Bowel #548，beta.11 未包含，待提上游 |
| ui/touch.go, ui/dragdrop.go, ui/engine.go (+touch_drag_test.go) | Bowel 新增 | 手指拖动 `Drag` 的值时总能收尾。原来移动 4 DIP 就开始拖，到 8 DIP 才决定是不是滚动，决定滚动后拖动没人结束，抬手后还挂着，下一次点别处就把值放了过去。现在跟手的把手（`DragAxis`）一直拖到抬手，iOS 从边缘右滑返回和滚动接管时结束拖动 | Bowel #578，beta.11 未包含，待提上游 |
| internal/gpu/{cull,gpu,replay}.go, docs/architecture.md (+gpu_test.go, replay_test.go, gputest/cull.go) | Bowel 新增 | 直角、边在整像素上的矩形不再按抗锯齿边留余量，同样大小的整页底色能互相盖住；大块纯色底只画露出来的部分。手机页面都叠在状态栏下面，原来一层也剔不掉，每帧给整屏涂 4.7 遍 | Bowel #548，beta.12 和上游 main 都未包含，待提上游 |
| ui/{animate,paint,richtext_pose}.go (+fold_moved_test.go, internal/gpu/gpu_test.go, internal/gpu/gputest/cull.go, internal/gpu/metal/metal_test.go, internal/gpu/gl/classes_test.go) | Bowel 新增 | 只做平移的元素重新让渲染器把位移并进图形的位置：1.0 重写时 `ui` 里打开这个开关（`scene.FoldTranslations`）的调用全丢了，滑动中的页面每个矩形都带着变换，只能走通用着色器，也不参与遮挡剔除。低配安卓（720×1600、软件 GL、2 核模拟器）切页一次只显示 3 帧、相邻两帧隔 168 ms，补回后 11 帧、22 ms | 上游 #3307（未合并）的 ui 部分，它给 CPU 窗口渲染器加的整像素吸附没带。上游合并后删除补丁 |
| internal/gpu/gl/{gl,load_android,load_linux,load_js}.go, internal/gpu/gl/shader.glsl, docs/architecture.md (+classes_test.go) | Bowel 新增 | 安卓的 GL 绘制按批次类别用各自的小着色器，和 Metal、D3D11、Vulkan 一样。通用着色器在 Mali-G51、G52、G57 上寄存器不够，每个像素都往内存溢出。每帧最多编译一个，没编好前用通用的。浏览器仍用通用的 | Bowel #548，beta.12 和上游 main 都未包含，待提上游 |
| content.go (+content_test.go) | 已删 | 只给浮动窗口和面板注册窗口级 Escape，普通窗口让 Android 继续处理 Back | #3194（beta.10）改成 `Conn.Escape` 返回是否关了窗口，没关的 Escape 在触屏上继续变成 Back，删除补丁 |

## 还没搬过来的补丁

下面几组改的是 0.11.1 的立即模式 `ui`，1.0 引擎换了实现，当前版本没有直接可带的补丁，建议分别提上游并在新引擎上重写：

- 电视遥控空间焦点里 #2980 之外的 `Element.FocusEntry`、墨色胶囊焦点、`Tester.FocusedRect`
- Android fling 样条、松手速度、EdgeEffect 回弹
- Android/iOS 页面推入和预测返回动画
- Sheet/Drawer 起步、M3 动画、`DraggableOptions.Band`
- Mali 上按批次类别使用精简程序、不透明批次关闭混合
- 手机缩放 1～1.09 不重光栅
