# Windows 主机增量更新

此流程仅用于已签名的 Windows x64 自动更新包。本地预览、手动下载、Lite 和 Full 单独发行包沿用各自原有的发布规则。使用现有 CCBox 打包工具生成完整安装包，发布源仍为 https://ccbox.org/。

## 生成与发布

1. 用发布记录中的 SHA-256 校验上一版已签名自动更新整包。核对新旧包的 Authenticode 签名、发布者、CCBox 产品标识和版本。不要用开发构建、改名文件或上游安装器作为输入。
2. 保留官网暂存命令原有参数，在需要增量时额外指定 `--windows-base <上一版完整安装包路径>`。输入文件必须命名为 `CCBox-<版本>-windows-amd64-setup.exe`。不提供此参数时，暂存行为保持不变。
3. `www/scripts/stage-downloads.mjs` 调用 `go run ./cmd/ccbox-delta`。生成器按内容划分数据块，逐块复用或写出新内容，随后重新读取补丁，按完整目标文件的长度和 SHA-256 复核结果。差分超过整包 80% 时只保留整包。补丁不含路径、命令或客机数据。
4. 核对同一下载目录中的整包、差分和 `SHA256SUMS`。确认目录可提供准确的 Content-Length 和 Range 续传，并通过既有桌面更新管理流程审核发布。上传文件本身不会开启推送。

## 客户端行为

- Windows 原生更新助手完成发布者验证、安装并取得新工作台的启动确认后，将已验证的安装包移至私有更新目录的 `delta-base.bin`。最多保留一份，最大 512 MiB。缓存可以缺失，旧版首次升级、手动安装或缓存不匹配时会走官方整包。
- 差分须匹配当前版本、目标版本、官网路径、旧包摘要和发行清单。下载、重建和校验只在私有更新目录进行。当前应用目录和 BoxData、旧 CageData、自定义目录、客机组件均不参与差分计算。主机升级不会修复、重新创建或升级客机。
- 已通过校验的整包和可续传的整包优先。差分缺失、损坏或无法重建时改用同一版本的官方整包。限流、取消、容量不足或本地写入故障会停止当前操作，避免重复下载。完整的暂存结果可在下一次尝试时复用。
- 原生助手对重建的安装包继续检查 SHA-256、Authenticode、发布者、产品及版本。任一签名或身份校验失败都会停止安装。原有启动确认和回滚事务不变。

## 发布前验收

通过 `go test ./internal/appupdate/... ./cmd/ccbox-delta ./cmd/ccbox-license` 与 `node --test www/scripts/stage-downloads.test.mjs scripts/prepare-release-assets.test.mjs` 验证协议和暂存。仅在一次性 Windows 运行器上执行实际安装器、系统盘回退和跨卷测试。应分别记录相邻正式版和全新安装的下载量、缓存与暂存峰值、故障回退、签名拒绝、启动确认及磁盘路径和身份对照。手动预览包只能用于离线数据试验。

### 相邻归档的离线字节验证

2026-12-28 使用 CCBox 官网两个 Windows 手动预览包，按 `507f980` 的 `www/src/data/release.json` 固定 SHA-256。只读取文件字节，未运行安装器。以 `CCBOX_DELTA_FIXTURE_DIR` 指向独立工作树 `_output` 下存放这两个文件的目录，在隔离环境执行 `go test -v -count=1 ./internal/appupdate/delta -run "^TestArchivedCCBoxBytes$"` 可复测。

| 项目 | 实测 |
| --- | ---: |
| 1.2.6 基包 | 493,062,539 字节 |
| 1.2.7 完整目标 | 493,102,880 字节 |
| 差分 | 202,046,431 字节 |
| 相对完整下载节省 | 59.03% |
| 本机三次重建与写盘 | 3.007、2.985、3.345 秒 |
| 重新读取目标并核对 SHA-256 | 3 次通过 |
| 基包、差分和完整输出同时存在的逻辑字节合计 | 1,188,211,850 字节 |

上述合计只计算三份文件，不包括文件系统开销、应用回滚副本和安装期间的解压空间。该样本只验证数据格式和重建，无法预测其他相邻版本或签名版本的节省比例，也不改变手动预览包的安装限制。

参考 [Cage lite 差分思路](https://github.com/gege-tlph/Claude-Cage/tree/a2410145b66190dae2da225223a2874c53948905/internal/appupdate/patch) 与 [回退策略](https://github.com/gege-tlph/Claude-Cage/blob/a2410145b66190dae2da225223a2874c53948905/internal/appupdate/patch_update.go)。CCBox 自行实现整包的块复用和校验，保留原有安装器。
