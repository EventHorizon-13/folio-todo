# 拾页待办 Folio · 0.1.1
只做待办，不开浏览器壳。Windows 10/11 x64 原生 Win32 桌面软件；单个 EXE，无管理员权限、账户、收费套餐或常驻后台服务。每位销售一个列表；第一版不做看板。

## 开始使用
1. 解压整个 Windows 包，运行 **Folio.exe**。软件没有代码签名；请先核对随交付提供的 SHA-256，遵守公司电脑的安装策略。
2. 左边点 **＋ 新建列表**（Ctrl+L），输入销售姓名。按 **Ctrl+K** 输入部分姓名，按回车切到第一个匹配结果。可以输完整姓名或用鼠标选中具体人。筛选不会悄悄改变当前收件人；右侧大标题始终显示实际列表。
3. **Ctrl+N** 输入任务，回车保存。双击任务编辑标题、所属列表、备注、截止日期、提醒时间、标签和步骤；按 Ctrl+D 标为完成或恢复。任务菜单可归档，也可在同列表归档视图取回。并没有硬删除按钮。收件箱或任意列表可在“列表”菜单重命名。

## 手动检查并安装新版
帮助 → 检查更新（Ctrl+U）。仅从 [官方发布页](https://github.com/EventHorizon-13/folio-todo/releases) 获取稳定版，不自动联网查更新。先确认版本和大小，再下载；底部显示实收字节和百分比。安装助手独立显示实际步骤（退出、校验备份、替换、验证新版窗口）。不要求管理员权限，安装目录必须可写且程序须叫 Folio.exe。
更新只替换一个 EXE，绝不解压下载的归档、不改数据或同步配置。正式版须发布同名原始文件 Folio-Windows-x64.exe，且 GitHub 资产元数据必须提供 SHA-256；不满足即拒绝安装。验证依赖官方仓库及 GitHub 的 TLS 和摘要，并非独立的发布者签名。启动验证失败时尝试还原，若文件被锁，错误框会给出备份路径。旧的 0.1.0 没有此功能，首次须手动更换程序。配套导出脚本不随 EXE 自更新，需要时从正式发布包另取。

## 把旧待办搬进来
先用**新目录下的备份**试导几个列表。导入时先看到任务/列表数、已存在数，再点确认；导入不会修改源文件或旧账户。重复导入具有同一源 ID 的任务会跳过，并非持续镜像，也不会更新已经导入的任务。

- **Microsoft To Do / E5 工作账户**：Windows PowerShell 7 或 5.1 中安装微软官方模块（不需安装整个 Graph SDK）：`Install-Module Microsoft.Graph.Authentication -Scope CurrentUser`。在解压目录运行 `.\tools\Export-MicrosoftTodo.ps1`。按微软设备登录提示确认你自己的工作账号；仅申请 `Tasks.Read` 委派权限。若组织限制该官方应用，让租户管理员批准；支持 `-ClientId` 指定你获准使用的公共客户端。个人账号可用 `-TenantId consumers`。不要把验证码给别人。导出成功后将生成的 Microsoft-Todo-时间.json 选入 **文件 → 导入**。如果 PowerShell 的执行策略不允许，遵守组织策略，不要关闭系统防护。
- **保留范围**：逐页读取列表、任务（包括已完成）、每项的步骤。备注（HTML 按原文）、标签、重要程度、完成/到期/提醒时间及时区会保存；Graph 的原始任务对象保留在记录中。此工具不导出邮件、Planner 看板、文件附件内容或外部链接目标；重复规则不会自动运行；提醒时间只展示/保存，本版本没有到点通知。不要用本软件代替 Microsoft 365 全租户备份。
- **AbstractSpoon ToDoList (.tdl)**：支持 XML 的 UTF-8 与带 BOM UTF-16，读取列表、任务、上下级关系（父任务标签）、完成、日期、备注等；不原样复刻层级/自定义控件。使用同一项目名和源 ID 的不同文件会视为同源，导入预览可发现重复；原始副本留在本机。
- **todo.txt**：支持 `+项目`、`@标签`、`due:YYYY-MM-DD`、完成与优先级。首个项目作为列表。无稳定 ID 的 TXT 按原始行/同名列表/重复序号去重。
- **CSV**：UTF-8 或 UTF-16（带 BOM）；示例见 examples。识别 title/标题、list/列表、notes/备注、due/截止日期、done/状态等。无 ID 的 CSV 根据同列表内同名任务出现次序去重。Todoist CSV 中非任务行计作跳过，不会把分区当任务。
- **备份/恢复**：文件 → 导出完整备份，选一个**不存在的新文件**。JSON 含本工作区的所有任务及历史（含归档与冲突），不含同步凭据；在新工作区导入即可恢复，已有数据不会被清空。上传给别人前须自行确认内容。导入文件上限 150 MiB；超大 E5 导出可分列表处理。若需要连同全部原始迁移文件一起备份，另拷贝数据目录的 imports/。
- Graph 官方接口：[Microsoft To Do](https://learn.microsoft.com/graph/api/resources/todo-overview?view=graph-rest-1.0) · [任务结构](https://learn.microsoft.com/graph/api/resources/todotask?view=graph-rest-1.0) · [步骤](https://learn.microsoft.com/graph/api/todotask-list-checklistitems?view=graph-rest-1.0)。

## 云同步 / OpenList
可以完全不用云。若要多台电脑同步，在每台电脑的“同步 → 设置 OpenList / WebDAV”填**同一个自己可读写的专用目录**，例如 `https://你的域名/dav/工作待办`。先在 OpenList 新建父目录；给专用普通账号授予该目录的写入、WebDAV 读取和 WebDAV 管理（写入）权限。仅能列目录不够，缺管理权限会在建立同步目录时返回 HTTP 403；普通 WebDAV 同理。首次成功创建其下的 folio-events-v1/，此后只读写其内自己的 JSON，绝不会扫描个人网盘其他内容。不走 OpenList 私有 API。后台每 2 分钟检查一次，也可 Ctrl+R；软件退出后不同步。
- 离线可照常工作。同步失败会在底部写明原因；恢复连接后重试。要求服务器支持 PROPFIND 深度 1、MKCOL、GET、PUT；远端用 HTTPS，禁止跟随重定向（某些重定向到外部 CDN 的存储不兼容，请换可直读的挂载）。
- 每次修改追加带校验的不可变历史记录，不按“最新时间”覆盖；上传后完整读回验证。同一任务两端离线编辑，会保留两份版本并标记冲突。在任务菜单选择“合并冲突：采用选中版本”。归档与编辑冲突时，归档版本在归档视图，另一版本仍在常规视图。列表重命名并发可能显示两个同 ID 列表名称，均可访问同一组任务。不要广泛共享远端写权限；历史记录明文可读，校验仅防损坏，不是端到端加密。服务端账户本身可能有配额，本软件没有调用额度或订阅。
- 同步用户名和密码使用 Windows 当前用户的 DPAPI 保存，**不上传**。清空服务器地址可停用同步/删除本机凭据。任务明文在 %LOCALAPPDATA%\FolioTodo，包括 events/ 和原样导入副本 imports/。请自行备份并保护 Windows 账户与磁盘。工作区也可用 FOLIO_HOME 环境变量指定。**不要让 OneDrive/网盘客户端直接同步整个本地工作目录。**
- 为保留历史，此版不自动清理旧版本；长期高频编辑会增加磁盘/云端文件数，增量同步每次列出目录。该工具面向个人/小组而非企业大规模并发。

## 开源与构建
源代码按 MPL-2.0 提供；三方代码保留各自许可证。无需购买编译依赖。基于 JamesClonk/go-todotxt 的实际解析、项目与完成逻辑，上层新建销售列表、Win32 前端和 WebDAV 同步。界面使用 BSD 许可 Walk 原生 Win32 控件，已从所附 UI 代码剔除 WebView 控件及其消息路由。**没有 Electron、WebView2、浏览器组件或 Qt 运行时**。见 THIRD-PARTY.md。
Windows x64 + Go 1.24.4 或相应兼容版本，在源码根目录运行 build.ps1（vendored 离线构建，不要重新 go mod vendor，否则会覆盖已剪裁的 Walk）。运行 go test ./internal/... 进行数据与同步回归；tools/Smoke-Windows.ps1 是 Windows 图形交互测试，使用临时合成数据目录，不读取真实账户。

## 发布维护
普通 push 仅编译、验收、打包，不发布。发布者在 GitHub Actions 手动选择 “Publish verified stable release”，输入与代码一致的 vX.Y.Z 及 PUBLISH，才会重新完整验收并上传正式 Release（原始 EXE、可运行 ZIP、对应 MPL 源码 ZIP、SHA256SUMS）。
