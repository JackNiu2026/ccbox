# Intel Mac 本机 macOS 客机开发构建

这是实验性的 Intel 本机路线，公开发行版的支持范围仍以发行说明为准。macOS 客机路线的主机与客机均需 macOS 15.4 或更新版本；不要求升级到 26.4。独立包同时提供 Debian 13 与 Ubuntu 22.04 x86_64 客机，沿用现有 Linux 工作台；Linux 路线的主机最低版本为 macOS 14。

## 运行方式

Intel 使用 QEMU 的 Hypervisor.framework 硬件虚拟化和 Apple Paravirtualized Graphics。Apple Silicon 继续使用 Virtualization.framework。两者共用 CCBox 的账户、首次授权、工作台、项目共享和网络检查流程。

安装器从 Apple 下载完整 Intel InstallAssistant 和签名恢复环境，校验安装包签名及逐块摘要，在新的虚拟磁盘上安装。优先匹配主机版本；Apple 不再提供该补丁版本时，显示并选用同一主版本的兼容更新。不会复制主机账户、应用数据或登录状态。

系统盘初始容量上限为 64 GiB，实际占用随安装和使用增长。首次安装还需要保存安装材料和应用缓存：已缓存系统材料时至少预留 64 GiB，尚未下载时在此基础上加上界面显示的下载量。安装过程会多次重启，中断后保留原磁盘和安装身份。

系统盘和安装包盘使用 virtio-blk（macOS 15 的启动内核集合已包含 AppleVirtIO 块设备驱动），OpenCore、恢复环境和配置盘仍走 AHCI。安装阶段为减轻主机内存压力，客机内存最多 8 GiB，系统盘不转发客机的刷盘请求；安装完成后按用户的资源配置正常启动，刷盘策略恢复默认。安装映像在客机内一次读取完成复制和摘要校验。

安装不设固定总时长：系统盘或串口连续 25 分钟没有活动才判定停滞，另有 3 小时上限。安装中显示写入进度、Apple 安装程序准备进度、重启次数和已用时间；SSH 就绪前的端口转发拒绝记录只保留在 `ha.stderr.log`。

整个安装和运行阶段沿用实例独立的受控网络，不添加临时 NAT、主机目录盘或其他网卡。首次主机公钥通过虚拟串口独立取得，再用于 SSH 校验。普通客机账户用于日常工作。

项目共享使用 CCBox 的受限 SFTP 服务与 macFUSE FSKit 后端。macOS 15.4 至 26.3 的 FSKit 不支持卷级只读挂载，首次检查改由只读 SFTP 服务拒绝写入。文件系统扩展、屏幕录制和辅助功能仍需在客机内按 CCBox 引导确认。

Intel 首次设置的文件系统步骤会先打开已校验的官方 macFUSE 安装器。完成安装后，继续按 CCBox 提示打开文件系统扩展并授权。macFUSE 不随系统附加产品在后台安装，以免 Apple 安装事务因文件系统权限检查失败。

## 构建独立测试包

Intel 构建先用 ocvalidate 校验 OpenCore 配置，再生成压缩的 GPT/FAT32 客机启动盘模板 `intel-macos/guest-efi.img.gz`。构建会读回每个文件并记录模板 SHA-256。Lilu 和 VirtualSMC 只供客机使用，宿主应用不安装这些内核扩展。首次创建时仅在新磁盘中写入机器身份，升级时沿用原磁盘。MacSign 输入检查拒绝散放的内核扩展，并核对模板摘要。外部签名返回后仍需验证 Developer ID、签名团队、公证和资源完整性。

构建先校验 OpenCorePkg 和 VirtualSMC 原始源码包，再从随附副本中去掉已审查的预编译调试文件、工具和测试样本。原始下载缓存保持不变。`provenance.json` 中的 `upstream_sha256` 对应原包，`sha256` 对应随附副本，`excluded_prebuilt` 列出省略的文件。交付 MacSign 前会重新检查 ZIP 内这两份压缩包。用 `python3 -B scripts/test_intel_sources.py` 运行离线测试。

如果公证失败，向签名服务索取 Apple 公证日志中的 `issues[].path`、`architecture` 和 `message`。若路径指向 `intel-macos/runtime/`，需由签名方逐项签署动态库、QEMU 程序及外层应用，保留虚拟化权限，使用 Developer ID、可信时间戳与强化运行时。

