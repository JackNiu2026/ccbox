import type { CCBoxLocale } from './languages';
const zh = {
  comparison: {
    columns: ["常见问题","VPS 方案","本机方案","CCBox 方案"],
    intro: "Claude 独立运行，本机设置不变。",
    rows: [
      ["无法更改时区和语言","服务器可以单独设置，使用 Claude 时需要连接远程环境。","公司电脑可能限制更改。即使能改，也会影响日历和其他应用。","只改工作台的时区和语言","可跟随网络出口自动同步，也能手动设置。本机日历和界面保持原样。"],
      ["文件不允许传到外网","通常要把项目同步到外部服务器，可能违反公司规定。","可以直接打开本机文件，工具能读取的范围取决于本机权限。","无需把项目上传到 VPS","只将选定目录共享给本地虚拟机，按需设为只读或读写。"],
      ["全局模式无法使用国内软件","代理可设在服务器上，但使用远程桌面时，连接延迟会影响操作。","全局代理可能拖慢国内网盘下载，导致视频受限或内网无法访问。","只给工作台配线路","Claude 走指定线路，国内软件和公司内网继续使用本机网络。"],
      ["需要用到 MCP 调用某些软件","无法直接调用本机软件，通常要在服务器上另装软件和 MCP 服务。","可以复用本机软件，但授权过宽时，工具也可能接触其他应用和文件。","在独立系统中调用软件","可用 MCP 操作虚拟机里的浏览器等兼容软件，默认不接入本机应用。"],
    ],
    note: "使用本地虚拟机时，项目无需上传至 VPS。Claude 处理的内容仍可能发送到云端，请勿提交禁止外传的资料。",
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
      columns: ["常見問題","VPS 方案","本機方案","CCBox 方案"],
      intro: "Claude 獨立執行，本機設定不變。",
      rows: [
        ["無法更改時區和語言","可單獨設定伺服器的時區和語言，日常工作要切換到遠端環境。","公司電腦可能限制變更。即使能改，也會影響行事曆和其他應用程式。","只改工作台的時區和語言","可隨網路出口自動同步，也能手動設定。本機行事曆和介面保持原樣。"],
        ["檔案不允許傳到外網","遠端開發通常要先將專案同步到外部伺服器，可能不符合公司規定。","可以直接開啟本機檔案，工具可讀取的範圍取決於本機權限。","無需把專案上傳到 VPS","只將選定目錄共用給本機虛擬機，按需設定為唯讀或讀寫。"],
        ["全域模式無法使用國內軟體","代理可設在伺服器上，但使用遠端桌面時，連線延遲會影響操作。","全域代理可能讓國內雲端硬碟降速、影片受限，或導致公司內網無法存取。","只為工作台設定線路","Claude 走指定線路，國內軟體和公司內網繼續使用本機網路。"],
        ["需要用到 MCP 呼叫某些軟體","VPS 無法直接呼叫本機軟體，通常要在伺服器上另裝軟體和 MCP 服務。","可以沿用本機軟體，但授權過多時，工具也可能接觸其他程式和檔案。","讓工具在獨立系統裡執行","可用 MCP 操作虛擬機裡的瀏覽器等相容軟體，預設不接入本機應用程式。"],
      ],
      note: "本機共用無需把專案複製到外部伺服器。提交給 Claude 的內容仍會傳送到雲端，請勿提交公司禁止外傳的資料。",
    },
    scanTitle:'每一次啟動',scanLine:'都經過 11 項環境檢測',demo:'檢測示範',pass:'通過',running:'正在檢查',done:'檢測完成',replay:'重新示範',
    sample:'範例資料',users:'帳號清單',quota:['5 小時用量','7 天用量'],mode:'均衡分配',order:'按清單順序',assigned:'新終端機分配給',history:'接續群組',same:'專案群組 A',switch:'切換並還原歷史',switchNote:'新帳號還原歷史前，請確認授權並等待工具結束。',plan:'工作訂閱',spare:'備用訂閱',
    privacy:['讓 Claude 專注工作','讓電腦維持原樣'],host:'本機應用',desktop:'獨立系統',share:'授權共用目錄',permission:'共用指定專案',network:'獨立網路與系統',identity:'帳號與訂閱由你管理',
    safety:['在獨立系統中使用瀏覽器、終端機和 Claude。時區、語言和線路都能單獨設定。','只將需要的資料夾交給工作台。共用檔案的修改會寫回本機，未共用的目錄預設不會開放。','使用自己的 Claude 帳號和代理。可繼續使用原訂閱，CCBox 不出售帳號或代儲值。'],
    recommended:'推薦', formats:['完整版','輕量版'], historyLink:'更新日誌', feedback:'大家怎麼使用 CCBox', checkTitle:'11 項檢測說明', sub:'一台電腦  兩套環境'
  },
  en: {
    comparison: {
      columns: ["Common questions","Remote VPS","On your computer","CCBox"],
      intro: "Give Claude its own environment and keep your computer set up the way you like it.",
      rows: [
        ["I can’t change my time zone or language","Set both on the server and switch to a remote environment to work.","A managed computer may block changes. Changing system settings can also affect calendars and other apps.","Change only the workspace","Sync with the network exit location or choose settings manually. Your desktop and calendar stay the same."],
        ["Files must stay off external servers","Remote work can require copying a project to an external server, which company policy may prohibit.","Work on local files directly. System permissions determine what tools can read.","Skip the VPS upload","Share selected folders with a local VM and choose read-only or read-write access."],
        ["A global proxy disrupts local apps","Run the proxy on the server. Remote desktop sessions can lag on slower connections.","A global proxy can slow down cloud drives, block regional content or disrupt intranet access.","Route only the workspace","Claude uses your chosen route. Local apps and the company intranet keep their usual connection."],
        ["I need MCP to work with specific apps","A VPS typically needs its own copy of the app and MCP server to use it remotely.","Reuse installed apps. Broad permissions can also give tools access to unrelated apps and files.","Run tools in a separate OS","Use MCP with compatible apps such as the browser inside the VM. Host apps stay separate by default."],
      ],
      note: "Local sharing avoids copying the project to an external server. Content submitted to Claude still goes to the cloud. Never submit data your organization prohibits sharing.",
    },
    scanTitle:'Every startup',scanLine:'11 environment checks',demo:'Simulation',pass:'Passed',running:'Checking',done:'Checks complete',replay:'Replay',
    sample:'Sample data',users:'Accounts',quota:['5-hour usage','7-day usage'],mode:'Balanced',order:'List order',assigned:'Next terminal',history:'Handoff group',same:'Project A',switch:'Switch and restore history',switchNote:'Confirm access and wait for active tools to finish before handing off.',plan:'Work',spare:'Backup',
    privacy:['Let Claude focus','Keep your setup intact'],host:'Local apps',desktop:'Isolated OS',share:'Shared folder',permission:'Share selected projects',network:'Independent system and network',identity:'Use your own subscription',
    safety:['Run Claude, the browser and terminal in a separate OS with its own time zone, language and proxy.','Share only the folders you need. Changes to shared files apply on your computer. Other directories stay outside by default.','Bring your own Claude account and proxy. Keep your existing subscription. CCBox does not sell accounts or process top-ups.'],
    recommended:'Recommended', formats:['Full','Lite'], historyLink:'Releases', feedback:'How people use CCBox', checkTitle:'All 11 checks', sub:'One computer. Two environments.'
  }
};
