# Gitowl 界面设计规范

设计版本：3.0。更新日期：2026-12-07。适用范围：MyGo 原生桌面应用的全部页面、设置中心、弹窗、首次启动、浮层与操作状态。

本文件是 Gitowl 全部原生 UI 的唯一设计与对齐依据。后续新增页面或调整样式必须先对照本规范，再修改共享主题与共享控件，最后通过真实渲染图复验；禁止按单次需求另起一套风格、配色或控件体系。

共用色彩、字体与尺寸常量位于 [workspace_theme.go](../app/native/workspace_theme.go)，共用界面控件位于 [workspace_ui.go](../app/native/workspace_ui.go)。

## 1. 设计原则

- **克制留白与清晰层级**：用对齐、字号、字重与 4 DIP 栅格留白组织信息；先减框线与容器，再决定是否加一条 1 DIP 细线。禁止大框套小框、嵌套卡片、标语、装饰性副标题或纯解释性文案。
- **九成中性色 + 深紫品牌色**：约九成界面由中性白/灰/黑构成；品牌深紫色（浅色 `#4B3267`、深色可读性适配 `#C5B5DD`）只用于唯一主操作、焦点环、文本选中、少量待同步提示与勾选框。
- **温和图标与明确动作**：常规按钮和导航图标默认使用 `TextMuted`（`#6A6A6A` / `#A6A6B0`），避免黑色或高对比实心图标压过文字；主操作使用实心品牌色，危险操作通过明确动作名称和确认说明表达风险。
- **原生能力与业务边界**：全部界面使用 MyGo 原生组件、菜单、分隔条与编辑器；Markdown 使用已登记的 ArcMD。生成说明只填写可审阅草稿，不自动提交或推送；Copilot 仅在首次使用时准备，不阻塞基础离线 Git 功能。

## 2. 色彩与对比度

所有颜色通过 `setWorkspaceTheme` 与 `workspaceColorsFor` / `workspaceHairline` / `workspaceRail` 语义获取，禁止在业务页面硬编码颜色或重新定义边框。

| 语义 | 用途 | 浅色 | 深色 |
| --- | --- | --- | --- |
| 画布 `Background` | 主内容区、设置右栏、弹窗底色 | `#FFFFFF` | `#19191B` |
| 控件表面 `Surface` | 输入框、下拉框、普通按钮、横幅底色 | `#FAFAFB` | `#222226` |
| 侧栏 `rail` | 工作台左侧栏、设置中心左侧导航栏 | `#F7F7F8` | `#131315` |
| 悬停 `SurfaceHover` | 悬停底色、分段控件轨道、状态标签底色 | `#F0F0F3` | `#2B2B30` |
| 按下／选中 `SurfacePressed` | 按下底色、激活标签页与选中导航项 | `#ECECF0` | `#34343A` |
| 主文字 `Text` | 标题、正文、按钮与高亮项文字 | `#181818` | `#EDEDEF` |
| 次要文字 `TextMuted` | 次级信息、文件路径、时间戳、默认图标 | `#6A6A6A` | `#A6A6B0` |
| 控件边界 `Border` | 输入框、下拉框、分隔条、弹窗外框 | `#CCCCD2` | `#3E3E46` |
| 区域分隔线 `hairline` | 顶栏、标签栏、列表与底部操作区细线 | `#E0E0E5` | `#2C2C32` |
| 品牌／主操作 `Accent` | 主按钮、选中复选框、待同步按钮文字 | `#4B3267` | `#C5B5DD` |
| 主操作悬停 `AccentHover` | 主按钮悬停填充 | `#5C417A` | `#D6C9E7` |
| 主操作按下 `AccentPressed` | 主按钮按下填充 | `#39234F` | `#B4A2D0` |
| 主操作文字 `AccentText` | 主按钮文字 | `#FFFFFF` | `#251B32` |
| 焦点 `Focus` | 原生焦点环 | `#6B4B8C` | `#C5B5DD` |
| 危险／删除 `Danger` | 错误提示、危险操作、差异删除行 | `#A23434` | `#EFB0B0` |
| 警告 `Warning` | 操作进行中提示、冲突提醒 | `#795B22` | `#D8BD87` |
| 成功／新增 `Success` | 差异新增行、新增统计 | `#32623F` | `#A0C6AA` |
| 滚动条 `Scrollbar` | 原生滚动条滑块 | `#8E8E96`（55%） | `#8E8E96`（55%） |

