# GitHalo 参考重构与验证范围

Gitowl 的全部工作流以 GitHalo 0.8.6（`7c81e7128d0e1441f29522a2a0266d003e84b39a`）为参考重新核查。实现继续使用 MyGo、同进程 Go 后台和官方 Git。来源文件、校验值与许可见 [githalo.json](../third_party/githalo.json)。

这里记录可核查的采用结果与产品差异，不宣称与 GitHalo 全部功能等价，也不引用其 macOS 测量作为 Gitowl 的 Windows 性能结果。

## 工作流与采用方式

| 范围 | Gitowl 的处理 | 主要实现 |
| --- | --- | --- |
| 仓库与项目 | 仓库显示名称、多分组，分组不改变账户绑定；显式扫描嵌套仓库并确认导入；批量获取更新最多并行两个仓库，失败分别报告，不切换仓库或覆盖草稿 | `native_repositories.go`、`native_project_groups.go` |
| 操作入口 | 原生菜单、工具栏与“全部操作”共用派发；`Ctrl+Shift+P` 搜索全部操作；编辑命令作用于当前可见内容；拉取改用 `Ctrl+Alt+P`，文件过滤改用 `Ctrl+Shift+L` | `workbench_actions.go`、`native_menu.go` |
| 代码编辑 | MyGo 原生查找、替换、定位、换行、撤销和 Git 行边栏；书签通过共享缓冲区的原生位置跟随编辑与撤销；单块回退留在缓冲区，保存才写入文件 | `notebook_editor.go`、`notebook.go` |
| 标签与保存 | 标签内关闭，未保存确认；工作文件、只读提交版本与固定差异各有身份；重新加载期间的新编辑不会被旧读取覆盖 | `notebook_view.go`、`workbench_diff.go` |
| 差异阅读 | 上下文件、上下改动、查找；固定差异标签保留自己的原生状态；并排/统一、自动换行、上下文展开和部分行操作继续共用原有 Git 行身份；修正空白选项名称不匹配 | `workbench_diff.go`、`native_workspace_view.go`、`native_line_selection.go` |
| 文件历史与作者 | 固定提交的文件历史、原始版本和逐行作者读取；跟随重命名确定历史路径；读取不会修改当前仓库历史选择与草稿 | `native_file_inspection.go`、`gitcli/inspect.go` |
| 保存版本与 AI | 保留“包含到保存版本”的选择语义，生成只填写可审阅草稿；不把勾选偷偷改成立即暂存，也不自动推送；沿用 hooks、签名、LFS、原暂存保护和中断恢复 | `native_commit.go`、`gitcli/partial.go`、`gitcli/recovery.go` |
| 分支与同步 | 明确拉取策略、合并策略、变基、跟踪分支和安全重置；表单绑定原仓库/HEAD/分支/操作状态；切换后旧表单不能写入新目标 | `native_git_operations.go`、`native_form_target.go` |
| 工作树 | 已有创建/切换基础上增加锁定、解锁和安全移除入口；确认时重新检查锁定与归属，工作树有本地改动则拒绝；目录通过回收站处理，仅移除目标登记，不清理其他离线工作树 | `native_git_operations.go` |
| Stash | 完整记录列表，以 SHA 选中；工作区、暂存区、未跟踪三层分别查看；恢复保留记录，恢复并移除仅在成功后移除；修正 literal pathspec 对 Git 内部清理的干扰 | `native_stash.go`、`gitcli/stash.go` |
| 独立补丁架 | 保存所选完整文件，工作区/暂存区分别保存二进制补丁和校验，保存时显式禁用彩色输出及外部差异程序；可保留本地或保存后清理；预览、恢复并保留、移入回收站；不操作 `refs/stash` | `native_shelf.go`、`gitcli/shelf.go` |
| 交互式变基 | 从选中祖先提交生成明确范围；允许重排、pick/drop/fixup/squash，拒绝任意命令、重复或漏掉提交；交给官方 Git 执行；冲突后继续/跳过/中止仍基于真实状态 | `native_rebase.go`、`gitcli/rebase.go` |
| 冲突解决 | 读取索引第 1/2/3 阶段，显示共同基础、当前、传入及可编辑结果；变基时使用相应来源标签；保存前复核阶段对象和工作文件原始字节；未保存结果关闭需确认 | `notebook_conflict.go`、`native_conflict_editor.go`、`gitcli/conflict.go` |
| 账户与凭据 | 保留 Gitowl 明确的仓库账户绑定、系统凭据库与既有 SSH/Git helper；分组和全局操作不推测账户身份 | `native_accounts.go`、`native_git_credentials.go` |
| 网络、供应商与设置 | 继续使用 MyGo 系统代理和共用 HTTP 客户端，不另建代理状态；保留供应商稳定 ID、模型逐项启用与选择校验；Copilot 按需准备；三语言、主题及用户配置继续持久化 | `native_http.go`、`native_providers.go`、`native_preferences.go` |
| 图片、迁移与打包 | 图片比较/解码、SQLite、旧格式资料迁移和运行时校验沿用现有成熟实现；基础包仍不引入 Node/Electron/GPUI；本地构建再校验源码树 | `native_media.go`、`native_store.go`、`native_legacy.go`、`build-native.ps1` |

表内无目录前缀的 Go 文件位于 `app/native/` 或 `app/native/internal/backend/`；`gitcli/` 位于 `app/native/internal/gitcli/`。

## 当前明确的差别

- Gitowl 保留三栏工作台及现有品牌规范，未移植 GitHalo 的 GPUI 自绘提交图、连接带或差异标尺
- 逐行作者使用独立只读版本标签，历史文件读取每次最多 100 条；代码编辑和版本内容上限保持 8 MiB
- 多提交差异仍要求连续范围；非连续选择不会伪称为净差异
- 交互式变基当前接受线性历史的 pick/drop/fixup/squash 和重排；未提供 reword 自定义消息，含合并提交的范围会明确拒绝
- 原生三方结果编辑限可完整解码的普通文本文件；二进制、符号链接、子模块冲突仍需外部 Git 工具处理，可通过原有解决标记继续流程
- 批量获取不弹出多仓库交错的认证对话框；需要重新登录的仓库报告失败，单仓库获取继续使用原有交互式认证
- 未增加公开自动更新源、代码签名或远端发布，当前交付为固定本地测试安装器

## 验证方式

新增测试使用真实 Git 仓库验证目标绑定、旧 Stash/三层内容、补丁架的工作区与暂存区版本、交互式变基、冲突外部改动保护、重命名历史、分组持久化、批量获取失败隔离和嵌套仓库确认。界面测试直接构建生产 MyGo 控件，检查菜单派发、查找焦点、书签与撤销、标签关闭、三语言/深浅主题/小窗口及弹窗操作。

后续三轮复核补充了彩色 Git 配置下的补丁恢复、空文件、离线工作树登记与确认期间锁定、F3 查找与书签快捷键、旧版本历史来源、未修改文件的提交处重命名路径、Stash 重命名预览，以及 CRLF/diff3 残留冲突标记的回归。旧版本标签的查询始终继承其固定提交；Stash 重命名同时传入旧路径与新路径；冲突结果保存前拒绝未清除的上述标记。

完整验证与固定安装器依照 [原生安装器说明](native-installer.md)。每轮测试与源码绑定，不将条件跳过或离屏渲染计为已安装应用的生命周期验收。
