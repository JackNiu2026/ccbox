# CCBox 运行时集成说明

本分支从 [CCBox 507f980](https://github.com/JackNiu2026/ccbox/commit/507f980ca2f1f26a857fe26c2b7ac2e6b342a171) 起步，继续使用 1.4.0 和原有应用、安装、数据标识。参考 [gege-tlph/Claude-Cage a2410145](https://github.com/gege-tlph/Claude-Cage/tree/a2410145b66190dae2da225223a2874c53948905) 和 [Lee-xeo/Claude-Cage 9e6cb8c6](https://github.com/Lee-xeo/Claude-Cage/tree/9e6cb8c64b380ae10479b9f672264c1f0e11ca75)。表内的参考路径均相对前者的固定提交。

## 来源和边界

| 功能 | 参考文件或提交 | CCBox 处理与验证 |
| --- | --- | --- |
| 线路测速 | `internal/workbench/proxy_delay_test.go`、`ui/src/proxy-settings.jsx` | `proxy_delay.go` 与 `ui/src/proxy-measure.mjs` 保留单节点调用，单批至多 300 个节点、4 个并发，首批可以先返回部分结果。测试取消、过期订阅、失败分类、复测和排序 |
| 软件包锁 | `internal/cage/apt-bootstrap.sh`、`internal/workbench/setup_progress.go` | `apt-wait.sh` 共用当前脚本内的等待预算。仅对确认的锁冲突重试，保留原来下载进度和退出码。覆盖取消、超时和权限错误 |
| 启动和停止 | `internal/cage/guest-wait-services.py`、`guest-units.sh`、`native-ime-session.sh` | 认证就绪探测、计时脱敏、按需激活编辑器、变更与中断时重载服务，保留 Linux 旧组件路径。套接字激活还参考了 Lee-xeo 方案。测试脚本、模拟探测及冷启动预算 |
| 启动界面 | `ui/src/startup-splash.jsx` | `ui/src/startup-stage.jsx` 在原启动页显示当前阶段，慢响应、错误、锁定和首次设置由工作台冒烟脚本验证。修复恢复历史会话晚到时抢焦点 |
| Windows 共享 | `third_party/sshocker/pkg/reversesshfs/guestlink_windows.go`、`rooted_windows_test.go`、`a827e3434` | 选择性移植，见本仓库 NOTICE 和 `patches/sshocker/0015*`、`0016*`。保留现有共享授权和 Windows 主机侧普通文件形式。无扩展属性卷的行为有模拟用例，不能保证跨卷复制后保留元数据 |
| 并行开发 | `internal/workbench/terminal_worktree.go` 与同名测试 | `terminal_worktree.go`、`cli_channel.py` 绑定已注册的 Git 工作树，重开时复核主仓库和子目录。目录缺失保留历史。用新建的 Git 仓库验证。详见[工作台](guide/workbench.md) |
| 账号浏览器 | `internal/workbench/account_browser.go` 与同名测试 | `account_browser.go`、`browser-account.mjs` 为确认过身份的 Linux 独立账号提供显式选择。管理当前线路和登录窗口生命周期，复核锁定、重入、取消与身份。独立资料仍受同一客机权限约束。详见[账号](guide/accounts.md) |
| 节点导入 | `internal/managedproxy/wireguard_conf.go` | 限定标准配置字段，保留代理核心和联网规则，测试多对端、私钥脱敏和核心配置解析。详见[网络](guide/network.md) |
| 更新 | `internal/appupdate/patch/patch.go`、`patch_update.go` | 重新实现 Windows 官方整包的有界差分，沿用签名和回滚检查，未签名预览包只可手动安装。见[增量更新](windows-delta-updates.md) |
| 显示 | `internal/vm/gpu_display.go`、`desktop/windows/GpuHeads.cs` | 保留 [WebGL2 直绘实验](windows-direct-display.md)，另有 [Windows 本地浏览器 GPU 输出](windows-gpu-display.md) 。支持时自动选择 GPU，否则使用 VNC。已在 GTX 1660 Ti 上验证 Zink 和 D3D12 |
| MCP | `internal/hostbridge/files_wait_test.go` | 沿用已授权浏览器协作入口。在确认时复核文件身份和内容，写入前再次校验项目权限，仅允许独占创建。测试替换、编辑、删除、链接、取消和重复回执 |

其余改动包括 CCBox 本地发现的日志轮转重名和 noVNC 队列偏移问题。保留原 MIT、Apache-2.0 与各依赖许可。noVNC 的修改与新增直绘模块继续按其 MPL-2.0 文件许可提供源码。

## 兼容与回退

- 桌面程序升级只更换主机应用。BoxData、CageData、自定义路径、磁盘、登录和环境身份由既有配置决定。已知的 1.4.0 客机组件摘要可连接，中断状态和未知摘要继续拦截。新增的客机能力需要明确维护组件。不要在新功能不可用时自动重建或重装环境。
- 普通点击、临时登录、原先的双画布和整包更新保留。工作树共用同一 Git 仓库和客机。独立账号浏览器保存客机内网页数据，不为不同账号分配不同代理。第三方登录与 CCBox 订购分开。
- 浏览器工具请求从首次轮询起绑定当前网页授权。更换授权、授权到期或停止协作时，主机尝试在同一会话内按请求编号取消。新版通道也会在授权不符或用户停止会话时取消待处理请求。已运行的旧通道可能仍需等到自身超时，主机在同一终端会拦截它重复返回的上一请求。取消无法撤销已经完成的网页操作或写入。
- 未引入插件市场、第三方安装器、证书信任、指纹改写、额外公网 UDP、局域网开放或其他更新源。官网为 https://ccbox.org/ 。当前版本号与基线一致，未创建发布标签。

## 可重复验证

按根目录 AGENTS.md 使用隔离目录。在 Windows 下以 PowerShell 7 运行，先准备项目锁定的 Go、Node、uv、Python、Git Bash 和前端依赖。浏览器脚本使用 `CAGE_PLAYWRIGHT_MODULE` 与 `CAGE_TEST_BROWSER_PATH` 指定的 Playwright 和 Chromium。浏览器测试使用模拟控制器，原生自检由 CCBox 构建脚本单独执行。

```powershell
./scripts/dev-local.ps1 { npm.cmd --prefix ui run build }
./scripts/dev-local.ps1 -Test {
  node scripts/check-ccbox-brand.mjs
  node scripts/check-version.mjs
  node scripts/check-repository-files.mjs
  npm.cmd --prefix ui run lint
  npm.cmd --prefix ui test
  node ui/scripts/ccbox-integration-smoke.mjs
  node --test internal/cage/browser-account.test.mjs internal/cage/browser-login.test.mjs
  node --test www/scripts/stage-downloads.test.mjs scripts/prepare-release-assets.test.mjs
  go test -count=1 ./internal/appupdate/... ./cmd/ccbox-delta ./cmd/ccbox-license
  go test -count=1 ./internal/diagnostics ./internal/managedproxy ./internal/proxyimport
  go test -count=1 ./internal/cage ./internal/workbench -run "Test(Compatible140Guest|AccountBrowser|Worktree|BrowserAssist|ProxyBatch|CLIChannelCommandFitsWindows|EditorSocketActivation|GuestReadiness)"
  go test -count=1 github.com/lima-vm/sshocker/pkg/reversesshfs -run "Test(CCBox|Rooted|Cloud|IdleShare|WritableName)"
  Push-Location internal/workbench
  try { python -B -m unittest cli_worktree_test browser_assist_test } finally { Pop-Location }
}
```

另可设置 `CCBOX_TEST_ACCOUNT_CHROMIUM` 为独立 Chrome 二进制的位置，执行 `node --test internal/cage/browser-account-live.test.mjs`。测试只在 `tmp/q` 创建临时资料，将授权页导航替换为空白页，使用虚构域名标记对照两份资料的持久性。测试不会使用已安装 CCBox 的用户配置。

## 离线 Debian 客机验收

`TestDebianRuntimeE2E` 使用随包 QEMU 的软件虚拟化、只读 NoCloud 测试盘和临时写入快照。网络只提供受限虚拟网卡，没有主机转发或共享目录。准备 `third_party/lima/templates/_images/debian-13.yaml` 锁定的 amd64 genericcloud 镜像及 `internal/cage/tool-versions.env` 对应的 amd64 code-server Debian 包。测试会核对两份输入的摘要。下面的路径假设已生成 Windows 开发构建，并将两份输入按示例命名放在隔离目录。

```powershell
./scripts/dev-local.ps1 -Test {
  $env:CCBOX_QA_QEMU = (Resolve-Path _output/test-windows/app/resources/runtime/qemu).Path
  $env:CCBOX_QA_DEBIAN = (Resolve-Path _output/qa-debian/debian.qcow2).Path
  $env:CCBOX_QA_EDITOR = (Resolve-Path _output/qa-debian/editor.deb).Path
  go test -tags=e2e -timeout 18m -run "^TestDebianRuntimeE2E$" -count=1 -v ./internal/cage
}
```

测试在临时系统内中断自行创建的测试包并确认 dpkg 恢复，复测 APT 锁等待、配置恢复、登录环境和编辑器双请求首次唤醒、重启及登录。`TestBrowserAssistRevocationOverSSH` 在该客机内以本地 SSH 测试服务运行实际的 Python 会话通道，验证保存获批后更换授权、丢弃迟到结果、下一次快照成功和取消标签查询。网页内容为测试数据，浏览器本身由单独的 Chrome 用例验证。客机载荷 `testdata/debian-runtime.sh` 只供上述测试通过 NoCloud 执行，不能在宿主系统直接运行。此用例抽取生产脚本中的相应部分，不承担整个工作台首次安装或发布升级验收。

另有独立的 Claude Code 工作树实测。仅在装有 Git、Python 和官方 CLI 的可丢弃 Linux 测试客机中运行，限制外部联网。将 `internal/workbench/cli_channel.py` 和 `internal/workbench/cli_worktree_live_test.py` 放在同一目录，以普通测试用户在该目录执行下列命令。脚本使用隔离配置和本地模拟的 Messages API，不需要真实账号。

```bash
CCBOX_TEST_WORKTREE_CLAUDE="$(command -v claude)" python3 -B -m unittest -v cli_worktree_live_test
```

正式发布仍需验证完整 Linux 工作台首次安装、原地维护和实际 Claude 登录。Windows 安装、系统盘回退与跨卷恢复仅在可丢弃运行器执行。分别核验 macOS、Linux、Windows 的原生应用、签名与升级恢复，保留升级前后的配置和磁盘身份比对。