## Intel 发布基准

1.3.1 build.6 是首次通过此次外部签名的参考构建。以后每个版本都从当前标签重新生成，禁止复用旧版的二进制或源码包。GitHub 的原生 Intel 任务先运行源码筛选测试、校验 QEMU 的 x86_64 架构与 HVF、回读 EFI，然后对应用执行 ZIP 往返校验。变更第三方版本时重新审核源码快照，遇到未登记的预编译文件应停止构建并人工核查。

外部签名交付物是单一应用的 MacSign ZIP。用构建编号和 SHA-256 区分同名 ZIP。签名方从内向外逐个处理 Mach-O，保留原有权限，特别是 QEMU 的 hypervisor 和后端的 virtualization。正式回包在 Mac 上将 `CCBOX_SIGNING_INPUTS` 指向原 ZIP 和可信 SHA256SUMS 所在目录，设置预期的 `CCBOX_EXPECTED_TEAM`，执行 `bash scripts/verify-macos-release.sh <回包目录>`。核对 Developer ID、团队、时间戳、强化运行时、签名去除后的程序、权限、资源、Gatekeeper 和公证票据。失败时保留原包与日志，禁止切换官网签名版。

手动分发的未签名完整版沿用相同的 Intel 构建与 ZIP 检查，另行制作 DMG，流程见 [四平台完整安装包](desktop-full-release.md)。

需要 Xcode、Go（根模块要求 1.26.10，`tools/tailnet` 要求 1.27.3，均为最低版本）、Node.js、Python 3.11+、Meson、Ninja、pkg-config，以及源码构建所需的 gettext、pixman、libffi。GLib 和 PCRE2 由构建脚本从固定版本源码构建。依赖工具需在 `PATH` 中；Go 工具链的联网下载、离线准备与构建前检查见[macOS 源码构建说明](../.github/CONTRIBUTING.md#macos-源码构建)。

```sh
bash scripts/build-app.sh --intel-macos-test
```

输出 `_output/CCBox Intel.app`，可通过 `CAGE_BUILD_OUTPUT` 指定另一个绝对 `.app` 路径。包内包含独立运行时、客机安装工具、许可证及所需源码材料，不包含系统盘、账户或代理配置。测试包使用独立的应用标识和 `~/.ccbox/intel-macos-test` 默认配置目录；更新使用新的测试包。

## GitHub Actions 产物

手动运行[桌面测试包工作流](operations/ci-and-artifacts.md)，选择 `macos` 或 `all` 并勾选 `macos_intel`，即可在 `macos-15-intel` 上独立运行 Intel 构建。产物名为 `ccbox-macos-amd64-<模式>-test`，Apple Silicon 对应 `arm64`。模式为 `update`、`lite` 或 `full`。Intel 任务使用标准的 `scripts/build-app.sh` 构建完整 `CCBox.app`，包含 QEMU/HVF、macOS 安装工具、Linux 启动固件和相应源代码材料；本地独立测试包只是额外的应用标识与配置隔离选项。

上传前执行 Go、工作台、原生维护、更新和账户检查，核对主程序与运行时的 x86_64 架构，并解压回验签名及可执行权限。GitHub 托管 runner 不启动嵌套客机；空盘系统安装和客机桌面验收仍需 Intel Mac 实机记录。

## 验证范围

构建成功与系统启动不代表工作台验收完成。提交贡献时分别记录以下证据及未验证的平台：

- 空白磁盘首次安装、断点继续、可信公钥取得及加速显示切换。
- 普通账户、首次系统授权和临时管理员收尾。
- 工作台终端、浏览器、编辑器及项目双向保存、执行、Git 写入和解除共享。
- 外网关闭、代理故障、网络检查和授权门槛。
- 停止、冷启动、磁盘与权限持久性，以及脱离源码目录运行安装包。
- Apple Silicon 编译回归，以及共享代码的 Linux、Windows 检查。

本路线目前没有通过所有受支持 Intel Mac 和 macOS 版本的硬件验收，不应据此推断官方 Claude 登录、业务会话或嵌套虚拟化已经通过测试。
