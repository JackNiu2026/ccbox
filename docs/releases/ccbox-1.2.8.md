# CCBox 1.2.8 本地候选版

供发布验收使用。当前开发版本为 1.2.8，公开下载仍为 1.2.7。Windows 的客户端通知仍指向 1.2.6。新增的发布清单检查没有改变线上通道。

## 使用变化

- 首页仍是单开关。网络放行、完整的本轮检查和工作台就绪同时满足才显示就绪。检查时逐项显示已收到的结果，失败项立即显示。详情可查看提示和复检。耗时基于本次检测开始到最后一项确认的时间，不包含动画，不代表虚拟机运行时间。
- 首次暂停前说明影响。暂停保留环境、文件和终端，停止环境仍单独确认。启动请求和状态轮询设置超时，切到后台减少轮询。
- 同一窗口内，切换线路前保留上次联网的节点编号。切换后未联网且原节点仍在时，可将它们恢复到草稿，仍需确认应用。本次不增加第 7、8、10 项。
- 首次设置继续沿用简洁流程。用系统文件夹选择器查看目标卷空间，下载有有效速度和剩余字节时显示预计分钟数。现有磁盘和自定义存储位置按原身份复用。
- Claude 账号管理支持搜索、隐藏邮箱、使用中标记和新旧会话分配提示。从设置返回后保留原管理页和会话。
- 托盘菜单增加暂停、停止、检查更新和状态提示。Windows 登录启动与最小化可选，首次启用需本机确认。
- 「设置 → 关于」统一检查更新、自动检查开关和版本记录。Linux amd64 可下载、验签后打开系统安装器，最终安装需用户授权。其他平台按已批准的更新通道执行。没有启用静默替换。
- 诊断可预览并复制仅含状态、检测计数的摘要。授权在 7、3、1 天窗口提示续费，沿用激活码和原购买渠道。
- 官网增加版本记录、安装包大小和 SHA-256 复制、售后试算和申请单导出。封号按未使用天数退还 CCBox 服务费。试算不发起支付或退款，订单受理、续费和退款仍由原购买渠道处理。
- 支持按变更范围选择 CI 作业，每周生成 Cage 核心差异清单。创建草稿前仍需独立分支、显式操作和范围校验。详见 [核心同步流程](../ccbox-core-sync.md)。

## 本机验收

| 检查 | 结果 |
| --- | --- |
| 品牌、应用版本、仓库文件和工作流语法 | 通过 |
| 前端 | 235 项通过，ESLint、生产构建通过，主包仍有体积提示 |
| 浏览器模拟 | 启动反馈、线路、关于、更新入口、初始化、账号、页面返回和存储恢复共 8 组通过。模拟原生桥接不验证真实托盘或安装器 |
| 官网 | Astro 39 个文件检查，22 页构建，下载和退款试算、申请单导出通过。生成的通知清单与 1.2.7 已发布快照相同 |
| Windows | 桌面壳 Release 编译，0 错误、0 警告。JDK 21 和 Git Bash 的离线签名与源码清单测试通过 |
| Go | 更新模块、Linux 签名、授权、后端入口及安装恢复测试通过。Linux amd64 与 macOS amd64 更新模块交叉编译通过 |
| 全量测试限制 | 在 Windows 上仍有 16 个 Go 顶层测试未通过。用原版 a175c60 的 Go 文件和 VERSION 覆盖对照，失败名单相同。下方列出具体用例。发布脚本测试初跑 103 通过、2 失败、5 跳过，两个失败用例修复后均通过复测 |

### 待原生复验的用例

下列结果来自 Windows 上的 Git Bash 和临时 Python 环境。包括路径转换、命令行长度、POSIX 文件权限及客机脚本行为，需要在 Linux 和 macOS 上复验。不能据此判定三平台均通过。

- `TestBrowserLanguagePackageMigration`
- `TestBrowserLanguagePreferencesReplaceStaleSelection`
- `TestTailnetBrowserOpenPassesOnlyReturnSignal`
- `TestClaudeDesktopInstallerRejectsUntrustedKey`
- `TestDebianMirrorFailureFallbackAndPreference`
- `TestGitHubCLIInstallAndExistingVersion`
- `TestGeneratedVMPromptMigrationPreservesUserSettings`
- `TestChromiumPrefetchFallsBackButPropagatesCancellation`
- `TestPinnedToolInstallerRejectsWrongHashBeforeInstalling`
- `TestPinnedToolVersionIgnoresFirstRunNotices`
- `TestToolDownloadKeepsPartialAndResumes`
- `TestGuestServiceEntrypointsIncludeToolDownloader`
- `TestMacMediaRejectsUnknownArchitectureBeforeDownloads`
- `TestMacMediaUsesHostDownloaderForEveryPackage`
- `TestIntelMacBindingRejectsBackendAndIdentityChanges`
- `TestIntelMacOSRecoveryKeepsQEMUBackendBeforeBinding`

## 发布前核对

1. 在独立分支执行三平台构建，另选 Intel Mac。分别验证干净安装与从现有版本原位升级，复用原配置、磁盘、BoxData、历史 CageData 以及自定义存储。禁止为了通过升级测试而重建原环境。
2. Windows 使用有效代码签名证书并核验发布者、时间戳和系统信任。离线模拟不认证真实文件。
3. Mac 继续只生成 AppleSilicon 和 Intel 两份 MacSign ZIP。保留可信构建端对应 ZIP 和 SHA256SUMS。外部服务返回 DMG 后，在 macOS 设置 CCBOX_SIGNING_INPUTS 为两份输入及其合并校验清单所在目录，CCBOX_EXPECTED_TEAM 为已核对的 10 位团队标识。运行 `bash scripts/verify-macos-release.sh <发行目录>`。校验归档、应用身份、架构、公证和源文件，比较移除签名后的临时副本。任何无法解释的差异都阻止发布。
4. Linux 按 [签名说明](../ccbox-linux-signing.md) 生成 DEB 和分离签名，实机验证正常安装、签名损坏、旧版本和断网后重试。
5. 按实际文件和批准的通知通道更新 `www/src/data/release.json` 与三种语言的 README。运行 `node www/scripts/hosted-release.mjs` 检查，也可用 `--emit 新目录` 生成待审阅的 catalog.json 与 updates.json。该命令不会上传。静态站点的空推送文件不能覆盖实际更新服务。
