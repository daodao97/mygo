# MyGo Mobile

**用 Go 写桌面和移动端应用：原生 UI 或网页前端，同一套代码跑在 macOS、Linux、Windows、iOS 和 Android 上。**

MyGo Mobile 是 [egoist/mygo](https://github.com/egoist/mygo) 的 fork（仓库 `daodao97/mygo`，曾用名 `daodao97/mygo-mobile`，旧地址自动重定向）。桌面和手机共用上游的系统 webview 与 Go 原生 UI。本 fork 持续合并上游，维护 Miya、Retty 等应用使用的移动端和桌面扩展。
[FORK.md 的差异分类](FORK.md#差异分类)列出了当前扩展、平台限制和上游 PR 状态。

## 基于本 fork 的应用

| 应用 | 平台 | 说明 |
|---|---|---|
| [Miya](https://github.com/daodao97/miya) | macOS + iOS / Android | 在一个工作区里并行管理多个编码 agent 会话，手机端可远程查看、接管和接收推送。使用 fork 的终端拖选、相册和录音扩展 |
| [Retty](https://github.com/daodao97/retty) | macOS + iOS | 终端工具，项目自行维护终端实现 |

## 为什么有这个 fork

本 fork 创建时，上游只面向桌面（macOS、Linux、Windows）和浏览器。本 fork 把同一套 Go 原生 UI 跑到手机上，让一个应用的界面和逻辑在桌面与移动端同构，例如终端工具 [Retty](https://github.com/daodao97/retty)（macOS + iOS）和 [Miya](https://github.com/daodao97/miya)。

移动端曾提交给上游，被维护者婉拒：

| PR | 内容 | 结果 |
|---|---|---|
| [egoist/mygo#157](https://github.com/egoist/mygo/pull/157) | Add experimental iOS native UI and mobile build tooling：UIKit 后端、触摸/手势/输入法、移动端系统能力、APNs、`mygo build -platform ios`、Xcode 工程生成与签名导出（206 个文件，+19,699 行） | 2026-10-08 关闭，未合并。维护者的答复：*“I don't want to maintain ios/android support, and I also prefer native ui components on mobile device.”* |

2026-11-17 起，fork 改用上游 [#940](https://github.com/egoist/mygo/pull/940) 的 `internal/mobile` 和 Swift/Kotlin 宿主。旧的 iOS、Android 后端已删除。手机端构建、触摸滚动、`PageSlide`、后台调度和推送接收等基础能力均来自上游。

## 比上游多出的功能

**移动端扩展**

- 交互支持内容延伸到安全区、双指手势、手指拖选、滚动收起键盘、键盘逐帧动画和 `plugins/keyboardbar` 附件栏。
- `plugins/browser` 在应用内打开系统浏览器。`plugins/scanner` 在 iOS 上实时扫描二维码，在 Android 上识别拍照或相册图片中的二维码。
- iOS 支持网络访问预热、指定内置麦克风录音、查看相册最近项目并导出原文件、控制前台通知展示和应用角标。Android 可通过 `plugins/network` 枚举网络接口。
- `push/apns` 供服务端发送 APNs 通知和 Live Activity 更新。

**桌面与通用扩展**

- [desktopcontrol](plugins/desktopcontrol/README.md) 提供 macOS 本机窗口和显示器枚举、截图、键鼠输入、辅助功能对话框操作和隐私遮屏。插件本身不开启网络服务。
- [终端插件](plugins/terminal/README.md) 增加远程固定网格、快照恢复、拖选和原文复制、软键输入、自适应配色及跨硬换行的路径识别。随插件发布的原生库覆盖桌面平台。
- 路由支持读取历史、查询过渡状态和 JSON 持久化。UI 增加迷你趋势图和解码后逐级缩小图片的 `DecodeBitmapSize`。
- 应用可持久化状态、监听首帧、控制启动页过渡，采集帧耗时和堆内存数据。另有异步任务、轮询、缓存、文件共享和时间序列工具。
- `updater.InstallUpdate` 可复用现有更新会话安装指定版本。macOS 可选择保留旧应用包，供仍在运行的后台进程使用。

**当前限制**

语音识别需要应用注册自己的服务。网络路径监听和最后输入时间尚未接入后端。自动化通过 `MYGO_AUTOMATION` 环境变量开启。详见 [FORK.md](FORK.md#当前限制)。

## 与上游的同步策略

- **同一功能两套实现时，以上游为准。** 上游落地了 fork 也有的功能，就删掉 fork 的版本，把调用方（Miya、myclash 及 fork 自身）迁到上游 API，不因为 fork 先做了而保留。上游没有的功能继续保留。
- **定期合并**：`git fetch upstream && git merge --no-ff upstream/main`，冲突按上一条处理；合并后编译桌面、iOS、Android 与下游应用，再快进推送 `main`，从不强推。上游给 `platform` 接口新增的方法要在 iOS/Android 后端补上。
- **合并后人工排查**：git 不会提示“同一功能、无文本冲突”的重叠，需要对照上游本次改动找出来按规则处理，并更新 FORK.md。
- **回馈上游**：通用的修复和功能从 `upstream/main` 上的独立 worktree 提取，剥离移动端代码，以草稿 PR 提交。
- 桌面构建始终保持 `CGO_ENABLED=0`；cgo 只用于移动端。

## 移动端维护

桌面与手机共用 Go 视图。系统权限、选择器、通知等能力由平台宿主或插件提供。新增的移动端功能优先放在独立插件中，例如 `plugins/scanner`、`plugins/browser`。

同步上游时检查共享接口和手机宿主，迁移已由上游提供的功能，并在 [FORK.md](FORK.md) 记录差异。每年系统大版本发布后集中检查弃用的 API 和交互变化。

## 提交到上游的 PR

| PR | 内容 | 状态 |
|---|---|---|
| [#157](https://github.com/egoist/mygo/pull/157) | iOS 原生 UI 与移动端构建工具链 | 已关闭，后续采用上游 #940 |
| [#928](https://github.com/egoist/mygo/pull/928) | macOS 空闲窗口不再唤醒 Go | 已合并 |
| [#1057](https://github.com/egoist/mygo/pull/1057) | Markdown 中 CJK 旁的 `*` / `~` 强调 | 已合并 |
| [#1058](https://github.com/egoist/mygo/pull/1058) | 链接悬停下划线完整穿过下行字母 | 已合并 |
| [#1076](https://github.com/egoist/mygo/pull/1076) | 终端可选的 zsh shell integration | 已关闭，上游在 [#1077](https://github.com/egoist/mygo/pull/1077) 中修改后合入 |
| [#1301](https://github.com/egoist/mygo/pull/1301) | 窗口空闲时释放文本 shaping 缓冲 | 关闭，上游已有等价的 `System.ReleaseShaping` |
| [#1302](https://github.com/egoist/mygo/pull/1302) | 终端识别中文文本中的路径、带引号路径与行列定位 | 已合并 |
| [#1305](https://github.com/egoist/mygo/pull/1305) | 终端同步更新 1 秒后放行 | 已合并 |
| [#1525](https://github.com/egoist/mygo/pull/1525) | 提议将 `plugins/desktopcontrol` 纳入官方插件 | 已关闭。[维护者建议桌面控制独立成包](https://github.com/egoist/mygo/pull/1525#issuecomment-7577772003)，截图另由 [#1785](https://github.com/egoist/mygo/pull/1785) 跟进 |
| [#1530](https://github.com/egoist/mygo/pull/1530) | macOS 原生 popover 跟随应用外观 | 已合并 |
| [#1571](https://github.com/egoist/mygo/pull/1571) | loading 指示器帧率 | 已关闭，已采用上游 [#3251](https://github.com/egoist/mygo/pull/3251) 的 `FrameRate` |
| [#3913](https://github.com/egoist/mygo/pull/3913) | 嵌套在可拖动行内的滑块优先响应横向拖动 | 已合并 |
| [#3914](https://github.com/egoist/mygo/pull/3914) | 补全终端搜索结果末尾宽字符的高亮 | 已合并 |
| [#3915](https://github.com/egoist/mygo/pull/3915) | 在 Markdown 选区菜单追加操作 | 已合并 |
| [#3916](https://github.com/egoist/mygo/pull/3916) | 让组合框选项常驻在布局中 | 已合并 |
| [#3922](https://github.com/egoist/mygo/pull/3922) | 退出中的浮层让出窗口快捷键 | 已合并 |
| [#3924](https://github.com/egoist/mygo/pull/3924) | `Router.Reset` 清空路由器的前进和后退历史 | 已合并 |
| [#3925](https://github.com/egoist/mygo/pull/3925) | `Router.DisableEdgeSwipe` 允许抽屉页面关闭内置边缘滑动返回 | 已合并 |
| [#3926](https://github.com/egoist/mygo/pull/3926) | `Element.AlwaysBounce()` 让短内容沿容器滚动方向回弹或拉伸 | 已合并 |

以上两批共八个 PR 已于 2026-12-17 合入上游并同步到 fork。详见[合并结果和 API 变更](FORK.md#c-上游-pr)。

## 使用本 fork

模块路径仍是 `github.com/egoist/mygo`，在应用的 `go.mod` 里用 `replace` 指向本 fork：

```
replace github.com/egoist/mygo => github.com/daodao97/mygo <version>
```

## 文档

- 框架本身的用法沿用上游文档：[docs/README.md](docs/README.md)，以及 [上游仓库](https://github.com/egoist/mygo)。
- [iOS 与 Android 入门](docs/mobile/README.md)和[移动端构建](docs/mobile/building.md)。
- 架构、线程模型与添加功能的清单：[docs/architecture.md](docs/architecture.md)。

## License

MIT
