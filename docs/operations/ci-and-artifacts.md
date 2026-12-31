# 构建与产物管理

## 选对入口

在仓库 Actions 页面选择工作流。手动任务使用 **Run workflow**。日常检查不生成客户端安装包、基础镜像或官网预览附件。

| 目的 | 入口和条件 | 输出 |
| --- | --- | --- |
| 检查代码 | [checks.yml](../../.github/workflows/checks.yml)，推送到 main 或向 main 提交 PR | 仓库、品牌、版本、发布规则和工作流检查。按变更增加服务端测试、工作台 lint 和单测，结果写入日志 |
| 检查官网 | [www.yml](../../.github/workflows/www.yml)，有关路径变更 | 自动执行脚本测试、下载清单验证和静态检查。仅手动运行时构建预览并检查页面和 SEO |
| 测试客户端 | [ci.yml](../../.github/workflows/ci.yml)，手动 | 指定桌面平台的测试包、诊断记录 |
| 更新 Debian 镜像 | [ccbox-base-images.yml](../../.github/workflows/ccbox-base-images.yml)，手动 | 同一次运行的 amd64 与 arm64 镜像 |
| 准备正式候选 | [release-platforms.yml](../../.github/workflows/release-platforms.yml)，手动 | 固定提交、指定平台的候选文件及校验材料 |
| 组装官网发行文件 | [website-release.yml](../../.github/workflows/website-release.yml)，手动 | 校验指定发布运行的文件后生成网站产物 |
| 盘点存储 | [artifact-retention.yml](../../.github/workflows/artifact-retention.yml)，在 main 手动运行 | Summary 中按用途列出容量、近期到期情况、双架构镜像与签名输入，权限只读 |

功能分支直接推送不重复运行主线检查。提交 PR 时，源码和官网各自取消同一 PR 上被新提交取代的检查。变更范围不明确时源码检查覆盖 Go 和 UI 两组。已有的上游审查、搜索提交和 SEO 定时任务独立运行。SEO 分析可在临时目录构建网页，不触发桌面打包。

## 测试与发行

1. **测试单个平台**。在 Three-platform checks and test packages 中选择 `windows`、`macos`、`linux` 或 `all`。需要 Intel Mac 时选择 `macos` 或 `all` 并勾选 `macos_intel`。Windows 在 2022 和 2025 两个环境验证，成功包仅上传 2025 的一份。Mac 仍验证签名 ZIP，需要额外下载这份测试 ZIP 时才勾选 `upload_macos_zip`。
2. **生成安装包**。1.4.1 默认生成内置一份 Debian 13 镜像的首装包，工具联网安装。仅制作应用更新时勾选 `update_only`。详见[首次运行验收](../first-run.md)。
3. **发布前验收**。日常检查只覆盖部分模块。按目标版本验证各平台、已有用户环境升级和恢复，核对安装包、签名状态、摘要、对应源码及许可文件。只将正式流程中已验收的文件交给发布者。见[Linux 签名](../ccbox-linux-signing.md)和[网站部署](../../deploy/website/README.md)。
4. **区分下载与更新**。`www/src/data/editions.json` 记录按平台提供的安装包，`www/src/data/release.json` 管理独立的更新清单等信息。两处版本可能不同。仅更新清单时保留已审核的首装目录。构建产物中的 `downloads/installers.json` 保存按平台合并的首装候选目录。发布验收后将获批的首装记录及其独立 version、bundled 标记写回 editions.json，其余平台和历史完整包记录保持不变。不得用测试包或未签名安装包推进自动更新。

## 清理前检查

- 先盘点每个附件的 ID、来源运行、分支、状态、容量、摘要与到期时间。跳过正在运行或仍有下游任务依赖的文件。按附件 ID 复核后清理，保留运行日志，不整批删除工作流运行。
- 优先检查已完成任务的测试包、网站预览、失败候选和诊断报告。未知文件、正式包、候选包、源码、签名材料、网站发行附件、更新清单、标签及 GitHub Releases 均单独核对，不能仅凭名称自动删除。
- 保留 main 最近两次成功且完整的 Debian 13 双架构镜像。两份架构必须来自同一运行。另保留仍被发布计划引用的运行。核对 `scripts/base-image/`、`agent-vm.setup.sh`、工具版本和 Debian 模板的差异。需要新镜像时手动运行并先验收，再考虑淘汰旧镜像。
- 清理后重新分页列出附件，对照保留清单中的 ID、运行、大小及摘要，检查正式下载链接。Actions 依赖缓存另计，不能当作发行备份。删除附件后计费视图可能延迟更新。

| 新上传的附件 | 当前保留期 |
| --- | --- |
| 全量构建的临时介质副本、Windows 失败候选 | 1 天 |
| 测试包与网站预览 | 2 天 |
| 诊断报告 | 7 天 |
| 正式候选、签名输入与网站发行附件 | 14 天 |
| Debian 基础镜像 | 90 天 |

[保留期测试](../../scripts/artifact-retention.test.mjs)核对每个上传步骤。期限变更仅影响后续上传。GitHub 会在[保留期结束](https://docs.github.com/en/actions/how-tos/manage-workflow-runs/remove-workflow-artifacts)后删除附件。发行时同步将安装包、源码、签名、摘要、提交号及所需镜像存入受控长期存储并验证可恢复性。保留运行编号本身无法恢复已过期的附件。

## 设计参考

[Tauri 的代码检查](https://github.com/tauri-apps/tauri/blob/dev/.github/workflows/lint-js.yml)和[独立发布流程](https://github.com/tauri-apps/tauri/blob/dev/.github/workflows/publish-cli-js.yml)、[Zed 的测试](https://github.com/zed-industries/zed/blob/main/.github/workflows/run_tests.yml)和[发布](https://github.com/zed-industries/zed/blob/main/.github/workflows/release.yml)将验证与交付分开维护。[VS Code 的 Linux PR 测试](https://github.com/microsoft/vscode/blob/main/.github/workflows/pr-linux-test.yml)提供了独立检查入口的参考。CCBox 的离线介质较大，采用手动打包和按平台选择，保留多平台原生验证能力。
