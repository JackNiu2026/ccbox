# CCBox Linux 发布签名

Linux amd64 安装包从 1.2.7 开始采用 Ed25519 分离签名。安装和用户验签步骤见 [Linux 安装指南](linux.md)。验签不会修改系统、启动虚拟机或安装更新。

## GitHub Actions 自动签名

从 main 手动运行「Build CCBox release candidates」，选择 linux、desktop 或 all，指定 main 上已有构建标签的完整提交 SHA。轻量版、完整版和更新包分别构建、分别签名。普通推送、拉取请求和开发测试包不签名。

1. Linux 构建和跨发行版兼容性检查使用中间产物 `candidate-linux`。此产物未签名，不用于交付。
2. 检查全部通过后，`sign-linux` 在新的 GitHub 托管机器上运行。签名脚本取自发起工作流时的 main 提交。签名任务核对源码标签、版本、平台、模式、构建提交、包与配套源码摘要，使用客户端内置公钥验签后才上传 `release-linux`。缺少密钥、数据不匹配或验签失败时任务失败。
3. 下载 `release-linux`，保留 DEB 和同名 `.deb.sig`，按安装指南验签。原始 `SHA256SUMS` 保持不变，组装时再将签名摘要加入汇总清单。官网工作流自动读取并验证随包签名，签名输入框留空。重试签名任务可以复用同次运行的中间产物。

## 历史候选包与离线补签

1. 在 GitHub Actions 中构建指定标签的候选包。确认构建来源、工作流、提交、平台和运行结果。核对下载的 ZIP 与 GitHub 记录的 SHA-256，检查包内的 `build-metadata.json` 和 `SHA256SUMS`。只有经过核对的正式候选包可以签署。
2. 在可信 Windows 发布账户中，使用已经审核的签名脚本。确认当前 VERSION、标签下的公钥和签名工具与预期一致。将下面的变量替换为安装包路径和经过独立核对的摘要。

```powershell
node scripts/linux-signature.mjs sign $deb $expectedSha256
if ($LASTEXITCODE) { throw "Linux signing failed" }
node scripts/linux-signature.mjs verify $deb
if ($LASTEXITCODE) { throw "Linux verification failed" }
```

3. 保留原始文件名和同目录下的 `.deb.sig`。每个签名为 64 字节，签署内容是小写 SHA-256、两个 ASCII 空格、完整安装包文件名和一个 LF。文件名包含版本和架构。签名工具拒绝覆盖已有签名。
4. 仅在历史产物缺少签名时，获得上线授权后将 `[Convert]::ToBase64String([IO.File]::ReadAllBytes("$deb.sig"))` 的结果按完整版、轻量版、更新包分别填入 `linux_full_signature`、`linux_lite_signature`、`linux_signature`。即使文件名和版本相同，也不能混用不同构建的签名。

## 密钥与信任

公钥位于 `internal/linuxsignature/ccbox-linux.pem`，随客户端编译。首把公钥文件的 SHA-256 为 `0a6ffe01e15a2421862c2c7d5cdda55346f156c168c325bd340dbd4a8f1c054e`，以仓库 LF 文件为准。

Windows 发布账户的原密钥由 DPAPI 保护，保存在 `%LOCALAPPDATA%\CCBox\ReleaseSigning\linux-ed25519.dpapi`。保留受控备份。单独复制加密文件到其他账户不能保证恢复。

云端使用同一把 Ed25519 密钥。唯一的云端配置位置是 `JackNiu2026/ccbox` 的 `linux-signing` 环境密钥 `CCBOX_LINUX_ED25519_PKCS8`，值为 PKCS#8 DER 的 Base64。环境部署策略只允许名为 main 的分支。仅签名步骤接收密钥，禁止在构建、日志、制品、网站、仓库文件或普通仓库密钥中保存私钥。能修改 main 工作流或签名脚本的人可能获取密钥，应限制 main 写入权限并审核这些变更。如疑似泄露，立即停用环境密钥并排查工作流。

新版本继续复用原有密钥。密钥轮换前需先让客户端信任新公钥并完成过渡版本分发。如果丢失私钥或怀疑泄露，停止签发并通过独立可信渠道分发更换公钥后的客户端。

## 1.2.8 起的客户端更新

Linux amd64 用户可从「设置 → 关于」检查新版本。点击「验签并打开系统安装器」后，客户端再次读取官网更新通道，要求版本仍与提示一致。下载到私有缓存后先检查 SHA-256，再检查同目录下的 64 字节分离签名和内置公钥。任一步失败都不会打开安装器。软件包仍由用户在系统安装器中授权安装，完成后重新打开 CCBox。主程序升级不重建虚拟机，也不修改存储目录。若桌面没有可用的 DEB 处理程序，请按照 Linux 安装指南手动验证并安装。
