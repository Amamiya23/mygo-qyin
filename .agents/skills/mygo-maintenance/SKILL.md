---
name: mygo-maintenance
description: 维护使用 github.com/egoist/mygo 的 MyGo 1.x 应用。适用于依赖升级，以及涉及保留式视图、信号、输入、动画或渲染的原生界面改动。
---

# MyGo 1.x 维护

先在 `go.mod` 中确认项目锁定的 MyGo 版本。如果项目使用 vendor，以 `vendor/github.com/egoist/mygo` 为准核对实际编译的代码和本地补丁。查阅上游文档时，在模块下载后运行 `go list -mod=mod -m -f '{{.Dir}}' github.com/egoist/mygo` 定位对应版本，从 `ui/doc.go` 和相关 API 注释读起。升级依赖时，查阅目标版本的发布说明和迁移指南。以下原生界面规则适用于使用 `ui.View` 的部分。

## 视图、状态与元素标识

- 原生视图是一个 `func()`，用于挂载保留式元素树。在视图或其回调中用 `ui.Current()` 获取窗口上下文。在 `Children` 或控制视图结构的绑定回调中创建子元素。组件函数体中的普通 `if`、循环和信号读取只在挂载时执行。
- 将会变化的文本、样式和控件属性绑定到信号或读取信号的函数。用 `ui.NewMemo` 计算共享的派生值，用 `ui.Show` 按条件挂载或卸载子元素，用 `ui.For` 渲染有稳定键的集合，用 `ui.DynamicOn` 在特定键变化时重建子树。元素能保持挂载时，优先绑定属性。
- `ui.Element` 在挂载期间保持有效。可在事件处理器中捕获它，也可用 `.Ref(&el)` 在同一窗口的其他位置引用它。元素可能已卸载时，用 `Valid()` 检查。元素引用和控件状态按窗口保存。布局完成后，根据交互需要在处理器中用 `Bounds()` 读取绘制坐标，或用 `LayoutBounds()` 读取布局坐标。
- 为重复元素以及传给 `ui.For` 或 `ui.List` 的数据项使用稳定的键。在创建子元素前为容器调用 `.Key(...)`。由应用状态驱动焦点时，用 `.FocusBind(signal, value)` 将不同控件的唯一值绑定到同一个信号。
- 菜单开关、悬停和拖动等临时状态由控件持有，只更新相关绑定。发布现有普通 Go 模型的变化时，复用 Lilt 的 `viewRevision()` 和 `refreshView()`。

## 输入、异步任务与绘制

- 用 `.OnClick`、`.OnChange` 和 `.OnSubmit` 处理操作，根据作用域用 `.OnShortcut` 或 `ui.Shortcut` 注册快捷键。将输入控件绑定到信号。`OnChange` 响应用户编辑，也需要跟踪应用写入时，用属性绑定或 `ui.Watch`。
- 在事件处理器、`ui.Watch` 的 `apply` 回调或主线程更新中写入信号。属性绑定、派生值和 `Watch` 的 `compute` 回调保持只读。`ui.Effect` 可以跟踪信号并请求重绘。用 `ui.OnCleanup` 释放视图分支持有的订阅或取消定时器。
- 把耗时工作放到后台，通过 `Window.Update` 或 `Context.Post` 在主线程发布结果。使用 `Context.Post` 时，在启动后台任务前从 UI 线程捕获上下文。丢弃已过期请求的结果。`Invalidate` 只请求重绘，绑定所用的状态需要显式发布。
- 绘制回调中的读取不会建立信号订阅。在绘制时用 `Peek()` 读取，在事件处理器或跟踪相关信号的 `ui.Effect` 中调用 `el.Repaint()`。自绘动画仅在尚未结束时调用 `p.RepaintNext()`。常规过渡优先使用 `ui.Animate` 和响应式动画值。需要跟随主题的颜色，应使用响应式绑定或随主题变化的样式值。

## 回归案例

- **侧栏悬停。** Lilt 只绘制一个共享的滑动背景。各行的悬停样式只改变前景，避免目标行抢先亮起。测试时快速划过多行，确认动画结束后停止请求新帧。参见 `internal/app/ui_quiet_hover.go` 和 `TestQuietHoverSidebarGlide`。
- **账户菜单。** 用菜单自己的信号维护开合状态。使用 `PopoverBase` 时，给承载内容的面板设置退场动画，让文字、图标和背景一起退场。用鼠标打开时，菜单项初始均无高亮。用键盘打开或按方向键时应能聚焦菜单项，按 Escape 应能关闭菜单。参见 `internal/app/ui_account.go` 和 `TestAccountMenu`。

## 验证

- 用 `ui.NewTester` 复现交互问题，覆盖受影响的鼠标和键盘操作、条件卸载后重新挂载，以及界面稳定后是否还请求新帧。用项目的 `NM_FRAMES` 测试或原生窗口查看视觉变化。改动主题时检查切换效果，改动动画时检查开合过程中的中间帧。
- 运行定向回归测试、`go tool mygo vet .` 和 `CGO_ENABLED=0 go test ./...`。升级依赖时，对照锁定版本的源码检查迁移后的绑定、元素标识、焦点、主题切换和过渡生命周期。验证任务涉及的平台构建，并说明哪些平台只做了交叉编译。