约束规则：

- **对比度下限**：`Text` 与 `TextMuted` 在 `Background`、`Surface`、`rail`、`SurfaceHover`、`SurfacePressed` 五种表面上均不得低于 `4.5:1`；`AccentText` 在 `Accent`、`AccentHover`、`AccentPressed` 上均不得低于 `4.5:1`（由 `design_system_test.go` 自动校验）。
- **禁止极端灰阶**：浅色模式禁止使用过浅且难以辨认的边界或文字（如 `#F5F5F5`、`#E8E8E8`），也禁止退回过重的线框色（如 `#949494` / `#767676`）。
- **高对比模式**：`Preferences().HighContrast` 为真时交由 MyGo 系统高对比配色处理，`workspaceColorsFor` 同步回退到 `t.Surface`、`t.SurfacePressed` 与 `t.Border`。
- **禁止装饰效应**：禁用渐变、霓虹色、彩色状态圆点与多层阴影。常规区域无阴影；模态弹窗通过 `workspaceDialogChrome` 仅施加一层极淡阴影（浅色 `0 8 24 rgba(0,0,0,0.12)`，深色 `0 8 24 rgba(0,0,0,0.36)`）。

## 3. 字体、尺寸与 4 DIP 栅格

所有布局尺寸使用随系统缩放的 DIP，并且**必须严格取 `4 DIP` 的整数倍**（1 DIP 细线、窗口标题栏系统预留区域与实际文本测量宽度除外）。

| 项目 | 规范值 | 说明 |
| --- | --- | --- |
| 界面字体 | Windows 中文 `Microsoft YaHei UI`；英文 `Segoe UI, Microsoft YaHei UI`；其他平台 `system-ui` | 保证中英混排目录与草稿一致 |
| 代码字体 | Windows `Consolas, Microsoft YaHei UI`；其他平台 `monospace` | 防止代码差异中文回退为衬线体 |
| 正文 `textBody` | `15 DIP`，字重 `400` | 随系统 `TextScale` 缩放 |
| 次要信息 `textSecondary` | `14 DIP`，字重 `400` | 不使用 `12`/`13 DIP` 挤压信息 |
| 页面／弹窗标题 `textHeading` | `24 DIP`，字重 `600` | 用于设置页面、独立对话框主标题 |
| 局部标题与激活项 | `15–16 DIP`，字重 `500` 或 `600` | 侧栏标题、提交摘要、激活标签页使用 `600` |
| Markdown 正文 | 基础 `16 DIP`（`t.Rem(16/15)`），行高 `1.55` | 标题层级由 ArcMD 控制 |
| 间距步进 | `4 DIP`（常用 `4 / 8 / 12 / 16 / 20 / 24 / 32`） | 组内小、组间大 |
| 控件高度 | 紧凑 `32`（`compactHeight`）、常规 `36`（`controlHeight`）、表单与主操作 `40`（`actionHeight`） | 禁止使用 `26 / 28 / 34 / 38` 等非 4 倍数高度 |
| 图标尺寸 | 常规控件 `16 DIP`，空状态图标 `28 DIP` | 使用已登记的 Solar Linear 图标 |
| 圆角 | 按钮/输入/标签/行选择 `8 DIP`（`radiusControl` / `radiusInner` / `radiusPill`）；弹窗/浮层 `16 DIP`（`radiusSurface`） | 无外框布局区域不加圆角 |

## 4. 页面架构规范

验证窗口基准：最小 `900 × 620 DIP`，常用 `1180 × 760 DIP`，大屏 `1920 × 1080 DIP`。

### 4.1 Git-First 工作台与双层顶栏

