# CCBox Linux 离线签名

Linux amd64 安装包从 1.2.7 开始采用 Ed25519 分离签名。安装和用户验签步骤见 [Linux 安装指南](linux.md)。验签不会修改系统、启动虚拟机或安装更新。

## 构建与签署

1. 在 GitHub Actions 中构建指定标签的候选包。确认构建来源、工作流、提交、平台和运行结果。核对下载的 ZIP 与 GitHub 记录的 SHA-256，检查包内的 `build-metadata.json` 和 `SHA256SUMS`。只有经过核对的正式候选包可以签署。
2. 在可信 Windows 发布账户中，使用已经审核的签名脚本。确认当前 VERSION、标签下的公钥和签名工具与预期一致。将下面的变量替换为安装包路径和经过独立核对的摘要。

```powershell
node scripts/linux-signature.mjs sign $deb $expectedSha256
if ($LASTEXITCODE) { throw "Linux signing failed" }
node scripts/linux-signature.mjs verify $deb
if ($LASTEXITCODE) { throw "Linux verification failed" }
```

3. 保留原始文件名和同目录下的 `.deb.sig`。每个签名为 64 字节，签署内容是小写 SHA-256、两个 ASCII 空格、完整安装包文件名和一个 LF。文件名包含版本和架构。签名工具拒绝覆盖已有签名。原始 GitHub 构建产物不含离线签名。
4. 获得上线授权后，若使用官网组装工作流，将 `[Convert]::ToBase64String([IO.File]::ReadAllBytes("$deb.sig"))` 的结果填入 `linux_signature`。如果本地组装，将签名放在原始 Linux 构建目录的安装包旁边。组装时校验签名并把它加入下载目录和合并后的校验清单。不要修改原始构建清单。

## 密钥与信任

公钥位于 `internal/linuxsignature/ccbox-linux.pem`，随客户端编译。首把公钥文件的 SHA-256 为 `0a6ffe01e15a2421862c2c7d5cdda55346f156c168c325bd340dbd4a8f1c054e`，以仓库 LF 文件为准。

签名密钥只用于 Linux 安装包。私钥存放在 Windows 发布账户的 `%LOCALAPPDATA%\CCBox\ReleaseSigning\linux-ed25519.dpapi`，由当前账户的 DPAPI 保护。避免在该账户运行不可信代码。禁止将私钥、解密结果或账户备份上传到仓库、工作流或网站。单独复制加密文件到其他账户不能保证恢复。应在受控位置备份发布环境并演练恢复。

新版本继续复用原有密钥。密钥轮换前需先让客户端信任新公钥并完成过渡版本分发。如果丢失私钥或怀疑泄露，停止签发并通过独立可信渠道分发更换公钥后的客户端。

## 1.2.8 起的客户端更新

Linux amd64 用户可从「设置 → 关于」检查新版本。点击「验签并打开系统安装器」后，客户端再次读取官网更新通道，要求版本仍与提示一致。下载到私有缓存后先检查 SHA-256，再检查同目录下的 64 字节分离签名和内置公钥。任一步失败都不会打开安装器。软件包仍由用户在系统安装器中授权安装，完成后重新打开 CCBox。主程序升级不重建虚拟机，也不修改存储目录。若桌面没有可用的 DEB 处理程序，请按照 Linux 安装指南手动验证并安装。
