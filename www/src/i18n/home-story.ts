import type { CCBoxLocale } from './languages';

const zh = {
  title: ['用 Claude', '为什么要改', '整台电脑？'],
  withBox: '用 CCBox',
  comparisons: [
    ['国内软件也得走代理？', '开了全局代理，国内应用的流量也可能绕到境外。网盘下载变慢，视频还可能因地区限制无法播放。', '单独给 CCBox 配线路', '在 CCBox 里选择代理，本机不用开全局模式。网盘、视频和办公软件继续走原来的网络。'],
    ['时区和语言会透露位置吗？', '换了 IP，网页仍可能从时区和浏览器语言推测所在地区。改动本机设置，又会影响日历和日常办公。', '只改盒子里的设置', 'CCBox 内的时区和语言可跟随出口 IP，也可手动指定。本机继续用北京时间和中文界面。'],
    ['MCP 能操作本机软件吗？', '如果本机的 MCP 工具获准读取文件或操作桌面，Claude 就可能通过它访问项目以外的资料或应用。', '让工具在独立系统里运行', '盒内的本地工具默认无法操作本机桌面。协作时可以只共享项目目录，无需共享整个用户目录。'],
  ],
  scope: '出口 IP 由自备线路决定。另行连接的 MCP 服务仍按你授予的权限访问数据。',
  feedback: '客户反馈', intro: '看看大家怎么用 CCBox', example: '示例',
  disclaimer: '以上昵称和评价均为使用场景示例 · 头像为虚拟插画',
  stories: [
    ['阿远', 'Windows · 办公协作', '以前同事发来网盘链接，我第一反应就是先关代理。现在我一边用 Claude 改方案，一边在本机下素材，终于不用来回切了。'],
    ['小满', 'macOS · 跨时区工作', '我每天早上都要看日历排一天的会。最喜欢的是能单独给 CCBox 设时区，电脑上一直显示北京时间，扫一眼就知道几点开会。'],
    ['木子', 'Linux · 代码审阅', '我有时只想让 Claude 帮我找个 bug，不想让它直接改代码。我把复现问题的几个文件放进一个新文件夹，只共享这一份，原来的项目不用动。'],
  ],
  download: '下载 CCBox', current: '当前下载版本', preview: '新版预告', hint: 'Mac 用户请在苹果菜单的「关于本机」中确认芯片或处理器。',
  update: '已安装 CCBox？请在客户端检查更新，继续使用原有环境。',
  packages: [
    ['完整版', '常用组件已备好', '安装包较大，内置 Debian 13、浏览器、编辑器和基础工具。首次使用先进入工作台，再打开开关准备环境。仍需联网检查。'],
    ['轻量版', '先下载小安装包', '首次使用按向导选择存储位置和线路，再联网下载并安装环境组件。适合网络稳定的用户。'],
  ],
  trial: '免费试用 6 小时', upcoming: '完整版、轻量版和试用将在新版推出。当前版本暂不提供以上选项。',
  terms: '符合条件的设备首次启动环境并通过联网检查后开始连续计时。下载和安装不占用试用时间，退出应用不会暂停计时。试用仅含 CCBox 服务，不含 Claude 订阅和代理。',
};
export const homeStory: Record<CCBoxLocale, typeof zh> = {
  zh,
  'zh-TW': {
    title: ['用 Claude', '為什麼要改', '整台電腦？'],
    withBox: '用 CCBox',
    comparisons: [
      ['本機軟體也得走代理？', '使用全域代理可能讓本機流量繞到海外，導致雲端硬碟下載變慢或影片因地區限制無法播放。', '單獨為 CCBox 設定線路', '在 CCBox 裡選擇代理，本機不用開全域模式。影音和辦公軟體繼續使用原本的網路。'],
      ['時區和語言會透露位置嗎？', '即使更換 IP，網頁仍可能從時區和瀏覽器語言推測所在地區。更改本機設定又會影響行事曆。', '只改盒子裡的設定', 'CCBox 內的時區和語言可跟隨出口 IP，也能手動指定。本機維持原有設定。'],
      ['MCP 能操作本機軟體嗎？', '本機 MCP 工具若獲准讀取檔案或操作桌面，Claude 就可能透過它存取專案以外的資料或應用程式。', '讓工具在獨立系統中執行', '盒內的本地工具預設無法操作本機桌面。協作時可只共用專案目錄，不必共用整個使用者目錄。'],
    ],
    scope: '出口 IP 由自備線路決定。另行連接的 MCP 服務仍依你授予的權限存取資料。',
    feedback: '客戶回饋', intro: '看看大家怎麼用 CCBox', example: '範例',
    disclaimer: '以上暱稱和評價均為使用情境範例 · 頭像為虛擬插畫',
    stories: [
      ['阿遠', 'Windows · 辦公協作', '以前同事傳來雲端硬碟連結，我第一個反應就是先關代理。現在我一邊用 Claude 改提案，一邊在本機下載素材，終於不用來回切換了。'],
      ['小滿', 'macOS · 跨時區工作', '我每天早上都要看行事曆排會議。最喜歡的是能單獨設定 CCBox 的時區，電腦上還是本地時間，一眼就知道幾點開會。'],
      ['木子', 'Linux · 程式碼審閱', '我有時只想讓 Claude 幫忙找 bug。我把重現問題需要的檔案複製到一個新資料夾，只共用這一份，原本的專案不用動。'],
    ],
    download: '下載 CCBox', current: '目前下載版本', preview: '新版預告', hint: 'Mac 使用者請在蘋果選單的「關於這台 Mac」確認晶片或處理器。',
    update: '已安裝 CCBox？請在用戶端檢查更新，繼續使用原有環境。',
    packages: [
      ['完整版', '常用元件已備妥', '安裝包較大，內建 Debian 13、瀏覽器、編輯器與基礎工具。首次進入工作台後開啟開關準備環境。仍需連線檢查。'],
      ['輕量版', '先下載小安裝包', '首次使用時選擇儲存位置和線路，再連線下載並安裝環境元件。適合網路穩定的使用者。'],
    ],
    trial: '免費試用 6 小時', upcoming: '完整版、輕量版和試用將在新版推出。目前版本尚未提供以上選項。',
    terms: '符合條件的裝置首次啟動環境並通過連線檢查後開始連續計時。下載和安裝不計時，關閉應用程式不會暫停計時。試用僅含 CCBox 服務，不含 Claude 訂閱和代理。',
  },
  en: {
    title: ['Using Claude?', 'Why change', 'your whole computer?'],
    withBox: 'With CCBox',
    comparisons: [
      ['Does every app need a proxy?', 'A system-wide proxy can slow down cloud downloads or change which videos are available in your region.', 'Route CCBox separately', 'Pick a proxy inside CCBox. Your other apps keep using your usual connection.'],
      ['What can a website infer?', 'Your time zone and browser language can hint at your region even after your IP changes. Changing the system clock can disrupt your calendar.', 'Keep your local settings', 'Sync the workspace time zone and language with the exit IP or set them manually. Your computer keeps its own preferences.'],
      ['Can MCP control my desktop?', 'Local MCP tools with file or desktop permissions may let Claude reach apps or files outside your project.', 'Run tools in a separate OS', 'Local tools in the box cannot control your host desktop by default. Share the project folder you need and keep unrelated files outside it.'],
    ],
    scope: 'Your proxy determines the exit IP. Separately connected MCP services retain the permissions you grant them.',
    feedback: 'Customer feedback', intro: 'How people use CCBox', example: 'Example',
    disclaimer: 'Illustrative scenarios with fictional names and avatars. These are sample comments.',
    stories: [
      ['Yuan', 'Windows · Teamwork', 'I used to turn off my proxy every time someone sent me a drive link. Now I download the files on my laptop while I work on the proposal with Claude.'],
      ['Mia', 'macOS · Scheduling', 'My calendar is the first thing I check every morning. I can change the time zone inside CCBox and still see every meeting in my local time.'],
      ['Mu', 'Linux · Code review', 'Sometimes I just want a second pair of eyes on a bug. I copy the files that reproduce it into a separate folder and share just that copy. My original project stays untouched.'],
    ],
    download: 'Download CCBox', current: 'Current release', preview: 'Coming soon', hint: 'On a Mac, open About This Mac in the Apple menu and check Chip or Processor.',
    update: 'Already using CCBox? Check for updates in the app to keep your environment.',
    packages: [
      ['Full', 'Common tools included', 'The larger installer includes Debian 13, a browser, an editor and basic tools. Open the dashboard and switch on the environment. Online checks still apply.'],
      ['Lite', 'Smaller initial download', 'Choose a storage location and route during setup. The wizard downloads and installs components online. Best with a reliable connection.'],
    ],
    trial: '6-hour free trial', upcoming: 'Full and Lite installers and the trial are coming in a future release. The current download uses the original installer.',
    terms: 'On eligible devices, time starts after the first successful startup and network check. Installation time does not count. Closing the app does not pause the trial. Bring your own Claude subscription and proxy.',
  },
};
