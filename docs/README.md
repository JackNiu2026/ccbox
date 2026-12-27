# CCBox 文档入口

首次使用 CCBox，从安装与代理配置开始；已有环境遇到问题时，直接查故障恢复。公开安装包与版本验收范围见 [安装指南](guide/installation.md)，产品介绍见[项目主页](../README.md)。

## 使用与反馈

面向日常使用的[官网使用文档](guide/index.md)提供分类目录、全文搜索和章节链接。内容源位于 [guide/](guide/index.md)，包括多账号、浏览器、手机、云端、设置与排障；下表保留安装、平台说明与维护资料的直接入口。

| 你要做什么 | 从这里开始 |
|---|---|
| 让自己的 Agent 下载、安装、配置 CCBox，跟踪任务并排查故障 | [Agent 使用指南](guide/agent.md) |
| 选择 macOS、Windows、Linux 安装包，配置代理并打开第一个项目 | [开始使用](getting-started.md) |
| 选择与主机同类的客机系统，了解原生工具、镜像与数据保留 | [选择客机系统](guide/guest-systems.md) |
| 查看快捷键、文件保存、关闭与退出行为 | [日常使用](getting-started.md#日常使用) |
| 在 Windows 上安装、使用和更新 | [Windows 支持](windows.md) |
| 在 Linux 上安装、使用和更新 | [Linux 支持](linux.md) |
| 升级应用、更新环境工具或卸载 | [升级与卸载](getting-started.md#升级与卸载) |
| 查看首个内测版本的能力与验收范围 | [0.1.0-alpha.1 发行说明](releases/0.1.0-alpha.1.md) |
| 排查下载、启动、联网与授权问题 | [常见问题与恢复](troubleshooting.md) |
| 导出故障日志并了解自动清理 | [导出诊断包](troubleshooting.md#导出诊断包) |
| 报告隔离或凭据安全问题 | [安全报告](../SECURITY.md) |
| 定位源码、贡献修复、运行测试 | [贡献指南](../.github/CONTRIBUTING.md) |

许可材料见 [LICENSE](../LICENSE)、[NOTICE](../NOTICE)和[第三方许可](../THIRD_PARTY_LICENSES)。

## 开发与维护

| 任务 | 资料 |
|---|---|
| 检查提交、按需打包、保留基础镜像、审计 Actions 存储 | [构建与产物管理](operations/ci-and-artifacts.md) |
| 首次运行、离线镜像、升级验证 | [首次运行与验收](first-run.md) · [冷迁移](ccbox-cold-migration.md) |
| 发布桌面客户端、签名和官网核验 | [四平台完整安装包](desktop-full-release.md) · [Linux 签名](ccbox-linux-signing.md) · [官网部署](../deploy/website/README.md) |
| 维护授权和商城 | [1.4.0 商城](store-1.4.0.md) · [1.3.1 外部订单](admin-operations.md) · [授权服务](../deploy/license/README.md) |
| 核对上游、维护平台支持 | [核心同步](ccbox-core-sync.md) · [Intel Mac 开发](intel-macos-development.md) · [移动端](../mobile/README.md) |

[历史资料](archive/)保留早期版本交接、上线准备和设计检查记录。当前发布以对应版本的工作流和验收说明为准。
