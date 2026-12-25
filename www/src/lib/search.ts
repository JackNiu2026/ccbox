import {published} from './release';
import {editionCatalog} from './edition-catalog';

// The manual catalog may be ahead of the automatic update channel.
export const downloadVersion = editionCatalog(published)?.version ?? published.version;
export const homeSearch = {
  zh: ['CCBox 官网 - Claude Code 独立运行环境与工作台','在 CCBox 中使用 Claude Code、Claude Desktop 和 Claude 网页版。为工作台单独设置网络、时区与语言，按目录共享本机项目，管理多个账号。支持 Windows、macOS 和 Linux。'],
  'zh-TW': ['CCBox 官網 - Claude Code 獨立執行環境與工作台','使用 CCBox 為 Claude Code、Claude Desktop 和網頁版設定獨立網路、時區與語言。按資料夾共用本機專案，管理多個帳戶。支援 Windows、macOS 和 Linux。'],
  en: ['CCBox – Isolated Workspace for Claude Code & Claude Desktop','Run Claude Code, Claude Desktop and Claude on the web in a separate workspace. Choose network settings, time zone and shared project folders on Windows, macOS or Linux.'],
};
export const guideTitles:Record<string,string> = {
  index:'CCBox 使用教程与快速入门',
  installation:'CCBox 安装教程与首次启动 | Windows、Mac、Linux',
  workbench:'Claude Code 工作台、终端与项目文件共享',
  network:'CCBox 网络与代理配置、出口验证及时区设置',
  accounts:'Claude Code 多账号管理与订阅额度查询',
  settings:'CCBox 客户端设置与环境选项',
  browser:'CCBox 浏览器、Cookie 与网站数据管理',
  desktop:'在 CCBox 中安装和使用 Claude Desktop',
  'guest-systems':'CCBox 客机系统选择与兼容性',
  cloud:'将 CCBox 部署到 Linux VPS 与 SSH 连接指南',
  maintenance:'CCBox 升级、数据备份与资源管理',
  mobile:'手机配对 CCBox 与远程会话说明',
  agent:'通过 Agent 配置 CCBox 与诊断环境',
  tailscale:'CCBox 连接 Tailscale 私网与 SSH 服务',
  troubleshooting:'CCBox 常见问题 | 安装、网络与启动故障排查',
};
