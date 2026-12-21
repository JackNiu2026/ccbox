import type { CCBoxLocale } from './languages';
const zh = {
  questions: ['国内软件也得走代理？','时区和语言也要改？','MCP 能碰到本机应用吗？'],
  problems: ['全局代理可能拖慢网盘下载，也可能让视频遇到地区限制。','系统时间会影响日历。网页还能读到浏览器语言和时区。','本机工具一旦获得桌面或文件权限，就可能接触项目以外的资料。'],
  answers: ['只给 CCBox 配线路','单独设置时区和语言','让工具留在独立系统内'],
  benefits: ['本机继续用原来的网络，工作台走你指定的代理。','跟随出口 IP 或手动指定，本机日历和界面保持原样。','按需共享指定项目。外接 MCP 服务仍受你授予的权限约束。'],
  scanTitle: '每一次启动', scanLine: '都经过 11 项环境检测', demo:'检测演示', pass:'通过', running:'正在检查', done:'检测完成', replay:'重新演示', more:'查看全部检测项', hide:'收起说明',
  sample:'示例数据', users:'账号列表', quota:['5 小时用量','7 天用量'], mode:'均衡分配', order:'按列表顺序', assigned:'新终端分配给', history:'接续分组', same:'项目组 A', switch:'切换并恢复历史', switchNote:'新账号恢复历史前，先确认授权并等待工具结束。', plan:'工作订阅', spare:'备用订阅',
  privacy:['让 Claude 专注工作','让电脑保持原样'], host:'本机应用', desktop:'独立系统', share:'授权共享目录', permission:'共享指定项目', network:'独立网络与系统', identity:'账号与订阅由你管理',
  safety:['在独立系统中使用浏览器、终端和 Claude。时区、语言和线路都能单独设置。','只把需要的文件夹交给工作台。对共享文件的修改会写回本机，未共享的目录默认留在外面。','使用自己的 Claude 账号和代理。原有订阅可以继续使用，CCBox 不出售账号或代充值。'],
  gallery:['工作台','首次启动','线路管理','检查详情'], recommended:'推荐', best:'首次使用推荐', newLabel:'新版预告', current:'下载当前版', need:'请先确认 Mac 芯片', equal:'两种安装包的核心功能相同。使用 Claude 需自备账号与代理。', previewNote:'完整版和轻量版尚未发布。下方提供当前版本下载。', formats:['完整版','轻量版'],
  packLines:[['内置 Debian 13 系统镜像','预装浏览器、编辑器和基础工具','先进入工作台，再启动环境'],['安装程序体积更小','按向导选择存储位置和线路','首次使用时在线安装环境组件']],
  reasons:['想少做配置就选它。首次启动需要下载的组件更少，仍需联网检查。','适合网络稳定的用户。先下载小安装包，再按自己的节奏准备环境。'],
  why:['为什么推荐','适合谁'], previewButton:['预览完整版安装','预览轻量版安装'], start:['进入工作台 → 打开开关 → 配置线路并完成检测','选择存储位置 → 配置线路 → 在线安装并完成检测'],
  historyLink:'更新日志', loading:'安装流程预览', launch:'运行位置', still:'当前版本', feedback:'大家怎样使用 CCBox', scope:'出口 IP 由你提供的线路决定。', checkTitle:'11 项检测说明', chip:'芯片', sub:'一台电脑  两套环境'
};
export const show: Record<CCBoxLocale, typeof zh> = {
  zh,
  'zh-TW': {
    questions:['本機軟體也得走代理？','時區和語言也要改？','MCP 能操作本機應用嗎？'],
    problems:['全域代理可能拖慢雲端硬碟下載，影片也可能遇到地區限制。','系統時間會影響行事曆。網頁還能讀到瀏覽器語言和時區。','本機工具若有桌面或檔案權限，可能接觸專案以外的資料。'],
    answers:['只為 CCBox 設定線路','單獨設定時區與語言','讓工具留在獨立系統內'],
    benefits:['本機繼續用原本的網路，工作台走你指定的代理。','跟隨出口 IP 或手動指定，本機行事曆和介面維持原樣。','按需共用指定專案。外接 MCP 服務仍受你授予的權限約束。'],
    scanTitle:'每一次啟動',scanLine:'都經過 11 項環境檢測',demo:'檢測示範',pass:'通過',running:'正在檢查',done:'檢測完成',replay:'重新示範',more:'查看全部檢測項目',hide:'收起說明',
    sample:'範例資料',users:'帳號清單',quota:['5 小時用量','7 天用量'],mode:'均衡分配',order:'按清單順序',assigned:'新終端機分配給',history:'接續群組',same:'專案群組 A',switch:'切換並還原歷史',switchNote:'新帳號還原歷史前，請確認授權並等待工具結束。',plan:'工作訂閱',spare:'備用訂閱',
    privacy:['讓 Claude 專注工作','讓電腦維持原樣'],host:'本機應用',desktop:'獨立系統',share:'授權共用目錄',permission:'共用指定專案',network:'獨立網路與系統',identity:'帳號與訂閱由你管理',
    safety:['在獨立系統中使用瀏覽器、終端機和 Claude。時區、語言和線路都能單獨設定。','只將需要的資料夾交給工作台。共用檔案的修改會寫回本機，未共用的目錄預設不會開放。','使用自己的 Claude 帳號和代理。可繼續使用原訂閱，CCBox 不出售帳號或代儲值。'],
    gallery:['工作台','首次啟動','線路管理','檢查詳情'],recommended:'推薦',best:'首次使用推薦',newLabel:'新版預告',current:'下載目前版本',need:'請先確認 Mac 晶片',equal:'兩種安裝包核心功能相同。使用 Claude 需自備帳號與代理。',previewNote:'完整版和輕量版尚未發布。下方提供目前版本下載。',formats:['完整版','輕量版'],
    packLines:[['內建 Debian 13 系統映像檔','預裝瀏覽器、編輯器和基礎工具','先進入工作台，再啟動環境'],['安裝程式體積更小','依指引選擇儲存位置和線路','首次使用時連線安裝環境元件']],
    reasons:['希望減少設定就選它。首次啟動需下載的元件較少，仍需連線檢查。','適合網路穩定的使用者。先下載小安裝包，再按自己的步調準備環境。'],
    why:['推薦理由','適合誰'],previewButton:['預覽完整版安裝','預覽輕量版安裝'],start:['進入工作台 → 開啟開關 → 設定線路並完成檢測','選擇儲存位置 → 設定線路 → 線上安裝並完成檢測'],
    historyLink:'更新日誌',loading:'安裝流程預覽',launch:'執行位置',still:'目前版本',feedback:'大家怎麼使用 CCBox',scope:'出口 IP 由你提供的線路決定。',checkTitle:'11 項檢測說明',chip:'晶片',sub:'一台電腦  兩套環境'
  },
  en: {
    questions:['A proxy for every app?','Change your system clock?','Can MCP reach your desktop?'],problems:['A global proxy can slow down downloads and limit regional content.','Changing the clock affects your calendar. Websites can see your browser language and time zone.','Desktop and file access may give local tools access beyond your project.'],
    answers:['Route CCBox separately','Keep local settings','Run tools in a separate OS'],benefits:['Your apps stay on their usual connection. CCBox uses the proxy you choose.','Sync with the exit IP or configure the workspace manually. Your local calendar stays the same.','Choose which folders to share. External MCP services keep the permissions you grant them.'],
    scanTitle:'Every startup',scanLine:'11 environment checks',demo:'Simulation',pass:'Passed',running:'Checking',done:'Checks complete',replay:'Replay',more:'See all checks',hide:'Hide details',
    sample:'Sample data',users:'Accounts',quota:['5-hour usage','7-day usage'],mode:'Balanced',order:'List order',assigned:'Next terminal',history:'Handoff group',same:'Project A',switch:'Switch and restore history',switchNote:'Confirm access and wait for active tools to finish before handing off.',plan:'Work',spare:'Backup',
    privacy:['Let Claude focus','Keep your setup intact'],host:'Local apps',desktop:'Isolated OS',share:'Shared folder',permission:'Share selected projects',network:'Independent system and network',identity:'Use your own subscription',
    safety:['Run Claude, the browser and terminal in a separate OS with its own time zone, language and proxy.','Share only the folders you need. Changes to shared files apply on your computer. Other directories stay outside by default.','Bring your own Claude account and proxy. Keep your existing subscription. CCBox does not sell accounts or process top-ups.'],
    gallery:['Dashboard','Setup','Routes','Checks'],recommended:'Recommended',best:'Best for first use',newLabel:'Coming soon',current:'Download current version',need:'Choose your Mac chip',equal:'Both editions have the same core features. Bring your own account and proxy.',previewNote:'Full and Lite are not yet released. Download the current version below.',formats:['Full','Lite'],
    packLines:[['Debian 13 image included','Browser, editor and tools preinstalled','Open the dashboard before setup'],['Smaller installer','Choose your storage and route','Download components during setup']],
    reasons:['For a simpler setup with fewer initial downloads. Online checks still apply.','For reliable connections. Download a small installer and set up the environment later.'],
    why:['Why Full','Who it suits'],previewButton:['Preview Full setup','Preview Lite setup'],start:['Dashboard → Power on → Select route and check','Choose storage → Select route → Install and check'],
    historyLink:'Releases',loading:'Setup preview',launch:'Runs on',still:'Current release',feedback:'How people use CCBox',scope:'Your proxy determines the exit IP.',checkTitle:'All 11 checks',chip:'Chip',sub:'One computer. Two environments.'
  }
};
