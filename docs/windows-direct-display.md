# Windows 浏览器直绘实验

此原型用于验证 CCBox 的显示路径。保留随包 QEMU、现有客机 Xtigervnc、认证、VNC 传输、解码、输入、剪贴板和原有页面布局。参考 [Cage lite 的设备降级](https://github.com/gege-tlph/Claude-Cage/blob/a2410145b66190dae2da225223a2874c53948905/internal/vm/gpu_display.go) 与 [窗口合成](https://github.com/gege-tlph/Claude-Cage/blob/a2410145b66190dae2da225223a2874c53948905/desktop/windows/GpuHeads.cs) 的取舍，CCBox 现有 Windows 运行时只有 headless 显示后端。本实现不提供客机 VirGL、QEMU SDL 或独立 DWM 窗口。

本文只描述 WebGL2 直绘。另有独立构建、默认关闭的 [Windows 客机 GPU 输出](windows-gpu-display.md)，两项开关独立。

## 启用范围

默认关闭。在隔离的 Windows 测试进程中设置 `CCBOX_EXPERIMENTAL_DIRECT_DISPLAY=1`，仅在启动时为本地桌面会话的顶层 WebView2 提供开关。Linux 客机浏览器可以选择 WebGL2 画布，系统远程桌面会话启动时、独立桌面、移动端、网页客户端和其他客机沿用现有路径。取消进程变量后重启桌面即可关闭。该变量不写入用户配置。

## 实现和恢复

- 直接对保留内容的画布执行填充、纹理更新、透明叠加、区域复制与裁切。维持全图浏览器坐标与现有 CSS 缩放。调整大小时保留左上重叠区域，等待客机完整刷新。
- 保留原有图像队列的前后顺序。没有 WebGL2 或浏览器判定存在重大性能问题时直接使用原来的双画布。已绑定 WebGL2 后出现上下文丢失、绘制错误、尺寸超过设备限制或 1200 万像素，触发正常的显示重连，本页后续使用双画布。无需重启虚拟机。
- 使用 WebGL2 不能证明显卡硬件实际参与，也不保证节省显存。保留帧缓冲、纹理上传和逐帧错误检查都有开销。高负载下同一帧内分块更新可能短暂可见。禁止仅凭测试运行成功就默认开启。

## 验证

在隔离环境提供 `CAGE_BROWSER_TEST_PLAYWRIGHT` 模块入口和 `CAGE_BROWSER_TEST_CHROMIUM` 可执行文件后，运行 `node --test ui/scripts/direct-display.test.mjs ui/scripts/overlay-display.test.mjs`。测试专用画布允许软件 WebGL2，从而确定执行直绘、复制、裁切和故障路径。生产路径始终要求浏览器拒绝重大性能降级。

默认启用前需在可丢弃的 Windows 10 和 11 机器上做同版本对照。固定分辨率、显卡驱动、客机快照与页面内容，交替关闭和启用开关。连续滚动、视频播放、长页面和多次缩放各至少三轮，记录输入到画面延迟中位数和 P95、掉帧、CPU、GPU 与显存峰值。检查 100% 至 200% 混合缩放跨屏、遮挡、休眠恢复、RDP 切换、锁定和反复重连后的画面与资源释放。测试结果须区分实体显卡与软件渲染。
