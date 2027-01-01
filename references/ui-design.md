# Gitowl 界面设计规范

设计版本：4.0。更新日期：2027-01-01。适用范围：MyGo 原生桌面应用的全部页面、设置中心、弹窗、首次启动、浮层与操作状态。

本文件是 Gitowl 全部原生 UI 的唯一设计与对齐依据。后续新增页面或调整样式必须先对照本规范，再修改共享主题与共享控件，最后通过真实渲染图复验；禁止按单次需求另起一套风格、配色或控件体系。

共用色彩、字体与尺寸常量位于 [workspace_theme.go](../app/native/workspace_theme.go)，共用界面控件位于 [workspace_ui.go](../app/native/workspace_ui.go)。

## 1. 设计原则

- **克制留白与清晰层级**：用对齐、字号、字重与 4 DIP 栅格留白组织信息；先减框线与容器，再决定是否加一条 1 DIP 细线。禁止大框套小框、嵌套卡片、标语、装饰性副标题或纯解释性文案。
- **九成中性色 + 深紫品牌色**：约九成界面由中性白/灰/黑构成；品牌深紫色（浅色 `#4B3267`、深色可读性适配 `#C5B5DD`）只用于唯一主操作、焦点环、文本选中、少量待同步提示与勾选框。
- **温和图标与明确动作**：常规按钮和导航图标默认使用 `TextMuted`（`#606064` / `#A6A6B0`），避免黑色或高对比实心图标压过文字；主操作使用实心品牌色，危险操作通过明确动作名称和确认说明表达风险。
- **原生能力与业务边界**：全部界面使用 MyGo 原生组件、菜单、分隔条与编辑器；Markdown 使用已登记的 ArcMD。生成说明只填写可审阅草稿，不自动提交或推送；Copilot 仅在首次使用时准备，不阻塞基础离线 Git 功能。

## 2. 色彩与对比度

所有颜色通过 `setWorkspaceTheme` 与 `workspaceColorsFor` / `workspaceHairline` / `workspaceRail` 语义获取，禁止在业务页面硬编码颜色或重新定义边框。

| 语义 | 用途 | 浅色 | 深色 |
| --- | --- | --- | --- |
| 画布 `Background` | 主内容区、设置右栏、弹窗底色 | `#FFFFFF` | `#0C0C0D` |
| 控件表面 `Surface` | 输入框、下拉框、普通按钮、横幅底色 | `#F2F2F4` | `#101011` |
| 侧栏 `rail` | 工作台左侧栏、设置中心左侧导航栏 | `#F8F8F9` | `#171718` |
| 悬停 `SurfaceHover` | 悬停底色、分段控件轨道、状态标签底色 | `#F0F0F3` | `#262628` |
| 按下／选中 `SurfacePressed` | 按下底色、激活标签页与选中导航项 | `#ECECF0` | `#343437` |
| 主文字 `Text` | 标题、正文、按钮与高亮项文字 | `#181818` | `#EDEDEF` |
| 次要文字 `TextMuted` | 次级信息、文件路径、时间戳、默认图标 | `#606064` | `#A6A6B0` |
| 控件边界 `Border` | 输入框、下拉框、分隔条、弹窗外框 | `#CCCCD2` | `#36363A` |
| 区域分隔线 `hairline` | 顶栏、标签栏、列表与底部操作区细线 | `#E0E0E5` | `#28282B` |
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
- **禁止装饰效应**：禁用渐变、霓虹色、彩色状态圆点与多层阴影。工作台与对话框不使用装饰性阴影，对话框用 1 DIP 边线、遮罩和面板色区分。

## 3. 字体、尺寸与 4 DIP 栅格

所有布局尺寸使用随系统缩放的 DIP，以 4 DIP 为基本间距，紧凑工具的内部间距、图标、细线、缩放与文字测量可使用更细步进。

| 项目 | 规范值 | 说明 |
| --- | --- | --- |
| 界面字体 | Windows 中文 `Microsoft YaHei UI`；英文 `Segoe UI, Microsoft YaHei UI`；其他平台 `system-ui` | 保证中英混排目录与草稿一致 |
| 代码字体 | Windows `Consolas, Microsoft YaHei UI`；其他平台 `monospace` | 防止代码差异中文回退为衬线体 |
| 界面正文 textBody | 13 DIP，400 | 随系统文字缩放 |
| 次要信息 textSecondary | 12 DIP | 目录、元数据、状态 |
| 标题 textHeading | 18 DIP，600 | 局部标题 14–16 DIP |
| Markdown | 正文 16 DIP，行高 1.55 | ArcMD 控制标题层级 |
| 控件 | 紧凑 28 DIP，常规和主操作 32 DIP | 登录确认及取消保留 44 DIP |
| 图标 | 常规 14–16 DIP | Solar Linear |
| 圆角 | 内部 4 DIP、控件 6 DIP、对话框 12 DIP | 分栏通边，不套卡片 |

