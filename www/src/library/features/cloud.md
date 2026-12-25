---
title: 通过 SSH 部署 Claude Code 云端工作台
description: 在自己的 Linux VPS 上运行开发工具，从 CCBox 桌面端连接和管理远程任务。本机可以不启动虚拟机。
guide: cloud
related: [compare/local-or-vps, compare/container-or-vm]
order: 8
image: docs/screenshots/cloud-desktop-welcome.png
caption: 云端工作台连接入口
---

## 适合让服务器持续运行的任务

远程项目、终端和浏览器都在服务器上。断开 SSH 后服务器侧的任务可以继续运行，重连后可查看仍存活的会话。需要结束任务时，在对应的云端工作台停止环境。

## 部署前检查服务器

当前云端环境运行在 Linux x86_64 的非特权容器中。请核对 systemd 用户服务、cgroup v2、用户命名空间、设备和用户权限。无需 KVM，但普通 SSH 登录成功并不能说明环境已符合部署条件。

## 本机源码何时会离开电脑？

打开远端仓库时文件本来就在服务器。把本机目录授权给远端后，服务端也可以读取其中的内容。公司不允许外传源码时，请先核对数据政策，不要通过远端共享或模型请求发送受限资料。
