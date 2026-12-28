# Windows 本地浏览器 GPU 输出

在 Windows x64 的“设置 → 通用 → 浏览器显示方式”中选择“自动（GPU 优先）”或“仅 VNC”。保存后下次启动环境时生效。默认使用自动模式，GPU 不可用时沿用 VNC。设置进程环境变量 `CCBOX_GPU_DISPLAY=0` 也可强制使用 VNC。已有的 [WebGL2 直绘](windows-direct-display.md) 只改变浏览器画布绘制。

当前状态按 Linux 浏览器显示服务的实际进程判断。GPU 输出需要 Sway、Xwayland 和 X0tigervnc 同时运行。使用 Xtigervnc 时，设置页显示 VNC 和检测到的原因。遇到检测超时可点击刷新。此处显示的是客机输出路径，无法据此确认单个网页的硬件加速状态。切换选项不会为已有 Debian 安装驱动或更换内核。不要为验证显卡重建、覆盖、克隆或迁移用户环境。

## 工作方式

- 范围为 Windows x64 本机连接的 x86_64 Linux 浏览器单屏。远程连接、独立桌面、手机和其他平台继续用原显示路径。
- 本地 Linux 浏览器解码等待期间，未读数据达到 2 MiB 时，客户端通知 VNC 服务端停止连续推送。客户端按顺序处理已发送的更新，收到服务端确认后按需请求增量画面。重新连接会重新协商。诊断日志用 `Local browser VNC decode backlog` 标识本次切换。
- Windows 端检查配套运行时的文件清单、DXGI、DXCore 和 D3D12 硬件能力。逐个候选启动不带磁盘、网络或用户套接字的暂停虚拟机，等待 QMP 握手、查询 prelaunch 并退出。每次限时 6 秒。校验和只用于发现文件损坏，不能替代受信任的发行签名。
- Intel 或集成显卡先用 D3D12。其他独显依次尝试 Zink 和 D3D12。额外设置 `CCBOX_GPU_BLOB=1` 后，可在 Zink 前尝试 1 GiB 的 hostmem 窗口。仅限 WHPX 且系统可提交内存至少为客机内存加 2 GiB。独立构建包括 virglrenderer 映射缓存类型检测、WHPX 映射切换重试和页面预填充补丁。未调整宿主机设置、客机 MTRR 或引导参数。
- 同一次启动的随机 ID 通过 fw_cfg 进入客机。显示服务只在 virtio-gpu 支持 3D 且仅有 Virtual-1 时启动 Sway 和根窗口模式的 [Xwayland](https://manpages.debian.org/trixie/xwayland/Xwayland.1.en.html)。[X0tigervnc](https://manpages.debian.org/trixie/tigervnc-scraping-server/X0tigervnc.1.en.html) 共享同一 X11 屏幕，沿用原回环端口 15900、VncAuth 和密码文件。保留像素传输及输入，仍有编码和传输开销。
- Windows 端仅接管对应 ID、窗口类型和当前应用配套进程路径均匹配的 SDL 窗口。DWM 按 WebView 的缩放和可见区域合成。调整分辨率时保留前一帧，页面被遮挡、失去可见性、心跳超时、连接切换、窗口挂起时撤掉缩略图，底层 VNC 继续工作。没有新增可操作的原生控件。

## 构建和默认选择

GitHub 的 Windows 工作流在临时 UCRT64 环境安装固定版本原生 SDL2，按 CCBox 锁定的 QEMU 源码和补丁构建 GPU 运行时。开发和发布构建使用同一份校验逻辑，将它放在 `resources/runtime/qemu/ccbox-gpu`，原 QEMU 仍位于上级目录。安装入口、产品标识和更新方式保持原样。单独的 ccbox-gpu.yml 和 ccbox-display-fixture.yml 工作流供手动构建测试材料，未发布正式安装包。

本机可在准备好 UCRT64 工具链、Python、Ninja、pkg-config、GLib、Pixman、libslirp、libepoxy、virglrenderer 开发依赖和指定 SDL2 后运行以下命令。可用 CAGE_MSYS2_ROOT 指定 MSYS2 目录。

```powershell
./scripts/dev-local.ps1 { ./scripts/gpu-display/build.ps1 }
```

若已从可信构建取得 GPU 目录，先核对 GitHub Actions 压缩包摘要，再给标准构建传入 `CCBOX_GPU_RUNTIME` 目录和对应 `display.json` 的 SHA-256 值 `CCBOX_GPU_MANIFEST_SHA256`。开发机未提供 GPU 文件时仍可以构建原 VNC 应用。没有独立运行时、远程桌面、显卡不支持、校验或探测失败时使用原始 QEMU。自动判断不需要用户设置任何环境变量。

客机侧要求有 virtio_gpu、qemu_fw_cfg、Mesa 的 DRI 和 EGL、正在工作的 seatd、sway、swaymsg、xwayland、xrandr、python3-xlib、tigervnc-scraping-server 以及原 Xtigervnc。推荐 xcompmgr。Windows 在正常启动和恢复时检查这些能力，在支持的环境中用 `/run` 下的临时配置接入原服务。下次冷启动会重新评估。已有显示服务覆盖配置和用户显式选择的软件渲染优先。仅缺少客机能力、启动 ID、Sway 或 Xwayland 时仍使用原 Xtigervnc。镜像单独退出会先重试两次。X 服务退出可能导致浏览器重连。

此功能不会在应用升级中安装软件包、更换云内核或修改系统引导参数。未具备这些依赖的现有客机仍用 VNC。此前使用 maintain.sh enable 的测试环境保留原显式配置，可在原客机中用 `sudo bash maintain.sh disable` 撤回持久配置。若要完全禁用自动选择，应在启动应用之前设置 `CCBOX_GPU_DISPLAY=0`。

## 新建 Debian 客机

默认 Debian 13 genericcloud 的 cloud-amd64 内核没有 virtio_gpu。Windows x64 的新基础客机收到本次 GPU 启动标识后，在原有 setup 阶段安装 [显示依赖](../scripts/gpu-display/debian-packages.txt)。缺少模块时同时安装 Debian linux-image-amd64，保留原云内核。Debian 的内核包生成 initrd 并更新启动菜单，CCBox 仍按原流程关停模板、创建用户客机。未新增手动重启或安装向导步骤。没有 GPU 标识、用户指定软件渲染或关闭 WebGL 时跳过此步骤。可选包无法取得时保留 VNC。

新构建的 amd64 离线基础镜像在制备时加入同一份软件包清单和通用内核。旧的离线镜像不会在首次启动时联网补包，发布带 GPU 的完整安装包时需要使用新构建和校验过的基础镜像。桌面应用升级、普通启动、恢复以及组件同步均不执行上述安装操作。

Debian 会在 /run 使用 noexec。显示服务通过 /usr/bin/python3 -I 读取本次启动脚本，浏览器服务仅在自己的挂载命名空间中启用只读 xrandr 适配器。系统挂载参数、原始可执行文件与 VNC 登录方式保持不变。

## Debian 和 Chromium 端到端实机验收

在启用 WHPX 的 Windows x64 机器上使用带 GPU 运行时的开发构建。测试在临时写入层中启动仓库锁定的 Debian 镜像，通过 [测试介质工作流](https://github.com/JackNiu2026/ccbox/actions/runs/52233362920) 生成的只读 APT 仓库提供依赖。网络使用 QEMU restrict=on，不映射宿主端口或共享目录。只运行基础客机的依赖安装和 CCBox 生成的 setup、start、resume 脚本，不执行 Windows 安装器、外部账号登录或付款。

将以下环境变量指向工作区内的绝对路径，先按 GitHub Actions 的摘要验证下载包，再解压测试介质。

| 变量 | 内容 |
| --- | --- |
| CCBOX_TEST_GPU_RUNTIME | 开发版应用的 resources/runtime/qemu 目录 |
| CCBOX_QA_DEBIAN | 仓库固定版本的原始 Debian 13 genericcloud amd64 qcow2 |
| CCBOX_QA_EDITOR | tool-versions.env 对应的 amd64 code-server deb |
| CCBOX_TEST_PACKAGES | 测试介质中的 packages.iso |
| CCBOX_TEST_PACKAGES_SHA256 | 构建日志中 packages.iso 的 SHA-256 |

```powershell
./scripts/dev-local.ps1 -Test {
    go test -tags=e2e -count=1 -timeout 35m -v ./tests/gpu/full
}
```

验证包括新模板、首次启动、恢复、缺失 seatd 与宿主故障标记。测试使用真实 systemd 服务和认证后的 CCBox 浏览器接口打开本地页面，检查 WebGL 2 渲染器、实际像素以及缩放后的 RFB 图像和键盘事件。在 GTX 1660 Ti 上观察到 Chromium 156 使用 ANGLE、virgl、Zink 和 NVIDIA，返回预期的绿色像素。降级时只要求 Chromium 页面与原 VNC 可用。

## 无磁盘实机验收

参见 [Windows 运行时构建](https://github.com/JackNiu2026/ccbox/actions/runs/52228786519) 和 [Debian 测试环境构建](https://github.com/JackNiu2026/ccbox/actions/runs/52229051132)。专用测试机使用 WHPX 与 NVIDIA GeForce GTX 1660 Ti。未设置启用变量时，客机 glxinfo 返回 virgl、Zink 和 NVIDIA。模拟 Vulkan 不可用后，D3D12 也返回这块物理显卡。两条路径分别通过 OpenGL 连续绘制、DWM 绑定和撤下、VncAuth、像素读回及键盘输入。没有 GPU 运行时和未启动 seatd 两种情况均回退到原 VNC。测试镜像不连接网络和用户磁盘。测试直接启动显示服务程序，没有运行完整用户工作台的 systemd 启动和真实浏览器负载，帧数不能代表实际应用加速比。

将测试材料放入工作区的 _output 目录。CCBOX_TEST_GRAPHICS_FIXTURE 指向含 vmlinuz 和 initrd.gz 的目录，CCBOX_TEST_HEADLESS 指向原 QEMU 的目录，CCBOX_TEST_GPU_RUNTIME 指向含 share 和 ccbox-gpu 子目录的 QEMU 目录。CCBOX_TEST_DWM_APP 指向在同一应用根目录编译的 CCBox.Windows.Tests.exe，以便核对源窗口来自当前应用。设置这些测试变量后运行以下命令。

```powershell
./scripts/dev-local.ps1 -Test {
    $env:CCBOX_TEST_SOURCE = $PWD.Path
    Push-Location third_party/lima/pkg/driver/qemu
    try {
        go test -count=1 -v graphics.go graphics_test.go cpu_windows_amd64.go (Get-ChildItem ccbox_*.go | Where-Object Name -NotMatch other | ForEach-Object Name)
    } finally { Pop-Location }
}
```

## 异常退出

QEMU 已打开磁盘后发生异常退出，不能在线切回 VNC。仅在实例目录记录 `ccbox-gpu-failed`，下一次启动退回原 QEMU，绝不自动重启虚拟机或同时打开磁盘。该标记会持续禁用可选路径。

## 发布前检查

1. 在 Intel、AMD 和 NVIDIA 硬件上分别验证 QMP、WHPX 实际启动、客机 3D 渲染器和浏览器合成。仅通过握手无法证明硬件加速生效。
2. 在同一测试负载下比较原 VNC、D3D12、Zink 和可选 blob 的帧时间、输入延迟、CPU 和提交内存。覆盖 100%、150%、200% 缩放、跨显示器、遮挡、最小化、锁屏、宽高切换及断连重连。
3. 验证缺失依赖、驱动不支持、镜像退出、DWM 重启和普通启动回退。确认输入与画面一致、页面内容不覆盖授权或支付窗口。
4. 参考 [Claude Cage a2410145](https://github.com/gege-tlph/Claude-Cage/tree/a2410145b66190dae2da225223a2874c53948905) 的设备选择、显示服务和合成方案。署名见 NOTICE 与 LICENSE。配套开发构建不属于现有安装包。对外发行前需核对 Mesa、DXIL、SDL2、virglrenderer 及构建依赖授权，备齐 QEMU 对应源码、补丁和构建说明，完成签名、打包及上述硬件验收。
