<div align="center">

<h1>CCBox</h1>

<img src="assets/ccbox-logo.png" alt="CCBox" width="320" />

[专有商业授权](LICENSE)

**[项目主页](https://ccbox.org/) · [下载应用](https://ccbox.org/installers/) · [使用文档](./docs/guide/index.md) · [常见问题](./docs/guide/troubleshooting.md)**

[简体中文](README.md) · [繁體中文](README.zh-TW.md) · [English](README.en.md)

</div>

CCBox 把 Claude 网页版、Claude 桌面版和 Claude Code 放在同一个工作台。你可以为工作环境单独选择网络线路，控制它能访问的本机文件，并在启动时查看检查结果。

> **1.3.1 已发布** · 四个平台均可选择已签名的轻量版或未签名的完整版。首次安装建议选轻量版。需要预先下载默认 Debian 环境时，可选完整版。

## 工作台预览

首页显示当前线路、出口 IP 和延迟。有可用的 IP 质量数据时，还会显示风险系数、来源和网络属性。首次安装期间，首页会显示当前步骤和进度。安装完成后，三个 Claude 入口会出现在同一位置。

- 在「线路」导入订阅、测速和切换节点，选中节点后自动应用。
- 在「账号管理」查看 Claude Code 账号的额度，为新会话选择账号。
- 在「共享文件」管理项目和文件夹，调整客机的访问权限。
- 在「连接工具」管理远程连接，也可以从侧栏单独打开浏览器。

![CCBox 1.3.1 工作台](www/public/workbench-1.3.1.png)

## 日常使用与远程连接

- **在一个窗口里完成工作。** 用终端运行 Claude Code，用编辑器查看改动，用 CCBox 浏览器预览服务和完成登录。
- **控制共享范围。** 只共享默认工作区和明确打开的项目文件夹；主机的 Claude 登录、浏览器配置和 SSH 密钥不会自动导入。
- **一键启动。** 在工作台右上角启动环境，查看线路、出口和 11 项检查的进度。关键检查未通过时保持离线，代理不可用时不会回退到直连。
- **下次继续使用。** 工具、文件和登录状态保存在虚拟磁盘里，关闭窗口可以保留后台任务。
- **管理多个 Claude Code 订阅。** 在侧栏打开「账号管理」，查看各账号额度，为新会话选择账号。 [Claude Code](docs/guide/accounts.md)
- **把环境放到自己的服务器。** 通过 SSH 部署或连接 Linux VPS，工具、任务和数据留在服务器，无需 KVM。[云端部署与 SSH](docs/guide/cloud.md)
- **通过私网连接设备。** 在 CCBox 内登录 Tailscale，查看网络中的设备，使用 SSH、Web 与其他 TCP 服务。 [Tailscale 私网](docs/guide/tailscale.md)

浏览器收藏、无痕会话、Cookie、扩展，以及外观、资源、存储和工具更新，见[完整使用文档](./docs/guide/index.md)。

## 选择安装包

**轻量版**适合首次试用和日常升级。首次新建默认环境时，向导会下载并校验 Debian 13 镜像，进入工作台配置线路后再安装所需软件。Linux 轻量包使用独立签名。

**完整版**内置 Debian 13 镜像、Chromium、编辑器和基础工具，适合需要提前备好镜像的用户。四个平台的完整版均未签名，两款 Mac 的 DMG 也未公证。若系统阻止打开，请使用已签名的轻量版。

两种版本的试用、登录、激活和在线服务都需要联网。CCBox 不提供代理线路、Claude 账号、订阅或操作系统授权。

## 下载与安装

**CCBox 1.3.1** · [下载中心](https://ccbox.org/installers/) · [版本说明](https://ccbox.org/releases/#v1.3.1)

| 主机平台 | 轻量版 | 完整版 | 系统要求 |
| --- | --- | --- | --- |
| Windows x64 | [EXE](https://ccbox.org/downloads/1.3.1/lite/CCBox-1.3.1-windows-amd64-setup.exe) | [EXE](https://ccbox.org/downloads/1.3.1/full/CCBox-1.3.1-full-unsigned-windows-amd64-setup.exe) | Windows 10 22H2 / 11 |
| Mac · Apple Silicon | [DMG](https://ccbox.org/downloads/1.3.1/lite/CCBox-1.3.1-macos-arm64.dmg) | [DMG](https://ccbox.org/downloads/1.3.1/full/CCBox-1.3.1-full-unsigned-macos-arm64.dmg) | macOS 14+ |
| Mac · Intel | [DMG](https://ccbox.org/downloads/1.3.1/lite/CCBox-1.3.1-macos-amd64.dmg) | [DMG](https://ccbox.org/downloads/1.3.1/full/CCBox-1.3.1-full-unsigned-macos-amd64.dmg) | macOS 14+ · VT-x |
| Linux x86_64 | [DEB](https://ccbox.org/downloads/1.3.1/lite/CCBox-1.3.1-linux-amd64.deb) | [DEB](https://ccbox.org/downloads/1.3.1/full/CCBox-1.3.1-full-unsigned-linux-amd64.deb) | Debian 12 / Ubuntu 22.04 / 24.04 · KVM |

[轻量版 SHA-256](https://ccbox.org/downloads/1.3.1/lite/SHA256SUMS) · [完整版 SHA-256](https://ccbox.org/downloads/1.3.1/full/SHA256SUMS)

下载后按文件名核对 SHA-256，签名验证方法见[安装指南](docs/guide/installation.md)。Windows 和 Linux 暂不支持 ARM64 主机。

**从旧版升级**时，保存工作、停止环境并退出 CCBox，再原位安装。桌面更新仅替换主机应用，沿用原配置、虚拟磁盘和存储路径，包括 `BoxData`、旧版 `CageData` 和自定义目录。若意外出现首次设置，先确认原数据盘已连接，避免重建环境。[升级与卸载](docs/guide/maintenance.md)

## 三步开始

### 1. 确认系统和存储位置

轻量版在向导中选择存储目录，镜像校验完成后进入工作台。完整版可在工作台通过「更改环境设置」调整系统和存储位置。程序和环境数据可以放在不同的磁盘上。[安装与首次启动](docs/guide/installation.md)

### 2. 在工作台选择线路

打开「线路」，导入订阅、本地配置或手动添加节点。测速后选中要使用的节点，回到首页核对出口信息。[网络与代理](docs/guide/network.md)

### 3. 启动环境并打开 Claude

首次启动时，先等待软件安装完成，再查看环境检测结果。新用户无需注册即可试用，首次环境就绪且联网检查通过后开始计时。选择网页版、桌面版或 Claude Code，按提示登录自己的 Claude 账号。[工作台使用指南](docs/guide/workbench.md)

## 使用前了解这些边界

- 共享项目中的修改和删除直接影响本机原文件，包括 Git 操作。请使用版本控制或备份，并核对提交结果。
- 同一份 CCBox 配置中的项目共用所选客机系统、工具、账户与文件系统，项目之间没有独立隔离。更换客机系统需要独立安装，原环境的数据继续保留。
- 默认公网出站支持 IPv4 TCP，DNS 通过同一代理；公网 UDP、IPv6、ICMP 及主机和局域网直连受限。主动启用 Tailscale 后，可按私网权限连接设备。
- 网络检查展示当前配置和采样证据，无法保证账户不会受到平台限制，也不能代替完整的虚拟化安全审计。

详细机制见[网络与数据边界](docs/getting-started.md#网络与数据边界)。

## 使用文档与反馈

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

需要帮助时，请先查看[故障排查](docs/guide/troubleshooting.md)。反馈问题时请注明系统、版本和复现步骤，隐去订阅地址、密钥及个人信息。

## 来源与授权

CCBox 有权按专有条款授权的原创部分适用[专有商业软件许可协议](LICENSE)。官方试用仅供评估，正式使用须在有效授权范围内。未经事先书面许可，不得擅自复制、二次开发、换标、分发、转售或对外托管这些专有内容。法律规定的例外及已有授权不受影响。

CCBox 基于 Claude Cage 和 agent-vm 开发。上游 MIT 许可全文见协议附录 A。noVNC（MPL-2.0）、独立运行的 Mihomo（GPL-3.0）等组件继续适用各自许可。详见 [NOTICE](NOTICE)、[第三方许可](THIRD_PARTY_LICENSES) 和 [noVNC 许可](ui/vendor/novnc/LICENSE.txt)。历史版本按取得时的许可使用。

CCBox 独立开发，与 Anthropic 无隶属关系。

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
