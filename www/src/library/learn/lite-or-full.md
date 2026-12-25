---
title: CCBox 轻量版和完整版怎么选？
description: 已有工作环境时优先考虑轻量版。新电脑需要默认 Debian 环境、希望减少首次下载步骤时，可以选择完整版。先核对架构和签名状态。
guide: installation
related: [learn/first-project, learn/upgrade]
order: 1
image: first-launch-preview.jpg
caption: 首次启动时的环境准备界面
---

## 下载之前先对照电脑

| 电脑 | 应选择的安装包 | 需要确认 |
| --- | --- | --- |
| Windows | Windows x64 | Windows 10 22H2 或 Windows 11，已开启虚拟化 |
| Apple 芯片 Mac | macOS Apple Silicon | 在「关于本机」查看芯片，系统为 macOS 14 或更高 |
| Intel Mac | macOS Intel | 检查处理器与虚拟化支持 |
| Linux | x86_64 的 DEB 包 | Debian 12 或 Ubuntu 22.04 / 24.04，用户可访问 KVM |

## 第一次安装时，两种版本差在哪一步？

轻量版先选择系统和数据位置，再联网取得镜像。如果准备使用其他客机系统，先核对它需要的镜像和工具。完整版随包提供 Debian 13、浏览器和编辑器。即使选完整版，Claude 登录、在线服务和部分工具的安装仍需要联网。

## 先验包，再启动

打开下载中心，找到相同平台和版本对应的校验文件，在本机计算下载文件的 SHA-256，再逐字核对。文件校验与发行者签名是两项不同的检查。若单位要求签名或公证，选择满足要求的安装包；系统阻止运行时不要关闭防护。

## 装完怎么看是否正常？

首次使用应能看到存储位置或工作台。原电脑升级应识别已有环境。老用户突然看到新建环境向导时，先退出并检查旧数据盘。