## 4. 页面架构规范

验证窗口基准：最小 `900 × 620 DIP`，常用 `1180 × 760 DIP`，大屏 `1920 × 1080 DIP`。

### 4.1 两层工作台：基础优先，专业随时展开

参考 Claude Code、Codex 桌面端“主任务居中、高级能力按需展开”的做法。一个工作台服务两类用户：只做仓库同步的用户打开即看到“改动 → 保存版本 → 推送/拉取”；专业用户用一个开关展开提交图与 10 个专业页。

- **默认收纳**：首次使用时专业视图收纳。用户的展开或收纳选择保存在窗口偏好 `proWorkbench`，跨重启保留。
- **展开入口**：操作栏右侧 `专业视图` 开关（窄窗只显示图标，提示文字说明展开或收起）；命令面板提供同名命令。从命令面板、侧栏或菜单打开任一提交图/专业页时自动展开。
- **项目总览**：顶部 `项目总览` 是两层共用的首页，全宽显示所有仓库的同步状态，不作为专业页标签。

以本机 GoCut 桌面编辑器的分区和密度为标杆。顶栏与底部操作区通栏，左右工具面板同色，中央画布独立。保留 Gitowl 的品牌色与工作流，不使用视频编辑器素材。

- **左侧栏**：默认 232 DIP，双击分隔条重设为 248 DIP，宽度限制 200–360 DIP，至少为中右栏留 620 DIP。顶部 52 DIP 为图标上、文字下的原生单选组，用下划线标识活动页。基础层提供项目和文件，专业层增加 Git 引用树。项目支持搜索和切换，文件树打开编辑器。
- **顶栏**：至少 52 DIP，按系统预留区布置总览、1–6 个仓库标签、添加、切换仓库、命令面板、设置、获取、拉取和推送。点击标签、项目行或快速切换后，所选仓库立即显示为选中。官方 Git 核实路径后优先恢复最近的改动列表；没有缓存时，状态读取完成即显示列表，其余资料随后补齐。校验前禁止保存版本与改动菜单，提交图等待校验后读取；图尚未返回时显示读取状态，不误报仓库无提交。旧仓库迟到结果不能覆盖当前内容。
- **底部操作栏（40 DIP）**：常驻分支、路径或操作反馈、AI 和专业视图开关。专业层增加工作树与拉取请求菜单、撤销/重做、宽屏快捷分支/暂存/弹出、`工具` 弹出菜单（冲突雷达、分支清理、引用对比、时间轴恢复、自动归并、代码搜索、仓库洞察、仓库维护、编辑与差异）及右栏检视开关。菜单命令打开工作树或拉取请求面板时，即使在基础层也显示其锚点。
- **基础工作台主体**：完整托管 `编辑与差异` 工作台（ArcMD、代码编辑器、并排/统一差异）与右侧 `文件改动 | 历史`、勾选保存的提交草稿。编辑区与右栏分隔条带 `SplitLimits`（编辑区不少于 `38%`，右栏不少于 `min(300, 47%)`），拖过边界时停在边界，记住的右栏宽度与显示一致。
- **专业工作台主体（中央视图 + 右栏检视，共用原生 Split）**：
  - 顶部 `wb-page-tabs` 与 `wb-inspector-header` 严格保持相同 `44 DIP` 高度与 `1 DIP` `colors.hairline` 底线；当处于 `提交图` 页面时，右侧提供提交搜索框、焦点模式（全部提交 / 线性历史 / 隐藏已合并 / 仅当前分支）与刷新按钮。
  - 主页面为多泳道原生绘制提交 DAG（`分支/标签 | 关系图 | 提交信息 | 作者 | 时间 | SHA`，支持 WIP 虚线节点、Gitmoji 渲染、右键提交菜单与随宽度隐藏次级列；窄列最多显示 1 个主标签加 `+N` 避免分支名被截断）。
  - 右侧上下文检视栏使用 `SplitSecond` 记录自身宽度：未拖动时随窗口取 `296 / 356 / 400 DIP`，拖动后保持用户宽度；`SplitLimits` 限定 `280–560 DIP` 且提交图不少于 `340 DIP`，拖过边界停在边界，不回弹到默认值；改变窗口或左栏宽度不重置。双击分隔条恢复默认。画布不足 `620 DIP` 时隐藏检视栏。检视栏按选中对象在 `当前工作区`（真已暂存/未暂存分段、冲突文件入口、右键文件操作菜单、单行 Gitmoji + Conventional 提交标签、实时 50/72 字符校验与 AI 生成）、`提交详情`（本地化文件状态、父提交跳转、直接分支/标签/拣选/还原/软重置）和 `暂存详情`（应用/弹出/丢弃）间切换。
