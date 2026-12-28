# CCBox 核心同步手册

CCBox 以本仓库为准。Cage 的发布标签用来发现增量，按功能移植和验收。上游文件名相同也不代表可以直接覆盖。保留仓库 LICENSE 中 Claude Cage contributors 和 Sylvain Zimmer 的 MIT 许可及署名。

## 额外参考分支

从 CCBox 1.4.0 基线开始的逐项适配见 [Cage lite 功能对照和回归说明](ccbox-runtime-integration.md)。此项独立记录，不改变下述 Lee-xeo 同步起点或周检规则。

## 本轮移植范围

- CCBox 起点为 1.2.2 的 `ee2241a522952179cd0968168bae5666a8152527`，保留已有的休眠唤醒、启动和目录共享修复。
- 上游参考 [Claude-Cage v0.2.6](https://github.com/Lee-xeo/Claude-Cage/tree/b41757fc1be76133ceec25cb75b6af043a332558)。`upstreamCommit` 记录增量比较起点，仅适用于已审过的范围。它不表示历史差异都已移植。
- 代码对应关系见 [同步清单](../scripts/ccbox-sync.json)。`files` 是 CCBox 可审阅的具体路径，`sourceMap` 记录不同名文件的对应关系。报告不会复制源文件。

| 领域 | 本轮处理 | 保留的 CCBox 行为 |
| --- | --- | --- |
| managedproxy | 按内容校验后复用解析结果，重新检查本机地址，逐个核对 WireGuard 端点，拒绝歧义字段，优化 Hyper-V 网卡选择 | 保留现有订阅、节点选择、联网授权和界面 |
| vm、workbench | 区分宿主机代理连接和配置失败，读取本次启动的普通日志文件，保留 QEMU 加载错误 | 前端仍读取原有错误字段，错误提示文字会更具体 |
| cage | GPT 布局先只读校验，写入或替换镜像前检查取消 | 保留原有备份、回滚流程和磁盘标识 |
| host | 参考上游 durable，Unix 系统在发布私有文件后同步目录，兼容不支持目录同步的文件系统 | 保留 Windows 原有文件写入和权限机制 |
| diagnostics | 区分 SSH 主机指纹提示和敏感 PEM 块 | 保留私钥脱敏 |

未覆盖的历史差异单独建任务，例如容器内存不足时的重启恢复、Unix 孤立虚拟机进程的退出、客户机配置和工具版本。涉及账号选择、联网策略、授权、远程连接或界面联动的变更需单独评估。要补历史差异，使用较早的明确提交作为 `--from` 重跑报告，并对照 CCBox 现状审阅。

## 保护范围

默认拒绝修改清单外的全部文件。尤其保护 `ui/`、`internal/ui/`、`www/`、桌面和移动端、图标、安装包、签名、发布工作流、版本号、授权和升级服务。官网套餐及封号后按未使用天数退还 CCBox 服务费的规则保持原样。

兼容标识包括 `cage`、`ccBox.install-id`、`org.ccbox.desktop`、`BoxData`、`CageData` 和 `/etc/claude-cage`。保持已有 profile、自定义目录、磁盘、安装标识和设置。桌面升级不触发客户机更新、重置或重建环境。上游如果需要新字段，在 CCBox 后端适配，保留旧路由、JSON 结构、默认值、错误语义及原有交互。

## 每次 Cage 发布后的操作

1. **固定版本并生成报告。** 在 GitHub Actions 的 **CCBox core review** 选择可信的 CCBox 主分支，输入新稳定标签及发布提交的 40 位 SHA。工作流校验新旧标签指向，只取 Git 对象，生成 `cage-review.json`，不执行上游安装脚本，不推送、合并或发布。首次启用时先把同步工具及工作流独立合入默认分支，再提交核心改动。
2. **按功能审阅。** `reviewed` 表示路径以前审过，仍需看改动内容。按依赖查阅 `manual` 中的新文件、测试和配套修复。`protected` 只作参考。删除和重命名需检查调用方，不能机械删除本地文件。新路径或规则需先走独立的策略审阅，避免代码与权限一起扩大。
3. **在独立分支移植。** 从已更新且干净的 CCBox main 建立 `codex/ccbox-sync-版本号`。先写能复现问题的回归测试，再以最小改动适配本地代码。每个功能注明上游 SHA、涉及路径、跳过内容、兼容性和验证结果。避免直接合并上游分支、整目录覆盖或照搬安装器。
4. **验收后合并。** 对 main 的上述命名 PR 会使用目标分支中的检查脚本和清单检查合并结果。建议将范围检查和现有三平台 CI 作为合并门槛。这个命名约束只覆盖约定的同步分支。改名或普通产品分支需要人工确认范围。
5. **单独更新基线。** 将尚未移植的变更和原因记入审阅记录。只有验收完成后，才在另一个策略变更中更新 `upstreamTag`、`upstreamCommit` 和映射。下一轮的 `--base` 始终取本轮分支创建时的 CCBox 提交，不要填 Cage 提交或当前功能分支的 HEAD。
6. **发布与回退。** 发布沿用 CCBox 的既有构建和审批流程。需要回退时仅 revert 对应的核心功能提交，必要时恢复上一份清单基线，重新运行检查。不要删除用户数据或重置虚拟机。代码回退不能撤销已发生的磁盘操作。

## 本地复核

下面是 Windows PowerShell 示例。已存在的镜像可以重复使用。将示例中的变量换成待审版本。核对提交来源后再运行。

```powershell
$policy = Get-Content -Raw scripts/ccbox-sync.json | ConvertFrom-Json
$repo = Join-Path $env:TEMP 'ccbox-cage-upstream.git'
if (!(Test-Path -LiteralPath $repo)) { git init --bare $repo }
$tag = Read-Host 'Cage tag (vX.Y.Z)'
$target = Read-Host 'Cage commit SHA'
if ($tag -notmatch '^v\d+\.\d+\.\d+$' -or $target -cnotmatch '^[0-9a-f]{40}$') { throw 'Invalid input' }
foreach ($v in @($policy.upstreamTag, $tag)) {
  git --git-dir=$repo fetch --depth=1 --no-tags $policy.upstream "refs/tags/${v}:refs/tags/${v}"
  if ($LASTEXITCODE) { throw 'Fetch failed' }
}
if ((git --git-dir=$repo rev-parse "refs/tags/$($policy.upstreamTag)^{commit}") -ne $policy.upstreamCommit) { throw 'Baseline mismatch' }
if ((git --git-dir=$repo rev-parse "refs/tags/$tag^{commit}") -ne $target) { throw 'Tag mismatch' }
node scripts/ccbox-sync.mjs report --repo $repo --to $target
git --git-dir=$repo diff --no-ext-diff --no-textconv $policy.upstreamCommit $target -- internal/managedproxy
```

从干净的 CCBox 主分支记录起点，再开始移植。检查时在仓库根目录运行以下命令。每条均应成功，出现失败就暂停合并并对照基线排查。

```powershell
$base = git rev-parse HEAD
git switch -c "codex/ccbox-sync-$tag"
# 完成测试和移植后，保留上面的 $base
node --test scripts/ccbox-sync.test.mjs
node scripts/ccbox-sync.mjs check --base $base
node scripts/check-ccbox-brand.mjs
node scripts/check-version.mjs
npm.cmd --prefix ui test
npm.cmd --prefix ui run lint
go vet ./internal/managedproxy ./internal/vm ./internal/host ./internal/diagnostics ./internal/workbench ./internal/cage
git diff --check $base
```

范围检查覆盖已提交的净变化、暂存区、工作区和未忽略的新文件。非测试 Go 文件额外检查常见路由、序列化和品牌标记。静态检查无法证明业务行为完全等价，也不覆盖被 Git 忽略的本地文件。必须在干净的 CI 环境运行原有 Linux 全套 `go test ./internal/... ./cmd/...` 和三平台构建。Windows 可用短临时路径验证 QMP 套接字，客户机 Bash 测试应在 Linux 运行，macOS 虚拟化依赖需要原生构建。

发布前用测试副本验证升级后已有环境可启动、项目授权和网络开关保留、账号及更新入口不变、磁盘路径与标识一致，并核对 UI、官网、安装器和授权目录相对基线的 Git 差异为空。

## 周检和草稿

每周一 UTC 03:17，CCBox core review 查找最新稳定标签并生成审阅清单。它只读取上游 Git 对象，不执行上游脚本。下载任务产物中的 `cage-review.json` 和 `cage-review.md` 后，按上面的范围检查逐项移植。已有审阅记录的文件仍须重新检查实际差异。

在工作区根目录运行 `node scripts/review-checklist.mjs _output/cage-review.json` 可预览清单。只有在明确同意创建草稿、独立分支已推送并完成检查后，才使用 `node scripts/review-checklist.mjs _output/cage-review.json --open-draft`。它要求当前分支名以 `codex/ccbox-sync-` 开头、工作区干净、远端分支和本地提交相同，并对 GitHub 当前 main 运行范围检查。它不会推送代码、合并或发布。
