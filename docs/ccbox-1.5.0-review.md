# CCBox 1.5.0 修复与代码验收

基线为 1.4.1 的 `910cd892`，本次在 1.5.0 开发提交 `1da395c` 上修复。范围覆盖两个新增客户端、统一账号页和共享调用链。没有操作用户资料或运行真实客机。本文的“通过”只适用于列明的检查。

## 三轮复核

1. **功能和用户操作**　从工作台进入账号管理，跟踪安装、切号、登录、关闭、重新进入及错误分支。复查后增加了筛选器导航失效、请求超时、旧会话入口限制与单个平台异常降级。
2. **资料和权限**　核对磁盘与索引交换、清除恢复、撤权、剪贴板和安装归属。复查后增加首次绑定意图、目录身份回执、快速撤权保护、重连基线及同版本重装识别。
3. **安装和运行可靠性**　核对软件包计划、锁内批准、运行组件和中断恢复。复查后修正安装记录临时文件冲突、维护未完成时启动应用，以及只读资料目录预检查。

## 逐项记录

下表的模拟均为本地临时数据。静态复核表示已检查代码路径，不能据此判断真实显示、登录和系统服务的运行结果。Go 和 Python 文件位于 `internal/workbench`，界面位于 `ui/src`。

| 编号 | 修复位置与变化 | 验证依据 |
|---|---|---|
| 01 | client_catalog.go、client_display.go 按平台分锁和降级 | TestAIProviderIsolationAndFailClosed、TestAIProviderProbeIsolatesForeignUnit |
| 02 | claude-accounts.jsx、main.jsx 分开刷新账号与额度 | 统一页和 Claude 两组模拟流程 |
| 03 | client_sessions.go 切换前预检查，失败后可重新打开旧资料 | TestAISwitchRequiresActiveGenerationAndOwner、目录脚本测试，重新打开按钮为静态复核 |
| 04 | ai-clients.jsx 比对页面和筛选代次，丢弃过时聚焦 | 导航条件静态复核和桌面焦点模拟 |
| 05 | jobs.go 保存有限任务结果，按解锁代次查询，区分取消与超时 | TestAIStoredTerminalResult、client-view-state.test.mjs |
| 06 | client_login.go、client-view-state.mjs 跟踪回调授权结束 | 模拟提前消费、取消和丢失响应，TestAIRevokeBeforeNextRenewal |
| 07 | client-app-session.sh 非授权浏览只开放指定帮助和项目路径 | Bash 语法与分支静态复核，官方回环协议待验证 |
| 08 | client-desktop.jsx、views.jsx 操作前聚焦，取消组合输入独立于原连接 | 前端单测及静态复核，真实输入法待验证 |
| 09 | client_display.go 按会话定位，敏感命令继续验证实时代次 | 状态解析、锁隔离与静态复核，未测真实延迟 |
| 10 | device_reset.go、cold_profile.go 随环境交换索引并校验 | 容器模拟交换和回滚、冷迁移往返、归档预检查 |
| 11 | client_sessions.go 先持久化磁盘绑定意图，只有新资料允许创建 | TestAIProfilePrepareMissingAndForeignDisk、TestAIDiskReservationSurvivesInitialProfileRemoval |
| 12 | client_purge.go 持久化清除意图，隔离目录并按身份重试 | TestAIArchiveCollisionAndPurgeRestart、票据测试和脚本编译。Linux 目录操作待验证 |
| 13 | client_profiles.go、provider-accounts.jsx 归档重命名、短 ID 和时间 | 归档重名测试和统一页模拟 |
| 14 | safety.go、client_install_guard.go 撤权取消维护，提交前重新检查 | TestAISeparateRemovalAndLiveAuthorization、模拟提交否决 |
| 15 | agent_socket.go、client_display.go 限制 Agent 通道，认证后计入画面 | Agent 路由、TestAIViewerRequiresSuccessfulHandshake、TestAIViewerBoundLogin |
| 16 | shared-clipboard.mjs 初次连接与重连先建立版本基线 | 私有内容显式粘贴单测 |
| 17 | ai-clients.jsx、client_profiles.go 邮箱脱敏、支持撤销本人确认 | 模拟隐私开关、账号确认与撤销测试 |
| 18 | device_reset.py、client_catalog.go 换机前停止服务，停用后保留停止入口 | Python 模拟 systemctl、TestAIClientOffSwitch，残留会话入口为静态复核 |
| 19 | client-app-install.py 与启动探测按版本、包文件清单身份和完成状态判断归属 | 旧 pending、同版手动重装、提交中断模拟 |
| 20 | client-app-install.py 在 APT 钩子中约束实际操作、包摘要和数据库状态 | 模拟额外移除、配置、依赖变动及摘要不匹配 |
| 21 | 独立 APT 配置，验证下载来源并检查长期配置变化 | 模拟错误来源、公钥、软件源变更。发现变更停止确认，保留现场 |
| 22 | 独立的本地卸载检查与确认 | 模拟厂商源不可用、额外移除否决、界面取消 |
| 23 | client_install_guard.go、runtime.go 持久化维护记录，操作前核实 | TestAIShutdownAfterDisconnectedCommit、安装记录写入失败重试 |
| 24 | 安装和启动检查 Chromium、输入桥及运行组件 | 缺失组件模拟和启动脚本检查 |
| 25 | 预算包含依赖，检查宿主卷、根目录、安装和临时目录 | 模拟容量不足，实际虚拟盘峰值待测 |
| 26 | client-app-session.sh 将 IBus 总线移到短的会话运行目录 | 脚本检查，最长 HOME 下的实际 IBus 绑定待测 |
| 27 | client_install_guard.go 限定可展示的错误分类 | TestAIMaintenanceFailureCodes 和模拟错误分支 |

## 验收记录与限制

- Windows 隔离目录上的 Go 定向回归通过 101 个顶层用例，跳过 2 个。缺少打包的 Lima 客机资源导致自定义存储身份测试跳过，另一个维护脚本测试仅在 Linux 执行。QEMU 启动测试明确排除。设备重置 Python 测试由单独的 Go 用例在有临时符号链接权限的隔离目录中通过。
- 维护 Python 模拟共 17 项，采用 Codex amd64 和 Antigravity arm64 两套模拟元数据及故障注入。没有访问真实厂商仓库或运行系统包管理器。Go 测试也会调用该测试文件，统计不应相加。
- 前端单测 328 项通过。四组模拟页面覆盖新客户端、Claude 账号、升级启动和桌面焦点。ESLint、品牌检查、Go vet、后端入口编译及 36 个生产构建资源校验通过。Vite 仍提示部分产物超过 500 kB。
- 维护协议参考 [Debian 13 APT 配置手册](https://manpages.debian.org/trixie/apt/apt.conf.5.en.html)。模拟钩子报文不能代替发行版真实 APT、厂商安装后脚本与密钥轮换验收。
- 当软件包归属无法证明，或其他依赖处于半配置状态时，禁止自动接管或继续修改。宿主更新仍须保留现有磁盘、账号与路径。
- **发布判断**　代码级检查通过，保留开发分支。真实双架构安装、两平台账号切换和回调、Remote、图形与输入、Linux 清除、旧盘迁移、跨平台安装升级和签名仍按[发布门槛](ccbox-1.5.0.md)单独验收。