```text
+------------------+------------------------------------------------------------------------+
| Gitowl      [总览]| [项目总览] [repo-a 4] [repo-b] [+]        [快速切换仓库] [🔍]   [-][□][×] | <- 48 DIP 多仓标签栏
+------------------+------------------------------------------------------------------------+
| [Git | 文件]     | branch v  工作树  [←][↗][↻] [↓ 拉取 1] [↑ 推送 2]  [工具]          [◫]  | <- 44 DIP Git 操作栏
| [筛选所有分组]    +---------------------------------------------+--------------------------+
| v 本地分支    5 + | [提交图] [编辑与差异]    [搜索提交] [全部 v][↻]| 当前工作区            [×] | <- 36 DIP 对齐子标签/检视头
|   * main   ↑2 ↓1 | 分支/标签   关系图   提交信息    作者    时间  | 已暂存改动 2    全部取消  |
|   > feature   2  | [当前工作区] ○     2 已暂存 · 2 未暂存        |  M lake-district.md      |
| > 远端分支    1  | [main] +1   ◉━╮   ✨ Merge feature/...  林清 | 未暂存改动 2    全部暂存  |
| > 标签        2 +| [feature/..]│ ●   feat(graph): ...           +--------------------------+
| > 暂存记录    1 +| [v1.0.0]    ●     chore(init): ...           | ✨ feat fix refactor ... |
|                  |                                             | 摘要输入框 (40 DIP) 8/72  |
|                  |                                             | > 说明 (可选)  [ ] 修订   |
|                  |                                             | Copilot · 自动 v  [生成]  |
| [🔍 命令面板] [⚙]|                                             |              [保存版本 v] |
+------------------+---------------------------------------------+--------------------------+
| /path/to/repo                                                                 main  AI    | <- 32 DIP 状态栏
+-------------------------------------------------------------------------------------------+
```

- **左侧栏（`workbenchRailWidth = 248 DIP`，兼容 `projectRailWidth = 232 DIP`）**：全高 `colors.rail` 背景，原生可拖拽分隔条；顶部 `48 DIP` 品牌标题区支持窗口拖拽并提供总览快捷入口；中部提供 `Git | 文件` 分段切换与统一区段筛选框，`Git` 视图树形展示本地分支（按 `/` 分组）、远端分支、标签、暂存记录、工作树与子模块，`文件` 视图复用原有文件树与排序控件；底部固定 `命令面板` 与 `设置` 入口。
- **双层顶部栏（`githuttbrRepoTabBar` + `githuttbrActionToolbar`）**：
  - 第一层（`48 DIP`）：`项目总览` 入口、多仓库标签页（按可用宽度自适应 `2/3/6` 个上限并保留系统标题栏右侧 `138 DIP` 安全区）、`打开项目`、`快速切换仓库`（`Ctrl+J`）与 `命令面板`（`Ctrl+K`）。
  - 第二层（`44 DIP`）：分支与工作树菜单、撤销/重做、获取/拉取/推送、宽屏快捷分支/暂存/弹出、`工具` 弹出菜单（涵盖总览、冲突雷达、分支清理、引用对比、时间轴恢复、自动归并、代码搜索、仓库洞察、仓库维护、编辑与差异）及右栏检视开关。
- **中央视图与右栏上下文检视区（共用原生 Split）**：
  - 顶部 `wb-page-tabs` 与 `wb-inspector-header` 严格保持相同 `36 DIP` 高度与 `1 DIP` `colors.hairline` 底线；当处于 `提交图` 页面时，右侧提供提交搜索框、焦点模式（全部提交 / 线性历史 / 隐藏已合并 / 仅当前分支）与刷新按钮。
  - 主页面为多泳道原生绘制提交 DAG（`分支/标签 | 关系图 | 提交信息 | 作者 | 时间 | SHA`，支持 WIP 虚线节点、Gitmoji 渲染、右键提交菜单与随宽度隐藏次级列；窄列最多显示 1 个主标签加 `+N` 避免分支名被截断）。
  - 切入 `编辑与差异` 标签页时，完整托管原生 ArcMD Markdown 编辑器、代码编辑器、并排/统一差异审查与历史时间轴，保留全部标签关闭、收起编辑器与未保存保护规则。
  - 右侧上下文检视栏默认宽度随窗口自适应（窄窗 `296 DIP`、常规 `356 DIP`、宽屏 `400 DIP`），按选中对象在 `当前工作区`（真已暂存/未暂存分段、冲突文件入口、右键文件操作菜单、单行 Gitmoji + Conventional 提交标签、实时 50/72 字符校验与 AI 生成）、`提交详情`（本地化文件状态、父提交跳转、直接分支/标签/拣选/还原/软重置）和 `暂存详情`（应用/弹出/丢弃）间切换。
- **底部状态栏（`32 DIP`）**：显示当前仓库路径、进行中的合并/变基状态标签、操作结果提示、当前分支与 AI 供应商快捷入口。

