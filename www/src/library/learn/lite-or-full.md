---
title: 我的电脑应该下载哪个 CCBox 安装包？
description: 按操作系统和处理器选择安装包，核对系统要求、签名和校验值，了解首次安装和升级时的区别。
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

## 首次安装需要下载什么？

1.4.1 安装包内置 Debian 13 基础镜像。在工作台确认存储位置，导入 IP 订阅并选择节点，点击「下一步」联网安装浏览器、编辑器等工具。升级已有环境时请沿用原存储位置。

## 先验包，再启动

打开下载中心，找到相同平台和版本对应的校验文件，在本机计算下载文件的 SHA-256，再逐字核对。文件校验与发行者签名是两项不同的检查。若单位要求签名或公证，选择满足要求的安装包；系统阻止运行时不要关闭防护。

## 装完怎么看是否正常？

首次使用应能看到存储位置或工作台。原电脑升级应识别已有环境。老用户突然看到新建环境向导时，先退出并检查旧数据盘。
