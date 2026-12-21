import type { CCBoxLocale } from './languages';
const zh = {
  comparison: {
    columns: ["常见痛点","VPS 方案","本机方案","CCBox 方案"],
    intro: "本机文件直接用，网络和权限单独管。",
    rows: [
      ["公司限制项目外传","远程开发通常要把代码同步到服务器，可能不符合公司规定。","文件留在本机，Claude 和办公软件共用同一套系统。","项目留在本机","把选定目录共享给本地虚拟机，无需把整个项目传到 VPS。"],
      ["大文件反复同步","素材、数据集越大，上传和取回文件的等待时间越长。","直接读写本机文件，若另建隔离副本则需同步修改。","直接修改原文件","把项目目录设为读写，Claude 改完就能在本机编辑器里看到。"],
      ["MCP 工具权限过宽","服务器无法直接调用本机 MCP，通常需要另行部署或连接。","给 MCP 工具过多权限，它就可能读到项目以外的资料。","按目录授权","工具在独立系统中运行。共享目录可设为只读、读写或禁止访问。"],
      ["全局代理影响办公","服务器独立联网，远程桌面的流畅度取决于连接质量。","全局代理可能拖慢网盘下载，影响公司内网访问。","只给工作台配线路","Claude 走指定线路，内网和网盘继续用本机网络。"],
      ["时区和语言冲突","可以单独配置服务器，但要维护远程工作环境。","改动系统时区和语言，日历和其他应用也可能跟着变。","保留本机设置","工作台时区和语言可随出口 IP 同步，也能手动指定。"],
    ],
    note: "以上对比采用 CCBox 本地虚拟机。提交给 Claude 的内容仍会发送到云端，请遵守公司的数据使用规定。",
  },
  scanTitle: '每一次启动', scanLine: '都经过 11 项环境检测', demo:'检测演示', pass:'通过', running:'正在检查', done:'检测完成', replay:'重新演示',
  sample:'示例数据', users:'账号列表', quota:['5 小时用量','7 天用量'], mode:'均衡分配', order:'按列表顺序', assigned:'新终端分配给', history:'接续分组', same:'项目组 A', switch:'切换并恢复历史', switchNote:'新账号恢复历史前，先确认授权并等待工具结束。', plan:'工作订阅', spare:'备用订阅',
  privacy:['让 Claude 专注工作','让电脑保持原样'], host:'本机应用', desktop:'独立系统', share:'授权共享目录', permission:'共享指定项目', network:'独立网络与系统', identity:'账号与订阅由你管理',
  safety:['在独立系统中使用浏览器、终端和 Claude。时区、语言和线路都能单独设置。','只把需要的文件夹交给工作台。对共享文件的修改会写回本机，未共享的目录默认留在外面。','使用自己的 Claude 账号和代理。原有订阅可以继续使用，CCBox 不出售账号或代充值。'],
  recommended:'推荐', formats:['完整版','轻量版'], historyLink:'更新日志', feedback:'大家怎样使用 CCBox', checkTitle:'11 项检测说明', sub:'一台电脑  两套环境'
};
export const show: Record<CCBoxLocale, typeof zh> = {
  zh,
  'zh-TW': {
    comparison: {
      columns: ["常見痛點","VPS 方案","本機方案","CCBox 方案"],
      intro: "本機檔案直接用，網路與權限分開管。",
      rows: [
        ["公司限制專案外傳","遠端開發通常要把程式碼同步到伺服器，可能不符合公司規定。","檔案留在本機，Claude 與辦公軟體共用同一套系統。","專案留在本機","只把選定的目錄共用給本機虛擬機，省去上傳到 VPS 這一步。"],
        ["大檔案反覆同步","素材、資料集越大，上傳和取回檔案的等待時間越長。","讀寫本機檔案很快，但另建隔離副本時要自己同步修改。","直接修改原始檔案","把專案目錄設為讀寫，Claude 改完就能在本機編輯器裡看到。"],
        ["MCP 工具權限過大","伺服器無法直接呼叫本機 MCP，通常需要另行部署或連線。","給 MCP 工具過多權限，就可能讀到專案以外的資料。","自行決定共用範圍","工具在獨立系統裡執行。本機目錄可逐一設定唯讀、讀寫或禁止存取。"],
        ["全域代理影響辦公","遠端伺服器單獨連網，使用遠端桌面時還要看連線品質。","全域代理可能拖慢雲端硬碟下載，影響公司內網存取。","只為工作台設定線路","本機程式繼續使用原本的網路，邊用 Claude 邊存取內網和雲端硬碟。"],
        ["時區和語言衝突","可以單獨設定伺服器，但要維護遠端工作環境。","變更系統時區和語言，行事曆和其他應用程式也可能跟著變。","保留本機設定","時區和語言可隨出口 IP 同步，也能手動指定。本機行事曆和介面保持原樣。"],
      ],
      note: "以上比較採用 CCBox 本機虛擬機。提交給 Claude 的內容仍會傳送到雲端，請遵守公司的資料使用規定。",
    },
    scanTitle:'每一次啟動',scanLine:'都經過 11 項環境檢測',demo:'檢測示範',pass:'通過',running:'正在檢查',done:'檢測完成',replay:'重新示範',
    sample:'範例資料',users:'帳號清單',quota:['5 小時用量','7 天用量'],mode:'均衡分配',order:'按清單順序',assigned:'新終端機分配給',history:'接續群組',same:'專案群組 A',switch:'切換並還原歷史',switchNote:'新帳號還原歷史前，請確認授權並等待工具結束。',plan:'工作訂閱',spare:'備用訂閱',
    privacy:['讓 Claude 專注工作','讓電腦維持原樣'],host:'本機應用',desktop:'獨立系統',share:'授權共用目錄',permission:'共用指定專案',network:'獨立網路與系統',identity:'帳號與訂閱由你管理',
    safety:['在獨立系統中使用瀏覽器、終端機和 Claude。時區、語言和線路都能單獨設定。','只將需要的資料夾交給工作台。共用檔案的修改會寫回本機，未共用的目錄預設不會開放。','使用自己的 Claude 帳號和代理。可繼續使用原訂閱，CCBox 不出售帳號或代儲值。'],
    recommended:'推薦', formats:['完整版','輕量版'], historyLink:'更新日誌', feedback:'大家怎麼使用 CCBox', checkTitle:'11 項檢測說明', sub:'一台電腦  兩套環境'
  },
  en: {
    comparison: {
      columns: ["Common concerns","Remote VPS","On your computer","CCBox"],
      intro: "Keep files local and give Claude its own connection while your other apps stay on their usual network.",
      rows: [
        ["Project policies","Copying code to a remote server may conflict with company policy.","Files stay local, but Claude shares an operating system with your work apps.","Keep projects on your computer","Share selected folders with a local VM. No project upload to a VPS."],
        ["Large file transfers","Large assets and datasets take time to upload and retrieve.","Local edits are fast. Separate working copies require syncing.","Edit the original files","Grant write access to a shared folder and see changes in your usual editor."],
        ["MCP permissions","Local MCP services need a separate connection or a server deployment.","Broad permissions can expose files outside your project.","Choose what tools can access","Run tools in a separate OS. Set each shared folder to read-only, read-write or blocked."],
        ["Office connectivity","The server has its own connection. Remote desktop performance depends on the link.","A system-wide proxy can slow down downloads or disrupt intranet access.","Route only the workspace","Use Claude while your other apps reach the intranet and cloud drives over their usual connection."],
        ["Time zone and language","Settings are separate but you maintain a remote environment.","System changes can affect your calendar and other applications.","Keep your desktop settings","Sync the workspace with the exit IP or set its time zone and language manually."],
      ],
      note: "This comparison covers the local CCBox VM. Content sent to Claude still goes to the cloud. Follow your company’s data policy.",
    },
    scanTitle:'Every startup',scanLine:'11 environment checks',demo:'Simulation',pass:'Passed',running:'Checking',done:'Checks complete',replay:'Replay',
    sample:'Sample data',users:'Accounts',quota:['5-hour usage','7-day usage'],mode:'Balanced',order:'List order',assigned:'Next terminal',history:'Handoff group',same:'Project A',switch:'Switch and restore history',switchNote:'Confirm access and wait for active tools to finish before handing off.',plan:'Work',spare:'Backup',
    privacy:['Let Claude focus','Keep your setup intact'],host:'Local apps',desktop:'Isolated OS',share:'Shared folder',permission:'Share selected projects',network:'Independent system and network',identity:'Use your own subscription',
    safety:['Run Claude, the browser and terminal in a separate OS with its own time zone, language and proxy.','Share only the folders you need. Changes to shared files apply on your computer. Other directories stay outside by default.','Bring your own Claude account and proxy. Keep your existing subscription. CCBox does not sell accounts or process top-ups.'],
    recommended:'Recommended', formats:['Full','Lite'], historyLink:'Releases', feedback:'How people use CCBox', checkTitle:'All 11 checks', sub:'One computer. Two environments.'
  }
};
