# CCBox 的 Claude 记忆与对话备份可行性

核验基线为 `8abb825`，分支为 `feature/claude-memory-backup`。本阶段只增加离线验证工具和报告。没有启用自动采集、触发账号导出、改写虚拟机或改动界面。

**建议先实现 Claude Code 本地备份，再接收用户通过官方入口导出的聊天记忆。** 当原账号已无法登录时，仍可离线读取事先保存的材料。能否在另一账号使用记忆导入功能取决于目标账号的权限，导入不会重建原会话列表。

## 哪些数据可以带走

| 来源 | 可以保存的内容 | 证据与限制 |
| --- | --- | --- |
| Claude 网页和 Desktop 普通聊天 | 新版可导出 Markdown 记忆 ZIP，旧版可查看并复制已有记忆 | [官方记忆导入导出说明](https://support.claude.com/en/articles/12123587-import-and-export-your-memory-from-claude)要求启用记忆并允许导出。未找到面向普通账号、可供 CCBox 每次关闭时静默拉取最新记忆的公开接口。 |
| 网页和 Desktop 的账号数据 | 在“设置 → 隐私”请求对话和账号数据，通过邮件下载 | [官方账号数据导出说明](https://support.claude.com/en/articles/9450526-export-your-claude-data)要求登录下载，链接生成后 24 小时到期。部分聊天可能分包，长工具结果可能截短，不含上传的原文件。应在账号可用时下载并保存每个分包。 |
| 本地 Claude Code 会话 | 按会话保存原始 JSONL，可另行生成可读文本 | [目录说明](https://code.claude.com/docs/en/claude-directory)列出 `projects/<项目>/<会话>.jsonl`，另有子代理和大工具结果目录。`history.jsonl` 主要保存输入历史。普通 CLI 会话默认存在清理周期，不能把运行目录当成永久备份。 |
| Claude Code 项目记忆 | 保存 `memory/MEMORY.md` 及相关主题笔记 | [项目记忆说明](https://code.claude.com/docs/en/memory)区分持久笔记和会话上下文。多次会话可以更新同一份笔记，一次对话也可能没有写入任何记忆。 |

Claude Code 文档还列出了 Desktop 和 Cowork 写入的会话记录及其[保留规则](https://code.claude.com/docs/en/data-usage)。这支持继续验证客户端本地记录，不能据此推断每一条普通网页聊天都会在客机产生对应的 JSONL。没有确认普通聊天可依赖的逐会话本地文件格式。浏览器资料目录或 Desktop 缓存不能作为可跨账号恢复的依据。

### 实际看到的网页和客户端行为

- 在宿主机 Chrome 的已登录网页中，“设置 → 您的 Claude → 记忆”显示“根据对话历史生成记忆”已开启、“暂无记忆”和“导入”。该开关文案对应官方列出的旧版体验。页面未显示记忆导出按钮，不能仅据此判断是套餐或空记忆导致。
- “设置 → 隐私”能看到“导出数据”。检查的一个侧栏对话菜单没有单条导出选项。没有打开私人聊天、请求邮件、下载账号数据或更改设置。
- Windows 上已注册 Claude Desktop，启动尝试后没有可检查的窗口。CCBox 客机内的 Desktop 也没有做登录实测。[客户端启动脚本](../internal/cage/claude-desktop-instance-open.sh)区分实例数据目录，仍需确认实际导出的去向。
- [浏览器下载模块](../internal/cage/browser-agent.mjs)和 [Linux Desktop 下载模块](../internal/cage/desktop-downloads.py)可作为文件接收位置。现有测试只覆盖通用下载行为，尚未证明两端都能接收官方记忆 ZIP。

## 两种云端开发

**CCBox 自建 SSH / VPS** 的 Claude Code 在服务器运行。按[部署说明](guide/cloud.md)和[容器生命周期代码](../internal/containerenv/worker.go)，文件随远端持久环境保留。已有模拟连接测试验证客户端断开时不会发出停止或挂起请求。若服务仍在运行，关窗后还能产生新记录。建议在服务器定期制作加密快照，存放在工作容器外，重连后按授权同步到本机并校验。界面应分别显示“服务器已保存”和“本机已同步”。本地虚拟机冷迁移不会自动带走服务器文件。本次未在真实 VPS 验证持久化和断线补传。

**Anthropic 托管的 Claude Code 云会话** 可以在本地关机后继续。按[云端会话交接说明](https://code.claude.com/docs/en/claude-code-on-the-web)，在仍有访问权时使用同一 Claude 账号，在对应仓库中运行 `claude --teleport <session-id>`，确认会话加载后再用 [`/export 文件名`](https://code.claude.com/docs/en/commands) 导出当前对话文本。代码另用 Git 分支保存，未提交的文件要单独核对。该路径不能证明远端全部项目记忆、工具附件或整个运行环境已复制到本地。本次未运行真实云会话。

## 本地验证与可复现步骤

在仓库根目录用 Python 3.12 运行，无需 Claude 账号。默认在临时目录构造数据，调用仓库的[账号与记忆逻辑](../internal/cage/claude-account.py)和[会话读取逻辑](../internal/workbench/cli_channel.py)。模拟非 Git 项目，不读取上级项目设置。

```powershell
python -X utf8 -IB scripts/verify-claude-memory.py
node scripts/check-ccbox-brand.mjs
node --test internal/cage/browser-downloads.test.mjs
go test ./internal/remotehost -run '^TestManagerGenerationAndDisconnectDoNotStopServer$' -count=1
```

| 已执行检查 | 结果 |
| --- | --- |
| 300 轮合成对话 | 原始文件保留 600 条消息，CCBox 会话视图只返回最后 256 轮。直接从视图备份会丢失开头 44 轮。 |
| 两个账号和不同项目 | 相同会话 ID 在不同配置目录中读取到各自的内容。默认同项目共享记忆，不同项目分开，显式设置的 `autoMemoryDirectory` 生效。 |
| 同名 Markdown 文件合并 | 目标笔记保留，来源笔记另存，索引链接指向新文件。只验证了文件合并逻辑。 |
| 合成 ZIP | 非空 Markdown 通过，空文件、越界路径、纯 JSON 和 CRC 损坏样本被拒绝。另测命令行三种输入，原包未改变，没有解压或打印内容。 |
| 相关回归 | 6 项新增检查、3 项原会话测试、1 项原记忆合并测试、6 项浏览器下载测试、1 项模拟远程断开测试及品牌检查通过。Linux Desktop 下载测试在 Windows 上导入 `pwd` 失败，未执行用例。 |

有已脱敏的官方记忆包时，可在本地进行只读结构检查。

```powershell
python -X utf8 -IB scripts/verify-claude-memory.py --memory-zip "D:\Backups\memory.zip"
```

工具只报告非空 UTF-8 Markdown 文件数或通用错误，不解压到磁盘，不联网。探测上限为压缩包 40 MiB、声明解压总量 32 MiB、2048 个条目，仅支持存储和 Deflate。这些是工具限制。通过只表示结构可读，无法验证来源、记忆完整性或官方导入兼容性。账号数据包不能用此检查判定成功与否。

## 关闭时备份的实现边界

1. **运行中增量保存。** 在实际运行 Claude Code 的环境内，按环境、账号配置、项目、会话定位原文件。默认配置在 `~/.claude`，其他配置按 CCBox 的 `config_directory` 解析。共享项目记忆独立去重。自定义目录需授权，避免跟随链接越界。只同步写完的记录，文件截短或轮换时保留旧版本。
2. **关闭时补存。** [Windows 窗口关闭逻辑](../desktop/windows/MainWindow.cs)通常隐藏到托盘。关窗触发一次限时补存，退出和停止环境前也检查，失败留待重试。不能只等进程退出。关闭只归档已经落地的官方导出文件，未产生新文件时显示上次成功时间，不能把空结果记为新备份。
3. **存放和恢复。** 本地虚拟机的快照应加密保存到宿主机选定位置，密钥和恢复方式独立于 Claude 登录。会话可能含源代码或密钥，默认排除登录文件、令牌、Cookie 和浏览器资料。文件恢复先预览冲突，保留双方版本。聊天记忆经用户审阅后按官方入口粘贴文本，由 Claude 重新提取，可能有遗漏。保留原始副本供离线查阅。
4. **发布前实测。** 用非敏感测试账号创建一条可识别的记忆和一段无关对话。在网页与客机 Desktop 分别核对导出文件能否包含该记忆、是否进入下载模块、手动导入后能否重新查看。用真实 CLI 验证两次会话、关窗后继续写入和离线恢复。自建服务器再覆盖断网重连，托管云会话再核验交接前后首尾消息。完成这些验证前，不承诺所有端都能随关窗自动导出。
