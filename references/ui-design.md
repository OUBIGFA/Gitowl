# Gitowl 界面设计规范

设计版本：2.2。更新日期：2026-12-04。适用范围：MyGo 原生桌面应用的全部页面、设置中心、弹窗、首次启动、浮层与操作状态。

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

### 4.1 三栏工作台与单层顶栏

```text
+------------------+---------------------------------------------------------------+
| Gitowl (48 DIP)  | project / branch v  工作树       [↻] [↓ 拉取更新 n] [↑ 推送改动 n] |  <- >=680 DIP 合并为单层顶栏
+------------------+-----------------------------------+---------------------------+
| + 打开项目        | [file1] [file2*]             [|]  | [文件改动 n] [历史]        |  <- 44 DIP 对齐标签栏
| v project        +-----------------------------------+---------------------------+
|                  | 路径工具栏 (大纲/源码/保存)         | [−] 选择所有文件           |
| 文件         [🔍] |                                   | [✓] file.md   [修改]  >    |
| [名称|修改时间][↑]|       Markdown / 代码编辑器        | [ ] data.csv  [新增]  >    |
| > docs           |           或文件差异审查           +---------------------------+
|   file.md        |                                   | 摘要输入框 (40 DIP)        |
|                  |                                   | > 说明 (可选)         n/m  |
|                  |                                   | Copilot · 自动 v  [生成][保存] |
+------------------+-----------------------------------+---------------------------+
| [⚙ 设置]         |                                   |                           |
+------------------+-----------------------------------+---------------------------+
```

- **左侧栏（`projectRailWidth = 232 DIP`）**：全高 `colors.rail` 背景，原生可拖拽分隔条，双击复位 `232 DIP`。顶部 `48 DIP` 品牌标题区支持窗口拖拽；下方包含 `+ 打开项目`、项目切换、`文件` 区段（搜索图标右缘与下方排序方向图标右缘垂直对齐）、无外框 `workspaceSegmented` 排序切换（`名称 | 修改时间`）及 `36 DIP` 文件树行；底部由 `1 DIP` `colors.hairline` 分隔并固定 `设置` 入口。
- **单层顶部操作栏（`workspaceTitleBar`）**：高度 `max(48, TitleBar.Height)`，左侧为项目名（`600`）+ `/` 分隔符 + 分支与工作树下拉；当工作区画布扣除系统窗口按钮保留区后宽度 `>= 680 DIP`（覆盖 `1180×760` 与 `1920×1080`），远端同步控件（获取图标 + 拉取/推送计数按钮）直接合并在顶栏右侧，底边仅留一条 `1 DIP` `colors.hairline`。当窄窗口 `< 680 DIP`（如 `900×620`）时，自动回落为两行，避免与系统标题栏按钮冲突或截断文字。
- **中央编辑区与右侧审阅区（共用原生 Split）**：
  - 顶部的 `note-tabs-bar` 与 `review-tabs` 严格保持相同 `44 DIP` 高度、`Padding(0, 0, 8, 0)`、`Margin(0, 0, 12, 0)` 与 `1 DIP` `colors.hairline` 底线，在视觉上贯通两栏。
  - 每个编辑标签和差异标签的右端放置独立关闭按钮，路径工具栏不再放关闭按钮。当前标签始终显示关闭按钮，其他标签在悬停或键盘聚焦时显示；按钮保留布局占位与 `Tab` 可达性，可访问名称包含目标文件路径。关闭非当前标签不切换当前文件；关闭未保存或正在保存的文件仍进入确认流程，取消保留内容，保存成功后才关闭目标标签。点击差异标签标题保持当前差异，点击其关闭按钮才返回编辑器。
  - `workspaceDiffToggle`（`32 × 32 DIP`）右对齐放在 `note-tabs-bar` 末端紧贴中缝，不再孤立悬停在空白区左上角。
  - 空编辑区使用 `emptyStateIcon` 居中提示；切换 `文件改动` / `历史` 不移动中缝分隔条。小窗口右栏保持 `min(344, width × 0.55)` 初值与 `min(300, width × 0.47)` 手动下限。
  - 审阅栏标签行右侧固定提供 `收起编辑器` / `显示编辑器` 图标按钮，可通过键盘访问。收起时编辑区宽度为零，中缝不显示，其控件不进入键盘焦点与可访问树，审阅区占满剩余空间；标签、未保存内容、撤销与原栏宽保留。展开时中缝右侧保留 `16 DIP` 留白；打开文件或差异时恢复编辑器，切换改动与历史不自动展开。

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
| 2.2 | 2026-12-04 | 全客户端参考 GitHalo 工作流：统一操作入口，代码/固定差异/历史版本阅读，分层暂存、补丁架和三方冲突；继续使用共享主题与 MyGo 原生控件，产品差别见 githalo-workflows.md |
| 2.1 | 2026-12-04 | 编辑和差异标签共用带独立关闭按钮的原生标签表面；关闭非当前文件保持当前选择，未保存内容沿用确认与异步保存保护；取消和放弃操作直接更新持久的弹窗状态。 |
| 2.0 | 2026-12-04 | 重做整套原生界面视觉规范：优化浅/深中性表面与 `#CCCCD2`/`#3E3E46` 轻量边界及 `#E0E0E5`/`#2C2C32` 细线（保持品牌深紫不变）；引入静音图标与无外框 `workspaceSegmented`、`workspaceDialogChrome`；合并 1180+ 窗口单层顶栏与 44 DIP 对齐标签栏；改版设置中心为双色分区左右栏布局并同步几何测量；严格执行 4 DIP 控件栅格与跨多轮真图对齐流程。 |
| 1.2 | 2026-11-29 | 文件树和文件打开采用后台读取；加载提示复用原位置与文案，保存等待不阻塞界面，失败保留列表和编辑内容。 |
| 1.1 | 2026-11-28 | 三种语言的 UI 文案移除句末标点，句中句号改用分隔符；保留技术数据和用户原文中的点号，增加文案检查。 |
| 1.0 | 2026-11-28 | 建立正式设计依据；黑白灰配深紫色；统一尺寸与字级；简化历史、草稿和设置分组；明确三栏结构及后续对齐流程。 |