### 4.2 文件改动、差异与提交区

- **改动列表**：全选行高 `36 DIP`，`include-all` 与列表内逐行复选框左边缘严格垂直对齐。每行 `44 DIP`（非 core 列表保持 `48 DIP`），`8 DIP` 圆角；勾选框决定是否纳入保存，点击行或右侧箭头打开差异审查，两个语义不可合并。文件状态使用中性浅底 `fileStatusPill`，不用彩色状态点。
- **差异审查**：顶部显示主文件名（`600`）、路径、`+n −n` 变更统计、包含勾选、使用 `workspaceSegmented` 的 `并排 | 统一` 切换及 `自动换行`。当窄栏强制单栏且禁用分段开关时，选中项保留 `1 DIP` `t.Border` 轮廓以保持清晰可读。
- **连续阅读**：差异操作行使用共享 `32 DIP` 图标按钮提供上下文件、上下改动、查找和保留标签；固定差异/历史版本拥有明确来源，不跟随当前文件选择替换。代码工具栏提供查找和操作菜单，避免在小窗口并排堆放全部命令；底部以轻量文字显示位置、语言与只读版本。
  - 代码编辑沿用 MyGo 的 `F3` / `Shift+F3` 查找下一个/上一个结果；书签使用 `Ctrl+F2` 切换与 `F2` 跳转，不抢占查找键。历史版本标签中的历史和作者查询继承该标签的提交来源。
- **全局操作与冲突**：侧栏底部“全部操作”及 `Ctrl+Shift+P` 打开原生搜索列表。三方冲突窗口显示共同基础、当前/传入来源和独立结果编辑器，变基使用目标/重放标签；主要操作仅为“保存并标记已解决”，取消或关闭不会悄悄保存结果。
- **提交草稿**：顶部用一条 `colors.hairline` 与文件列表分隔，外侧不再套卡片。摘要输入框 `40 DIP`，`说明 (可选)` 折叠触发器 `32 DIP`，底部左侧为生成来源与模型选择，右侧为次要 `生成说明` 与唯一实心品牌紫主操作 `保存版本`（`40 DIP`，`600`）。

### 4.3 历史记录

- **日期分组**：轻量日期标题（`14 DIP`，`600`，`TextMuted`），不可选中且不占用方向键提交焦点。
- **连续阅读流**：提交记录与画布共用 `Background`，不给每条记录加卡片框线；选中记录使用画布向主文字混合 `4.5%`（深色模式使用 `Surface`）的中性底色，高对比模式保留 `1 DIP` 轮廓。
- **记录内部层级**：`16 DIP` 摘要（`600`）→ 原生姓名缩写头像与作者/时间/同步状态 → 可展开说明 → 折叠在记录内的文件数、`+n −n`、标签（待推送标签用品牌色）与一键复制 SHA；点击文件数在当前记录内展开 `36 DIP` 文件行，不新建嵌套卡片。

### 4.4 设置中心、原生弹窗与首次启动

- **双色分区设置中心（`Preferences` 与 `RepositorySettings`）**：
  - 参照现代桌面设置标准布局，移除旧式顶部通栏标题与额外框线，采用左右通高双栏：
  - **左侧导航栏**：全高 `colors.rail` 背景 + 右侧 `1 DIP` `colors.hairline` 边线，最小宽度 `148 DIP`（随最长分类文字自动加宽），顶部放置 `18 DIP / 600` 侧栏标题（如 `设置`），下方为 `36 DIP` 带 `16 DIP` `TextMuted` 图标的分类按钮，选中项使用 `colors.selected`。
  - **右侧内容区**：`Background` 纯净画布，右上角固定 `36 × 36 DIP` 关闭图标按钮；主区域 `Padding(8, 24, 20, 24)`，页面标题 `24 DIP / 600`，分组标题 `15 DIP / 600` 依靠 `24 DIP` 留白区分，不使用分组框线卡片。底部操作栏以 `1 DIP` `colors.hairline` 分隔，右对齐放置 `取消` 与唯一品牌紫 `保存`（`40 DIP`）。
  - **布局测量同步**：`native_preferences_layout.go` 中的 `measurePreferencesWithin` 必须与 `native_dialog_view.go` 的真实内边距与栏宽严格一致，确保在 `900 × 620` 最小窗口和 `1.5×` 缩放下不出现页内滚动条或按钮遮挡。