- **工具页签**：支持横向滚动，提交搜索与筛选按钮独立于滚动区。

### 4.2 文件改动、差异与提交区

- **改动列表**：全选行高 `32 DIP`，`include-all` 与列表内逐行复选框左边缘严格垂直对齐。每行 `36 DIP`（非 core 列表保持 `48 DIP`），`6 DIP` 圆角；勾选框决定是否纳入保存，点击行或右侧箭头打开差异审查，两个语义不可合并。文件状态使用无底色的中性文字 `fileStatusPill`，不用彩色状态点。
- **差异审查**：顶部显示主文件名（`600`）、路径、`+n −n` 变更统计、包含勾选、使用 `workspaceSegmented` 的 `并排 | 统一` 切换及 `自动换行`。当窄栏强制单栏且禁用分段开关时，选中项保留 `1 DIP` `t.Border` 轮廓以保持清晰可读。
- **连续阅读**：画布下方的差异操作行使用共享图标按钮提供上下文件、上下改动、查找和保留标签；固定差异/历史版本拥有明确来源，不跟随当前文件选择替换。代码工具栏提供查找和操作菜单，避免在小窗口并排堆放全部命令；底部以轻量文字显示位置、语言与只读版本。
  - 代码编辑沿用 MyGo 的 `F3` / `Shift+F3` 查找下一个/上一个结果；书签使用 `Ctrl+F2` 切换与 `F2` 跳转，不抢占查找键。历史版本标签中的历史和作者查询继承该标签的提交来源。
- **全局操作与冲突**：侧栏底部“全部操作”及 `Ctrl+Shift+P` 打开原生搜索列表。三方冲突窗口显示共同基础、当前/传入来源和独立结果编辑器，变基使用目标/重放标签；主要操作仅为“保存并标记已解决”，取消或关闭不会悄悄保存结果。
- **提交草稿**：细线分隔文件与草稿，摘要和主操作 32 DIP，说明可折叠。生成只填入草稿，保存与推送沿用用户设置。

### 4.3 历史记录

- **日期分组**：轻量日期标题（`12 DIP`，`600`，`TextMuted`），不可选中且不占用方向键提交焦点。
- **连续阅读流**：记录与检视栏同色，选中用面板底色混合 6% 主文字色，高对比保留轮廓。
- **历史轨道**：底部横向浏览当前仓库已加载的前 32 条提交，不触发后台读取。点击单条定位右栏并展开文件，多选或重排时禁用，切仓待确认时不显示旧轨道。完整历史和分页仍在右栏。
- **记录内部层级**：`14 DIP` 摘要（`600`）→ 原生姓名缩写头像与作者/时间/同步状态 → 可展开说明 → 折叠在记录内的文件数、`+n −n`、标签（待推送标签用品牌色）与一键复制 SHA；点击文件数在当前记录内展开 `36 DIP` 文件行，不新建嵌套卡片。

### 4.4 设置中心、原生弹窗与首次启动

- **双色分区设置中心（`Preferences` 与 `RepositorySettings`）**：
  - 参照现代桌面设置标准布局，移除旧式顶部通栏标题与额外框线，采用左右通高双栏：
  - **导航和内容**：左栏用面板色，右栏用画布色。选中分类使用原生按钮高亮，右上角关闭操作与页标题同行。仅显示一次页标题，底部操作右对齐，不在标题和页脚叠加边线。
  - **布局测量同步**：`native_preferences_layout.go` 中的 `measurePreferencesWithin` 必须与 `native_dialog_view.go` 的真实内边距与栏宽严格一致，确保在 `900 × 620` 最小窗口和 `1.5×` 缩放下不出现页内滚动条或按钮遮挡。
