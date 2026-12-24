<div align="center">

<h1>CCBox</h1>

**更好地保护我们的相遇**

<img src="assets/ccbox-logo.png" alt="CCBox" width="320" />

[MIT](LICENSE)

**[项目主页](https://ccbox.org/) · [下载应用](https://ccbox.org/#download) · [使用文档](./docs/guide/index.md) · [常见问题](./docs/guide/troubleshooting.md)**

[简体中文](README.md) · [繁體中文](README.zh-TW.md) · [English](README.en.md)

</div>

> **CCBox 1.3.0（尚未发布）**
>
> 下表介绍仓库中 1.3.0 的变化。[官网下载](#下载与安装)和校验清单仍对应已发布的 **1.2.7**。

| 使用场景 | 1.3.0 的变化 |
| --- | --- |
| 完整版首装 | 先进入工作台，启动时按需安装。完整包内置 Debian 13 镜像、Chromium、编辑器和基础工具。创建默认虚拟机时无需再下载这些组件。 |
| 轻量版首装 | 确认存储位置后，下载并校验 Debian 13 镜像。进入工作台后再配置线路并启动客机。 |
| 升级已有环境 | 更新包只更新桌面应用，沿用原有虚拟磁盘、配置和存储位置。 |
| 管理本机文件 | 从侧栏「共享文件管理」查看项目和普通文件夹，调整虚拟机的访问权限。 |
| 备份和迁移 | 可设置 Claude Code 本地记忆的备份间隔和目录。换电脑时，先停止虚拟机，再从设置中的「冷迁移」导出环境。 |
| Windows 窗口 | 默认尺寸恢复为 1280 × 850，随显示缩放调整。最小化保留任务栏按钮，点击关闭可选择收进托盘、退出或取消。 |

新用户可免注册试用 CCBox，首次环境就绪并通过联网检查后开始计时。试用结束后选择注册时，只填手机号或邮箱、密码和确认密码，无需验证码。已有账户仍可用原用户名登录。试用、登录、激活和在线服务需要联网。完整版新建默认环境时可勾选在联网检查通过后安装 Claude Code。Linux 主机仍需满足虚拟化和桌面运行库要求。详见[首次安装与升级](docs/first-run.md)和[冷迁移说明](docs/ccbox-cold-migration.md)。

## 受够了 Anthropic

作为一个只是想和 Claude 对话与合作的正常用户，受够了折腾各种 VPS，指纹浏览器，环境检测，面对封号的担惊受怕和财产损失。我们提出 **CCBox** 项目：**一个开箱即用的桌面程序，配置好自己的网络代理，集中管理隔离环境、时区语言和环境检查。**

CCBox 让你在熟悉的系统里与 Claude 一起工作：Mac 上用 macOS 虚拟机，Windows 上用 Windows 虚拟机，也可以选择轻量的 Linux 环境。终端、浏览器、编辑器和官方 Claude Desktop 汇集在同一个工作台，项目按需共享，网络独立管理；还可以连接自己的服务器，或用手机接续电脑上的任务。支持以下几个重点功能：

- 和主机隔离的网络设置，CCBox 自己接管和代理内部的所有网络流量
- 和主机隔离的指纹设置，包括时区、语言等，支持自动与代理 IP 同步
- 针对 Claude 使用过程中的全链路适配（浏览器登录，授权，claude code 进程）
- 内置网络与隔离检查，关键检查失败或证据不完整时暂停外网；社区和第三方检测提供补充参考

![CCBox 工作台](www/public/workbench-preview.jpg)

## 你可以用它做什么

- **在一个窗口里完成工作。** 用终端运行 Claude Code，用编辑器查看改动，用 CCBox 浏览器预览服务和完成登录。
- **快速设置。** 首次使用时，确认推荐系统与存储目录即可进入工作台。首次打开启动开关时再选择线路。已有环境沿用原来的虚拟磁盘。 [选择客机系统](docs/guide/guest-systems.md)
- **控制共享范围。** 只共享默认工作区和明确打开的项目文件夹；主机的 Claude 登录、浏览器配置和 SSH 密钥不会自动导入。
- **一键启动。** 在工作台右上角启动环境，查看线路、出口和 11 项检查的进度。关键检查未通过时保持离线，代理不可用时不会回退到直连。
- **下次继续使用。** 工具、文件和登录状态保存在虚拟磁盘里，关闭窗口可以保留后台任务。
- **管理多个 Claude Code 订阅。** 在侧栏打开「账号管理」，查看各账号额度，为新会话选择账号。 [Claude Code](docs/guide/accounts.md)
- **把环境放到自己的服务器。** 通过 SSH 部署或连接 Linux VPS，工具、任务和数据留在服务器，无需 KVM。[云端部署与 SSH](docs/guide/cloud.md)
- **通过私网连接设备。** 在 CCBox 内登录 Tailscale，查看网络中的设备，使用 SSH、Web 与其他 TCP 服务。 [Tailscale 私网](docs/guide/tailscale.md)

浏览器收藏、无痕会话、Cookie、扩展，以及外观、资源、存储和工具更新，见[完整使用文档](./docs/guide/index.md)。

## 快速开始

把这句话发给你的 agent（codex，dsh，workbuddy，反正不会是 claude code😁）

```markdown
帮我安装 CCBox ，并把 CCBox 的代理配置为我本机 Clash 的 xxx 节点。
```

你唯一需要的，是一个靠谱的代理节点，本项目不做任何代理推广，可以自行搜索黑色错误网站解决。

## 下载与安装

**CCBox 1.2.7** · [官网下载](https://ccbox.org/#download) · [版本说明](https://ccbox.org/downloads/1.2.7/release-notes.txt) · [SHA-256 校验清单](https://ccbox.org/downloads/1.2.7/SHA256SUMS)

| 主机平台 | 1.2.7 安装包 | 系统要求 |
| --- | --- | --- |
| Windows x64 | [下载 EXE](https://ccbox.org/downloads/1.2.7/CCBox-1.2.7-windows-amd64-setup.exe) | Windows 10 22H2 或 Windows 11，预览版，手动安装，详见版本说明 |
| Mac · Apple Silicon | [下载 DMG](https://ccbox.org/downloads/1.2.7/CCBox-1.2.7-macos-arm64.dmg) | macOS 14 及以上，已公证，手动安装 |
| Mac · Intel | [下载 DMG](https://ccbox.org/downloads/1.2.7/CCBox-1.2.7-macos-amd64.dmg) | macOS 14 及以上，需 VT-x，预览版未经 Apple 公证 |
| Linux x86_64 | [下载 DEB](https://ccbox.org/downloads/1.2.7/CCBox-1.2.7-linux-amd64.deb) | Debian 12、Ubuntu 22.04 或 24.04，本地虚拟机需要 KVM |

官网当前提供 1.2.7。Windows 客户端更新通道暂留 1.2.6，其他桌面平台为 1.2.7 手动更新。请先阅读对应的版本说明。

首次使用请按[安装指南](docs/guide/installation.md)核对文件的 SHA-256、安装应用。首次启动环境时再配置线路。Windows ARM64 和 Linux ARM64 暂不支持。运行 Windows 11 客机需要支持 Hyper-V 的 Windows 11 专业版、企业版或教育版主机。

安装包随附工作台和代理核心，无需先安装 Go、Node.js、Docker 或 Clash。首次创建环境时选择客机系统与存储位置，再准备对应的官方系统镜像和开发工具。macOS、Windows 系统按各自许可使用；CCBox 不提供系统授权、代理服务或 Claude 账户。

### 从旧版升级到 1.2.7

1. 旧版客户端按各平台的更新通道提示新版本。Windows 获取 1.2.7 请直接从上表下载。看到「CCBox 1.2.7 可更新」后，点击「下载安装包」，也可以选「明天提醒」。没有提示时，直接从上表下载。
2. 核对安装包的 SHA-256，保存工作，停止环境并退出 CCBox。
3. 手动在原位置升级。Windows 沿用原安装目录，Mac 在「应用程序」中替换 CCBox，Linux 在下载目录运行 `sudo apt install ./CCBox-1.2.7-linux-amd64.deb`。

本次更新只替换主机应用。保留原有配置、虚拟磁盘和数据目录（包括 `BoxData`、旧版 `CageData` 及自定义目录）。若升级后意外出现首次设置，请先检查原数据盘和路径，避免重新创建环境。[升级与卸载](docs/guide/maintenance.md)

## 三步开始

### 1. 确认环境和存储位置

安装与你的电脑匹配的版本。首次打开可直接试用。完整版进入工作台后可通过「更改环境设置」选择系统和存储目录。轻量版在「系统与存储」确认目录，再点击「开始安装」。默认 Debian 13 镜像校验和基础软件预下载结束后点击「进入工作台」，配置线路并首次启动时再安装组件。[安装与首次启动](docs/guide/installation.md)

### 2. 选择线路

进入工作台后，点击「线路」配置网络。导入订阅、本地配置或手动节点，选择最终出口，点击「应用代理」。安装后可在侧栏「线路」更新订阅、搜索节点和测速。[网络与代理](docs/guide/network.md)

### 3. 启动环境，打开 Claude

点击「创建并启动环境」。检查通过后，从首页打开 Claude 网页版、Claude Desktop 或 Claude Code。最小化可收起窗口并继续运行。需要关闭环境时，点击「停止环境」。[工作台使用指南](docs/guide/workbench.md)

## 使用前了解这些边界

- 共享项目中的修改和删除直接影响本机原文件，包括 Git 操作。请使用版本控制或备份，并核对提交结果。
- 同一份 CCBox 配置中的项目共用所选客机系统、工具、账户与文件系统，项目之间没有独立隔离。更换客机系统需要独立安装，原环境的数据继续保留。
- 默认公网出站支持 IPv4 TCP，DNS 通过同一代理；公网 UDP、IPv6、ICMP 及主机和局域网直连受限。主动启用 Tailscale 后，可按私网权限连接设备。
- 网络检查展示当前配置和采样证据，无法保证账户不会受到平台限制，也不能代替完整的虚拟化安全审计。

详细机制见[网络与数据边界](docs/getting-started.md#网络与数据边界)。

## 文档与贡献

面向用户的[官网使用文档](./docs/guide/index.md)支持按功能浏览、搜索与章节直达。各项操作见[使用文档导航](docs/README.md)。

| 你要做什么 | 从这里开始 |
|---|---|
| 让自己的 Agent 下载、安装、配置和排查 CCBox | [Agent 使用指南](./docs/guide/agent.md) |
| 第一次安装、配置代理、打开项目 | [安装与首次启动](./docs/guide/installation.md) |
| 选择 macOS、Windows、Debian 或 Ubuntu 22.04 客机，使用原生开发工具 | [选择客机系统](./docs/guide/guest-systems.md) |
| 添加多个订阅、查看额度和分配终端 | [多账号与额度](./docs/guide/accounts.md) |
| 在自己的 VPS 部署和连接环境 | [云端部署与 SSH](./docs/guide/cloud.md) |
| 了解每一项设置及何时生效 | [设置参考](./docs/guide/settings.md) |
| 维护存储、资源、更新与备份 | [维护、资源与数据](./docs/guide/maintenance.md) |
| 处理下载、启动、联网和登录问题 | [故障排查](./docs/guide/troubleshooting.md) |
| 了解文件、按键和关闭与退出行为 | [项目、终端与文件](./docs/guide/workbench.md) |

本项目仍在快速迭代中，欢迎加入交流群提意见，欢迎社区大佬一起维护

## 来源与许可

项目主许可为 [MIT](LICENSE)。随附组件保留各自许可，Mihomo 作为独立可执行文件按 GPL-3.0 分发；请同时参阅 [NOTICE](NOTICE) · [第三方许可](THIRD_PARTY_LICENSES) · [noVNC](ui/vendor/novnc/LICENSE.txt)。

CCBox 是独立社区项目，与 Anthropic 无隶属关系。

## 参考与致谢

感谢以下项目为 CCBox 提供基础能力或设计参考：

- agent-vm：CCBox 的二次开发底座。
- Lima：虚拟机管理与 macOS、Linux 客机的运行基础。
- gvisor-tap-vsock：虚拟机网络能力。
- sshocker 和 SFTP：虚拟机与主机之间的文件共享能力。
- noVNC：浏览器中的远程画面与交互。
- Mihomo：内置代理核心。
- code-server：浏览器中的代码编辑器。
- AIO Sandbox：工作环境和交互体验参考。
- claude-switcher 和 Claude-Guardian：网络检查和安全诊断方法参考。
