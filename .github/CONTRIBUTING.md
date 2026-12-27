# 参与 CCBox 开发

从 `main` 建立独立分支，提交前阅读 [AGENTS.md](../AGENTS.md)。提交说明中写清用户遇到的问题、变更范围、复现步骤和测试结果。涉及安装、升级或支付时，补充失败恢复和回滚方法。请勿提交用户配置、授权码、支付密钥、凭据、未脱敏日志或安装产物。安全问题按[安全报告](../SECURITY.md)处理。

## 找到代码

| 目录 | 职责 |
| --- | --- |
| `cmd/cage`、`internal/` | 桌面后端入口与内部实现。保留兼容路径和应用标识 |
| `desktop/`、`ui/`、`mobile/` | 平台宿主、工作台与移动客户端 |
| `cmd/ccbox-license/`、`deploy/` | 授权服务入口与各服务部署说明 |
| `scripts/`、`packaging/` | 可复用的构建、验证脚本和各平台安装配置 |
| `www/`、`docs/guide/` | 官网代码和用户指南。其他文档见[文档入口](../docs/README.md) |
| `.github/workflows/` | 触发条件、运行环境和权限。共用步骤放在 `.github/actions/` 或已有脚本中 |

## 验证改动

使用 Node.js 24，按 `go.mod` 准备 Go 工具链。临时用户目录放在本仓库 `tmp/`，缓存和日志放在 `_output/`。Windows 使用 PowerShell 7，示例如下。

```powershell
./scripts/dev-local.ps1 -Test {
    node scripts/check-ccbox-brand.mjs
    node scripts/check-version.mjs
    node scripts/check-repository-files.mjs
    node --test scripts/ci-scope.test.mjs scripts/workflow-policy.test.mjs scripts/artifact-retention.test.mjs
}
```

按变更补跑对应模块测试。工作台使用 `npm ci --prefix ui`、`npm --prefix ui run lint` 和 `npm --prefix ui test`。不要使用已安装的 CCBox 环境进行测试。系统盘回退、跨卷和安装器验证只在可丢弃的运行器上进行。涉及升级时验证已有配置、磁盘身份、BoxData、旧 CageData 和自定义存储路径保持不变。

## macOS 源码构建

在目标架构的 Mac 上准备 Xcode 和命令行工具、Node.js、Go、Python 及原生依赖。核对 [macOS 依赖脚本](../scripts/ci-macos-dependencies.sh)和 [Intel 说明](../docs/intel-macos-development.md)。根模块与 `tools/tailnet` 有独立的 `go.mod`。分别在两个目录运行 `go version` 和 `go mod download`，确认当前 Go 工具链可以满足模块要求。离线前还需预备前端依赖、固定版本的外部组件和源码缓存，仅下载 Go 模块不足以完成离线构建。

需要构建时，在仓库根目录用 `bash scripts/build-app.sh`，默认输出到 `_output/`。Windows 使用 `scripts/dev-local.ps1` 包裹 `scripts/build-windows.ps1`，Linux 使用 `scripts/build-linux.sh`。安装包和发布另见[构建与产物管理](../docs/operations/ci-and-artifacts.md)。
