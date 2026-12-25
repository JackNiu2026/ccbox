# CCBox 官网 SEO 发布与验收

## 配置

静态网站继续由 www 构建。不要用预览目录覆盖正式的 downloads 目录、API 路由或更新源。只有根站首页输出公开验证标签。平台给出的整段 HTML 只取 content 的值。

| GitHub Actions 配置 | 类型 | 用途 |
| --- | --- | --- |
| SITE_URL | Variable | https://ccbox.org/ |
| GOOGLE_SITE_VERIFICATION | Variable | Search Console 网址前缀资源的 HTML 标签内容。已有 DNS 域名验证可省略 |
| BAIDU_SITE_VERIFICATION | Variable | 百度搜索资源平台的 HTML 标签内容 |
| GA_MEASUREMENT_ID | Variable | 对应官网 GA4 数据流的 G- 开头衡量 ID |
| BAIDU_PUSH_TOKEN | Secret | 仅提交任务读取，禁止置入 PUBLIC_ 变量、静态文件或日志 |
| BAIDU_AUTO_PUSH | Variable | 手动验收成功后才设为 true |

两个官网工作流将公开配置传给 Astro。配置改变后重新构建。未填写 GA4 ID 时页面不加载统计，隐私页也会显示当前关闭。统计配置启用前在 GA4 数据流核对增强型衡量设置，确保遵循相应的隐私政策。download_click 只代表点击。不要按该事件报告安装成功数。

## 域名和发布

1. 核对 www 的 A、AAAA 或 CNAME 指向为官网提供 HTTPS 的入口，确保公开端口可达。若公网入口是 CDN，证书与重定向也要在该入口处理。
2. 使用 Caddy 时，保留生产配置备份并确认没有重复 www 站点。在现有 Caddyfile 的顶层导入 www-redirect.caddy。它只负责 www 地址，不应替换主站、账户服务、下载站或反向代理。
3. 对合并后的完整配置运行 caddy validate。成功后再 reload。检查 HTTPS 证书和 https://www.ccbox.org/docs/network/?from=verify 的 308 响应，目标应为 https://ccbox.org/docs/network/?from=verify 。失败时还原原配置并 reload。
4. 站点静态内容按原发布流程切换。核对根站、三种语言、下载、文档、功能、教程、方案对比、robots.txt、sitemap.xml、docs/search.json 返回 200，不存在的页面返回 404。保留已签名资源、独立更新通道和原有服务。异常时回退到前一个静态版本。
5. 进入 Google Search Console 验证对应资源并提交 https://ccbox.org/sitemap.xml 。使用网址检查抽查首页、下载和新文章。百度搜索资源平台验证同一站点，执行抓取诊断并在有权限时提交站点地图。不把验证标签写入页面视作已验证。

## 百度增量推送

Published website search submission 工作流只读取已发布的正式站点。手动运行默认只检查。首次以空状态运行会列出全部公开页面。下载 changed-public-pages 产物确认范围，正式提交时再选 submit。工作流在收到完整成功响应后保存成功状态，成功缓存失效时将重新全量比较，手动重置缓存前先检查配额。

自动模式在生产部署成功事件及定时检查时读取线上 Sitemap。只比较状态正常、规范网址匹配且允许索引的页面。发版前的页面不会因提交代码而被推送。部署流程未产生 deployment_status 时由定时检查覆盖，也可发布成功后手动触发。

接口证书失败、重定向或部分拒收时不会放宽 TLS 检查。可通过 pending.txt 在百度后台核对和补交。部分成功时先检查平台记录以免重复提交。百度的索引与排名另在平台确认。外部提交失败不影响静态网站或客户端发布。

## 本地复核

在 PowerShell 7 于仓库根目录运行。临时目录和缓存由开发脚本设置。

```powershell
./scripts/dev-local.ps1 { npm.cmd --prefix www run build }
./scripts/dev-local.ps1 -Test {
  node scripts/check-ccbox-brand.mjs
  npm.cmd --prefix www run check
  node --test www/scripts/*.test.mjs
  node www/scripts/check-site.mjs
  node www/scripts/check-seo.mjs
}
```

使用已有浏览器测试环境时，设置 CAGE_SITE_URL 为本地预览地址，执行 guide-smoke.mjs 和 downloads-smoke.mjs。seo-smoke.mjs 只针对带测试 GA4 ID 的本地构建，阻止全部外部请求。切勿发布模拟构建。最终构建用正式配置重新生成。