- **普通表单弹窗与首次启动**：使用 `workspaceDialogChrome`（`16 DIP` 圆角 + 单层淡阴影 + `1 DIP` `t.Border`）和 `colors.hairline` 分隔线；`onboarding_view.go` 保留 `232 DIP` 左侧步骤栏、清晰操作层级与 `colors.hairline` 页脚线，不添加宣传插画。
- **工作区错误**：读取、同步或文件操作失败时自动打开原生错误弹窗，使用共享弹窗外观与标题层级。完整原文放在可选择复制的只读滚动区，弹窗不超过窗口宽度的 `94%` 和高度的 `90%`，关闭按钮始终可见。关闭后保留紧凑的 `错误详情` 入口，同一错误不因界面刷新反复弹出；新失败重新提示，不自动重试操作。

## 5. 交互状态、动效与文案

- **状态表现**：次要按钮平时透明，悬停 `SurfaceHover`、按下 `SurfacePressed`；禁用控件使用原生 `Disabled` 并保留无障碍状态。上下文辅助动作（如文件树刷新、编辑器关闭按钮）通过 `revealContextAction` 保持布局占位与键盘 `Tab` 可达性，仅在容器悬停或聚焦时显现。
- **菜单与动效**：菜单使用 MyGo 原生菜单与弹窗；若新增自定义多级菜单须同时具备开启延时、关闭延时与安全三角区。动效仅用于展开/过渡，时长 `150–250 ms`、`linear` 或 `ease-out` 并遵守系统减少动态效果设置。
- **文案与本地化**：
  - 简繁中文与英文整套切换，一次仅显示当前语言；生成语言独立设置。
  - **严格禁止在 UI 文案（按钮、菜单、提示、占位、加载状态、可访问名称）中使用句末标点或中英文句号**，也不以省略号结尾；句中分隔使用逗号、分号或换行。网址、文件名、版本号、代码、用户内容与外部原始诊断中的点号保留；Markdown 编辑器内部示例内容不清理。

## 6. 共享组件与代码落点

| 共享入口 | 所有权与职责 |
| --- | --- |
| [workspace_theme.go](../app/native/workspace_theme.go) | `setWorkspaceTheme`、`workspaceColorsFor`、`workspaceHairline`、`workspaceRail`、`workspaceDiffTheme`、`workspaceDestructiveText` |
| [workspace_ui.go](../app/native/workspace_ui.go) | `quietSurface`、`quietButton`、`iconButton`、`workspaceSegmented`、`workspaceDialogChrome`、`revealContextAction`、`changeStats`、`fileStatusPill`、`taskTitle`、`workspaceDiffSeparatorWithActions` |
| [githuttbr_shell_view.go](../app/native/githuttbr_shell_view.go)、[githuttbr_sidebar_view.go](../app/native/githuttbr_sidebar_view.go)、[githuttbr_graph_view.go](../app/native/githuttbr_graph_view.go) | 双层顶栏、`Git / 文件` 侧栏、多泳道提交 DAG 渲染与状态栏 |
| [githuttbr_inspector.go](../app/native/githuttbr_inspector.go)、[githuttbr_pages_view.go](../app/native/githuttbr_pages_view.go)、[githuttbr_overlays.go](../app/native/githuttbr_overlays.go) | 上下文检视栏、专业工具页（总览/雷达/清理/对比/时间轴/归并/搜索/洞察/维护/编辑）与 `Ctrl+K` / `Ctrl+J` 浮层 |
| [view.go](../app/native/view.go)、[notebook_view.go](../app/native/notebook_view.go) | 三栏结构、单层顶栏/窄窗回退、左侧栏文件树与编辑器标签栏 |
| [native_shell_view.go](../app/native/native_shell_view.go)、[native_workspace_view.go](../app/native/native_workspace_view.go) | `tintedSurface`、远端同步控件、分支与工作树浮层、过滤与横幅 |
| [native_workspace_files.go](../app/native/native_workspace_files.go)、[native_workspace_history.go](../app/native/native_workspace_history.go)、[commit_view.go](../app/native/commit_view.go) | 改动列表、连续历史流、提交草稿与生成/保存区 |
| [native_dialog_view.go](../app/native/native_dialog_view.go)、[native_preferences_layout.go](../app/native/native_preferences_layout.go)、[native_preferences_view.go](../app/native/native_preferences_view.go) | 双色分区设置中心、几何测量、原生分组表单 |
| [generation_view.go](../app/native/generation_view.go)、[generation_settings_view.go](../app/native/generation_settings_view.go)、[onboarding_view.go](../app/native/onboarding_view.go) | `workspaceSelect`、供应商/模型管理、首次启动与登录弹窗 |
| `app/native/locales/` | 三语言目录（改生成源后重新生成，不手改生成产物） |

