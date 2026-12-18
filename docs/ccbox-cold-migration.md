# CCBox 本地虚拟机冷迁移

这项功能通过 CCBox 后端的 `migrate` 命令运行。迁移完成后，目标电脑使用自己的 CPU、内存和虚拟化后端运行客机。无需连接原电脑。桌面工作台的操作方式保持不变。

## 准备

- 两端应使用包含此命令的同版本 CCBox，主机系统和处理器架构相同。用 `cage migrate --help` 确认。Windows 后端位于应用目录的 `resources\cage.exe`。
- 优先用于本地 Debian 和 Ubuntu 客机。需要原有的独立系统盘、持久身份、CCBox 账户和 Lima 密钥。旧版缺少身份记录、带外部磁盘依赖或未完成安装的环境会停止导出。云端容器不适用。原生 Windows Hyper-V 客机需要迁移 vTPM 和重新建立主机绑定，当前 Lima 通道不接受它。Mac 的 VZ 和 Intel 固件分支还需对应硬件验收。
- 保存工作并正常关闭客机中的应用，停止环境，退出 CCBox 和代理。关闭窗口可能仅隐藏到托盘。冷迁移不保存内存、运行中的命令或未写盘的内容。
- 准备一个新文件名和一个**尚不存在**的目标配置目录。父目录应已存在，使用支持私有权限和稀疏文件的本地磁盘，确保空间充足。路径要短，以容纳 Lima 的本地套接字。
- 记住原本地 CCBox 账户密码。迁移包另设独立强密码，请用密码管理器保存。丢失迁移密码后无法解包。只接受自己生成并通过可信渠道传输的文件。虚拟机和配置可以包含可执行内容，验证包完整性不能证明来源可信。

## Windows 示例

在两台电脑各自的 CCBox 应用目录打开 PowerShell。下面的 `E:` 表示可移动存储。命令会在终端隐藏输入密码。自动化可以在最后加 `--password-stdin`，从安全管道读取一行，避免将密码写在命令或日志里。

### A 电脑导出

如果原先使用 `CCBOX_CONFIG`，保持其原绝对路径。默认配置为用户目录下的 `.ccbox\config.json`。原环境存放在 BoxData、旧版 CageData 或自定义磁盘时，先接好原磁盘。

```powershell
.\resources\cage.exe migrate export E:\work.ccbox
```

导出会锁定处于停止状态的环境，读取当前绑定的虚拟磁盘和配置，完成加密后再回读校验。源端不重置、不重建、不删除。请保留原件，在接续期间保持原环境关闭。离线文件无法强制另一台电脑停止使用原件。

### B 电脑验证和导入

完全退出 B 的 CCBox。依次执行以下命令，每一步都应确认成功再继续。验证只检查包格式、版本、主机平台、完整性和密码，启动能力仍需在目标机验收。

```powershell
.\resources\cage.exe migrate verify E:\work.ccbox
.\resources\cage.exe migrate import E:\work.ccbox D:\CCWork
$env:CCBOX_CONFIG = 'D:\CCWork\config.json'
.\CCBox.exe
```

导入会先在目标同卷的私有临时目录恢复并校验文件，完成后一次发布新目录。新配置的磁盘在 `D:\CCWork\state`。后续每次从同一配置路径启动。示例环境变量仅影响当前 PowerShell 及其子进程。想使用默认位置时，可在首次启动前直接导入到尚不存在的 `$HOME\.ccbox`。已有配置请保留，改用新的独立位置。

### 首次验收与回退

1. 确保 A 已关机或断开。使用原账户密码解锁 B。新设备可能需要单独登录线上账户或确认授权。
2. 导入时外网设为暂停，应用不会自动启动虚拟机。先检查系统类型、资源和存储位置，按原有流程核验代理和网络隔离。若提示新建或重装，停止操作，核对配置路径和原磁盘。
3. 检查客机文件、已安装应用、浏览器、Claude Desktop 和 Claude Code。登录状态还受应用会话有效期、密钥环及服务端要求影响。新主机的 CPU、图形驱动、显示密度和实际网络出口可能不同。
4. 重新授权 B 上需要的项目和下载位置。共享项目、主机下载、主机登录信任、在线授权令牌、其他 SSH 主机、日志、临时进程和控制票据不会随包传输。项目应另行备份。
5. 导入中断时保留迁移包，排查磁盘空间和权限后再试。若强制终止进程，目标父目录可能留下私有的 `.ccbox-import-*`，其中包含解密后的数据，请勿分享。需要回退时先停止 B，保存新增工作，再回到 A 的原配置。两份磁盘之间不会自动合并改动。

## 开发验证

使用仓库的 CCBox 构建脚本准备后端及平台资源。测试仅使用临时目录。带 Lima 资源时，测试会用随项目提供的 Lima 创建 Debian 配置，移动到自定义存储，再断开源卷并比较恢复前后的身份。

```powershell
node scripts/check-ccbox-brand.mjs
go test ./internal/coldmove
go test ./cmd/cage ./internal/workbench -run 'Test(MigrationCLI|ColdMigration)' -count=1
```

可选的启动测试需要设置 `CCBOX_TEST_BACKEND` 为本分支后端的绝对路径，`CCBOX_TEST_QEMU_DIR` 为同时包含 qemu-img、qemu-system-x86_64 及 share 固件目录的路径。运行 `go test ./internal/workbench -run '^TestColdMigrationQEMUBoot$' -count=1 -v`。此测试只启动自生成的无网络引导盘，不操作已有虚拟机。
