# Windows 本地浏览器 GPU 输出

这是独立开发构建，默认关闭。常规 CCBox 仍使用原 QEMU、Xtigervnc 和 VNC。已有的 [WebGL2 直绘](windows-direct-display.md) 只改变浏览器画布的绘制方式，与此功能独立。不要在安装目录添加 DLL，不要为验证显卡重建、覆盖、克隆或迁移用户的环境。

## 工作方式

- 范围为 Windows x64 本机连接的 x86_64 Linux 浏览器单屏。远程连接、独立桌面、手机和其他平台继续用原显示路径。无新增界面、配置页、下载入口或自动更新行为。
- Windows 端检查配套运行时的文件清单、DXGI、DXCore 和 D3D12 硬件能力。逐个候选启动不带磁盘、网络或用户套接字的暂停虚拟机，等待 QMP 握手、查询 prelaunch 并退出。每次限时 6 秒。校验和只用于发现文件损坏，不能替代受信任的发行签名。
- Intel 或集成显卡先用 D3D12。其他独显依次尝试 Zink 和 D3D12。额外设置 `CCBOX_GPU_BLOB=1` 后，可在 Zink 前尝试 1 GiB 的 hostmem 窗口。仅限 WHPX 且系统可提交内存至少为客机内存加 2 GiB。独立构建包括 virglrenderer 映射缓存类型检测、WHPX 映射切换重试和页面预填充补丁。未调整宿主机设置、客机 MTRR 或引导参数。
- 同一次启动的随机 ID 通过 fw_cfg 进入客机。显示服务只在 virtio-gpu 支持 3D 且仅有 Virtual-1 时启动 Sway 和根窗口模式的 [Xwayland](https://manpages.debian.org/trixie/xwayland/Xwayland.1.en.html)。[X0tigervnc](https://manpages.debian.org/trixie/tigervnc-scraping-server/X0tigervnc.1.en.html) 共享同一 X11 屏幕，沿用原回环端口 15900、VncAuth 和密码文件。保留像素传输及输入，仍有编码和传输开销。
- Windows 端仅接管对应 ID、窗口类型和当前应用配套进程路径均匹配的 SDL 窗口。DWM 按 WebView 的缩放和可见区域合成。调整分辨率时保留前一帧，页面被遮挡、失去可见性、心跳超时、连接切换、窗口挂起时撤掉缩略图，底层 VNC 继续工作。没有新增可操作的原生控件。

## 开发与撤回

使用独立 Windows x64 图形测试机和一次性测试环境。开发构建依赖原 CCBox Windows 工具链，以及 MSYS2 UCRT64、GCC、Ninja、pkg-config、Python、GLib、Pixman、libslirp、OpenGL、EGL 和 dependencies.json 中指定的原版 SDL2。可用 CAGE_MSYS2_ROOT 指定 MSYS2 路径。运行时构建使用 CCBox 固定版本的 QEMU 和现有补丁，附加此目录的补丁。脚本不安装系统依赖。

```powershell
./scripts/dev-local.ps1 { ./scripts/gpu-display/build.ps1 }
```

输出位于新建的 `_output/gpu-build-*/app`。保留原 QEMU，配套程序位于 `resources/runtime/qemu/ccbox-gpu`。在隔离的测试会话中将 `CCBOX_TEST_GPU_RUNTIME` 设为该应用的绝对路径 `resources/runtime/qemu`，运行以下探测。未指定路径会跳过硬件项。

```powershell
./scripts/dev-local.ps1 -Test {
    Push-Location third_party/lima/pkg/driver/qemu
    try {
        go test -count=1 -v -run TestCCBoxHardwarePreflight graphics.go (Get-ChildItem ccbox_*.go | Where-Object Name -NotMatch other | ForEach-Object Name)
    } finally { Pop-Location }
}
```

客机维护是单独显式的操作。仅在已准备好的 Debian 测试客机内执行。要求支持 virtio_gpu 和 qemu_fw_cfg 的内核、Mesa 的 DRI 和 EGL、seatd、sway、swaymsg、xwayland、xrandr、python3-xlib、tigervnc-scraping-server 及原 Xtigervnc。推荐 xcompmgr。保留 display.py 与 maintain.sh 在同一目录，由维护人员在客机中运行 `sudo bash maintain.sh enable`。它检查现有显示服务和凭据，只为下一次正常启动准备 systemd 配置，不下载软件包、不自动更换内核或重启服务。撤回时在同一客机运行 `sudo bash maintain.sh disable`，删除本功能标记的配置并在下次正常启动恢复原服务，保留未被引用的辅助程序。

只在该开发应用进程及其后代中设置 `CCBOX_GPU_DISPLAY=1`。撤回时清除此进程环境变量，下次启动用普通 QEMU。没有配套程序、没有显卡、处于远程桌面会话、校验或探测失败时走原 VNC。未准备客机、没有启动 ID、Sway 或 Xwayland 启动失败时也使用 Xtigervnc。镜像进程单独退出时先重试两次。X 服务本身退出会导致浏览器重连，未保存的页面状态可能丢失。

QEMU 已打开磁盘后发生异常退出，不能在线切回 VNC。仅在实例目录记录 `ccbox-gpu-failed`，下一次启动退回原 QEMU，绝不自动重启虚拟机或同时打开磁盘。该标记会持续禁用可选路径。

## 发布前检查

1. 在 Intel、AMD 和 NVIDIA 硬件上分别验证 QMP、WHPX 实际启动、客机 3D 渲染器和浏览器合成。仅通过握手无法证明硬件加速生效。
2. 在同一测试负载下比较原 VNC、D3D12、Zink 和可选 blob 的帧时间、输入延迟、CPU 和提交内存。覆盖 100%、150%、200% 缩放、跨显示器、遮挡、最小化、锁屏、宽高切换及断连重连。
3. 验证缺失依赖、驱动不支持、镜像退出、DWM 重启和普通启动回退。确认输入与画面一致、页面内容不覆盖授权或支付窗口。
4. 参考 [Claude Cage a2410145](https://github.com/gege-tlph/Claude-Cage/tree/a2410145b66190dae2da225223a2874c53948905) 的设备选择、显示服务和合成方案。署名见 NOTICE 与 LICENSE。配套开发构建不属于现有安装包。对外发行前需核对 Mesa、DXIL、SDL2、virglrenderer 及构建依赖授权，备齐 QEMU 对应源码、补丁和构建说明，完成签名、打包及上述硬件验收。