## 7. 新界面与改版对齐清单

每次新增或调整原生 UI，必须按以下清单逐项核对并保留本地渲染对比截图：

1. **查表复用**：先对照第 2–4 节与第 6 节复用已有主题函数与共享控件，不新建第二套按钮、分段开关或分隔线颜色。
2. **4 DIP 与标点核对**：确认所有新增高度、内边距、外边距和间距为 `4 DIP` 整数倍；确认新增文案不含句末标点与句号。
3. **多维真实渲染检查**：设置 `GITOWL_NATIVE_UI_ARTIFACTS` 到已忽略的本地目录，生成并目视检查 **浅色 / 深色**、**简中 / 繁中 / 英文**、**900×620 / 1180×760 / 1920×1080** 的真实渲染截图（含工作台、编辑标签页、差异、历史、设置与弹窗）。
4. **交互与几何校验**：确认最小窗口和 `1.5×` 文字缩放下设置页无滚动条、提交/保存按钮不被挤出或遮挡、`Tab`/方向键可到达所有隐藏上下文操作，且顶栏控件不侵入系统标题栏按钮区。
5. **完整测试与本地构建**：
   - 局部检查：`python tools/test_go_kernel.py --package . --run "TestDesignSystem|TestContextAction|TestPreferences|TestNativeDialog|TestChangesAndReviewLayout|TestHistoryPageLayout|TestSettingsNavigationIcons|TestNotebookEditorAndTabsLayout"`
   - 完整验收：`npm run test:kernel`、`npm run test:repo`、`npm run check:repo`、`npm run check:native-locales`、`npm run build:native`

## 变更记录

| 版本 | 日期 | 决定 |
| --- | --- | --- |
| 3.0 | 2026-12-07 | 参考 `StarleyDev/githuttbr` 彻底重构原生工作台：升级 MyGo v0.11.1，引入双层多仓顶栏、`Git / 文件` 侧栏、多泳道提交 DAG、真已暂存/未暂存检视与 10 个专业工具页，完整保留深紫品牌主题、4 DIP 栅格与 `编辑与差异` ArcMD/代码工作台。 |
| 2.2 | 2026-12-04 | 全客户端参考 GitHalo 工作流：统一操作入口，代码/固定差异/历史版本阅读，分层暂存、补丁架和三方冲突；继续使用共享主题与 MyGo 原生控件，产品差别见 githalo-workflows.md |
| 2.1 | 2026-12-04 | 编辑和差异标签共用带独立关闭按钮的原生标签表面；关闭非当前文件保持当前选择，未保存内容沿用确认与异步保存保护；取消和放弃操作直接更新持久的弹窗状态。 |
| 2.0 | 2026-12-04 | 重做整套原生界面视觉规范：优化浅/深中性表面与 `#CCCCD2`/`#3E3E46` 轻量边界及 `#E0E0E5`/`#2C2C32` 细线（保持品牌深紫不变）；引入静音图标与无外框 `workspaceSegmented`、`workspaceDialogChrome`；合并 1180+ 窗口单层顶栏与 44 DIP 对齐标签栏；改版设置中心为双色分区左右栏布局并同步几何测量；严格执行 4 DIP 控件栅格与跨多轮真图对齐流程。 |
| 1.2 | 2026-11-29 | 文件树和文件打开采用后台读取；加载提示复用原位置与文案，保存等待不阻塞界面，失败保留列表和编辑内容。 |
| 1.1 | 2026-11-28 | 三种语言的 UI 文案移除句末标点，句中句号改用分隔符；保留技术数据和用户原文中的点号，增加文案检查。 |
| 1.0 | 2026-11-28 | 建立正式设计依据；黑白灰配深紫色；统一尺寸与字级；简化历史、草稿和设置分组；明确三栏结构及后续对齐流程。 |