- **普通表单弹窗与首次启动**：使用共享对话框。首次启动以 264 DIP 分步左栏和右侧操作区显示，保留跳过登录、本地工作以及协议链接。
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
| [githuttbr_shell_view.go](../app/native/githuttbr_shell_view.go)、[githuttbr_sidebar_view.go](../app/native/githuttbr_sidebar_view.go)、[githuttbr_graph_view.go](../app/native/githuttbr_graph_view.go) | 多仓标签栏、分层操作栏与 `专业视图` 开关、`项目 / Git / 文件` 侧栏、多泳道提交 DAG 渲染与状态栏 |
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
2. **4 DIP 与标点核对**：按第 3 节核对尺寸与控件密度；确认新增文案不含句末标点与句号。
3. **多维真实渲染检查**：设置 `GITOWL_NATIVE_UI_ARTIFACTS` 到已忽略的本地目录，生成并目视检查 **浅色 / 深色**、**简中 / 繁中 / 英文**、**900×620 / 1180×760 / 1920×1080** 的真实渲染截图（含工作台、编辑标签页、差异、历史、设置与弹窗）。
4. **交互与几何校验**：确认最小窗口和 `1.5×` 文字缩放下设置页无滚动条、提交/保存按钮不被挤出或遮挡、`Tab`/方向键可到达所有隐藏上下文操作，且顶栏控件不侵入系统标题栏按钮区。
5. **完整测试与本地构建**：
   - 局部检查：`python tools/test_go_kernel.py --package . --run "TestDesignSystem|TestContextAction|TestPreferences|TestNativeDialog|TestChangesAndReviewLayout|TestHistoryPageLayout|TestSettingsNavigationIcons|TestNotebookEditorAndTabsLayout"`
   - 完整验收：`npm run test:kernel`、`npm run test:repo`、`npm run check:repo`、`npm run check:native-locales`、`npm run build:native`

## 变更记录

| 版本 | 日期 | 决定 |
| --- | --- | --- |
| 4.0 | 2027-01-01 | 整窗工作台、差异导航、历史轨道、工具和设置共用紧凑布局 |
| 3.1 | 2026-12-07 | 两层工作台：默认收纳提交图与 10 个专业页，基础层只保留改动、保存、历史、拉取/推送与 `项目 | 文件` 侧栏；`专业视图` 开关与命令面板随时展开并记住选择，打开专业页自动展开；项目总览改为两层共用首页；检视栏与编辑区分隔条改用 `SplitSecond`/`SplitLimits`，拖过边界停住、不回弹、不漂移；切换仓库时所选标签立即显示选中。 |
| 3.0 | 2026-12-07 | 参考 `StarleyDev/githuttbr` 彻底重构原生工作台：升级 MyGo v0.11.1，引入双层多仓顶栏、`Git / 文件` 侧栏、多泳道提交 DAG、真已暂存/未暂存检视与 10 个专业工具页，完整保留深紫品牌主题、4 DIP 栅格与 `编辑与差异` ArcMD/代码工作台。 |
| 2.2 | 2026-12-04 | 全客户端参考 GitHalo 工作流：统一操作入口，代码/固定差异/历史版本阅读，分层暂存、补丁架和三方冲突；继续使用共享主题与 MyGo 原生控件，产品差别见 githalo-workflows.md |
| 2.1 | 2026-12-04 | 编辑和差异标签共用带独立关闭按钮的原生标签表面；关闭非当前文件保持当前选择，未保存内容沿用确认与异步保存保护；取消和放弃操作直接更新持久的弹窗状态。 |
| 2.0 | 2026-12-04 | 重做整套原生界面视觉规范：优化浅/深中性表面与 `#CCCCD2`/`#36363A` 轻量边界及 `#E0E0E5`/`#28282B` 细线（保持品牌深紫不变）；引入静音图标与无外框 `workspaceSegmented`、`workspaceDialogChrome`；合并 1180+ 窗口单层顶栏与 44 DIP 对齐标签栏；改版设置中心为双色分区左右栏布局并同步几何测量；严格执行 4 DIP 控件栅格与跨多轮真图对齐流程。 |
| 1.2 | 2026-11-29 | 文件树和文件打开采用后台读取；加载提示复用原位置与文案，保存等待不阻塞界面，失败保留列表和编辑内容。 |
| 1.1 | 2026-11-28 | 三种语言的 UI 文案移除句末标点，句中句号改用分隔符；保留技术数据和用户原文中的点号，增加文案检查。 |
| 1.0 | 2026-11-28 | 建立正式设计依据；黑白灰配深紫色；统一尺寸与字级；简化历史、草稿和设置分组；明确三栏结构及后续对齐流程。 |
