# 四平台完整安装包

> 历史流程，当前暂停使用。后续版本只发布按平台区分的 CCBox 安装包。默认使用在线安装，`update_only` 仅用于生成应用更新。

适用范围为 Windows x64、macOS Apple Silicon、macOS Intel 与 Linux amd64 的手动下载。完整版内置 Debian 13 基础镜像与预装工具。线路、登录、激活和部分软件仍可能需要网络。客户端更新只替换宿主程序，不能覆盖用户数据盘。

1. 选择 main 上的 `ccbox-v版本-build.编号` 标签，记录完整提交 SHA。核对该提交与最近成功的 `ccbox-base-images.yml` 之间的镜像脚本、工具版本、初始化脚本和 Debian 输入。输入有变动时重新构建两种架构。只接受本仓库成功的镜像任务和经过审核的两条 SHA-512。
2. 在 GitHub Actions 的 Build CCBox release candidates 选择 main。将 `ref` 设为标签对应的完整 SHA，`platform` 设为 `desktop`，`offline_media` 填写 `镜像运行编号:amd64摘要:arm64摘要`，开启 `unsigned_full`。保留其他开关默认值。单平台修复可指定对应平台。轻量版仍用 `lite` 且关闭 `unsigned_full`。
3. 只使用发布任务的 `release-windows`、`release-macos`、`release-macos-intel` 和 `release-linux-full`。Linux 此时跳过签名环境。Windows 不使用签名凭据。Mac 在原生机器完成临时签名、ZIP 校验、DMG 制作、挂载和镜像比对。不得将临时签名描述为 Developer ID 或公证。
4. 核对各包的构建元数据、版本、架构、提交、full 模式、未签名标记、SHA256SUMS 和配套源码。检查安装、重装和保留数据的测试结果。仅在四个包验收后发布到独立的 `/downloads/版本/full/` 目录，官网标明未签名，保留轻量版。更新通道不接收这些文件。
5. 公网验证三语页面、安装包页、摘要、文件大小及分段下载。保留上线前页面与清单用于回滚。GitHub 托管环境无法覆盖全部硬件虚拟化、生产账号和系统信任提示，发布记录中应分别说明验证范围。
