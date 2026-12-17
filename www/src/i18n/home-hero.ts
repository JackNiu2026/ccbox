import type { CageLocale } from './languages';

export const homeHero = {
  zh: {
    lead: 'Claude 独立环境，', emphasis: '开箱即用',
    description: '在同一个工作台里写代码、改文件，随时打开浏览器预览。用自己的 Claude 账号和代理，只共享你选中的项目文件夹。',
    lines: ['在同一个工作台里写代码、改文件，随时打开浏览器预览。', '用自己的 Claude 账号和代理，只共享你选中的项目文件夹。'],
    checks: ['独立虚拟环境', '代理断开即停网', '时区语言自动同步', '项目按需共享', '支持 Claude Code'],
  },
  'zh-TW': {
    lead: 'Claude 獨立環境，', emphasis: '開箱即用',
    description: '在同一個工作台裡寫程式、改檔案，隨時開啟瀏覽器預覽。用自己的 Claude 帳號和代理，只共用你選取的專案資料夾。',
    lines: ['在同一個工作台裡寫程式、改檔案，隨時開啟瀏覽器預覽。', '用自己的 Claude 帳號和代理，只共用你選取的專案資料夾。'],
    checks: ['獨立虛擬環境', '代理中斷即斷網', '時區語言自動同步', '專案按需共用', '支援 Claude Code'],
  },
  en: {
    lead: 'Claude gets its', emphasis: 'own workspace',
    description: 'Write code, edit files and preview sites in one isolated workspace. Use your own Claude account and proxy. Share only the projects you choose.',
    lines: ['Write code, edit files and preview sites in one isolated workspace.', 'Bring your Claude account and proxy. Choose which projects to share.'],
    checks: ['Isolated VM', 'No direct fallback', 'Time zone sync', 'Selective sharing', 'Claude Code'],
  },
} satisfies Record<CageLocale, object>;

const zh = {
  nav: ['功能', '教程', '关于'], menu: '菜单', theme: '深色模式', download: '下载',
  mac: '下载 Mac 版', windows: '下载 Windows 版', tour: '观看介绍', help: '常见问题',
  badge: '桌面版', badgeLink: '支持三大桌面系统', more: 'Linux 与其他平台',
  note: 'CCBox 不提供代理线路、Claude 账户或订阅。', next: '下一张', prev: '上一张',
  why: ['一个工作台，', '三件事一起做'], whyText: '从打开项目到检查改动，终端、编辑器和浏览器都在同一个环境里。',
  tools: [
    ['在终端里提需求', '打开项目，新建终端，输入 claude。首次使用时，在内置浏览器里完成账户授权。', '使用 Claude Code'],
    ['在编辑器里看改动', '打开 Claude 修改过的文件，逐行检查代码。共享目录里的改动会直接写回本机。', '管理项目文件'],
    ['在浏览器里验收', '启动开发服务，在内置浏览器中预览页面。登录状态和扩展保留在这个环境里。', '使用内置浏览器'],
  ],
  setup: ['第一次配置，', '只需', '三步'], setupText: '准备好自己的代理节点，再按引导创建环境。下次打开，工具和文件都还在。',
  manual: '自己搭建开发环境', tasks: '逐项配置', todo: ['准备虚拟机和系统镜像', '为终端和浏览器配置代理', '检查网络出口与 DNS', '设置时区和语言', '安装开发工具', '配置项目共享目录'],
  ready: '用 CCBox 创建工作台', resume: '以后启动时，直接复用已有环境。', prompt: '也可以让你的 Agent 帮你安装',
  compare: ['项目放在哪里，', '由你决定'], compareText: '本机使用独立虚拟机，也可以通过 SSH 连接自己的 Linux 服务器。',
  table: [
    ['工作方式', '本机直接运行', '自有 Linux 服务器', 'CCBox 本地环境'],
    ['运行位置', '主机系统', '远程服务器', '本机虚拟机'],
    ['项目文件', '本机目录', '服务器目录', '按需共享的本机目录'],
    ['网络设置', '沿用本机配置', '按服务器配置', '独立代理与联网检查'],
    ['工具和登录状态', '保存在主机', '保存在服务器', '保存在虚拟磁盘'],
  ],
  group: ['独立联网', '随时接着做'], groupText: ['检查当前网络出口和隔离状态，关键检查未通过时暂停外网。', '保留环境、管理账号，也可以把任务放在自己的服务器上。'],
  feature: ['集中工作', '选择系统', '共享项目', '查看网络状态', '保留工作进度', '管理订阅', '连接云端', '访问私网'],
  limits: ['共享哪些文件，', '先看清边界'], privacy: '统计与隐私', finish: ['打开 CCBox，', '开始使用 Claude'], copy: '复制', copied: '已复制',
};
export const homeUi: Record<CageLocale, typeof zh> = {
  zh,
  'zh-TW': {
    nav: ['功能', '教學', '關於'], menu: '選單', theme: '深色模式', download: '下載',
    mac: '下載 Mac 版', windows: '下載 Windows 版', tour: '觀看介紹', help: '常見問題',
    badge: '桌面版', badgeLink: '支援三大桌面系統', more: 'Linux 與其他平台',
    note: 'CCBox 不提供代理線路、Claude 帳號或訂閱。', next: '下一張', prev: '上一張',
    why: ['一個工作台，', '三件事一起做'], whyText: '從開啟專案到檢查變更，終端機、編輯器和瀏覽器都在同一個環境裡。',
    tools: [
      ['在終端機裡提需求', '開啟專案，在終端機輸入 claude，首次使用時在內建瀏覽器完成帳號授權。', '使用 Claude Code'],
      ['在編輯器裡看變更', '開啟 Claude 修改過的檔案，逐行檢查程式碼。共用目錄的變更會直接寫回本機。', '管理專案檔案'],
      ['在瀏覽器裡驗收', '啟動開發服務，在內建瀏覽器預覽頁面。登入狀態和擴充功能保留在環境裡。', '使用內建瀏覽器'],
    ],
    setup: ['第一次設定，', '只需', '三步'], setupText: '準備好自己的代理節點，再依照指引建立環境。下次開啟時，工具和檔案都還在。',
    manual: '自行建置開發環境', tasks: '逐項設定', todo: ['準備虛擬機和系統映像', '設定終端機和瀏覽器代理', '檢查網路出口與 DNS', '設定時區和語言', '安裝開發工具', '設定專案共用目錄'],
    ready: '用 CCBox 建立工作台', resume: '之後啟動時，直接使用原有環境。', prompt: '也可以讓你的 Agent 幫你安裝',
    compare: ['專案放在哪裡，', '由你決定'], compareText: '本機使用獨立虛擬機，也可以透過 SSH 連接自己的 Linux 伺服器。',
    table: [
      ['工作方式', '本機直接執行', '自有 Linux 伺服器', 'CCBox 本機環境'],
      ['執行位置', '主機系統', '遠端伺服器', '本機虛擬機'],
      ['專案檔案', '本機目錄', '伺服器目錄', '按需共用的本機目錄'],
      ['網路設定', '沿用本機設定', '依伺服器設定', '獨立代理與連線檢查'],
      ['工具和登入狀態', '保存在主機', '保存在伺服器', '保存在虛擬磁碟'],
    ],
    group: ['獨立連線', '隨時接著做'], groupText: ['檢查網路出口和隔離狀態，關鍵檢查未通過時暫停外網。', '保留環境、管理帳號，也能將工作放在自己的伺服器上。'],
    feature: ['集中工作', '選擇系統', '共用專案', '查看網路狀態', '保留工作進度', '管理訂閱', '連接雲端', '存取私網'],
    limits: ['共用哪些檔案，', '先看清界線'], privacy: '統計與隱私', finish: ['開啟 CCBox，', '開始使用 Claude'], copy: '複製', copied: '已複製',
  },
  en: {
    nav: ['Features', 'Guide', 'About'], menu: 'Menu', theme: 'Dark mode', download: 'Download',
    mac: 'Download for Mac', windows: 'Download for Windows', tour: 'Take a tour', help: 'Get help',
    badge: 'Desktop', badgeLink: 'Three operating systems', more: 'Linux and other platforms',
    note: 'Bring your own proxy, Claude account and subscription.', next: 'Next', prev: 'Previous',
    why: ['One workspace,', 'three tools'], whyText: 'Run commands, review changes and test the result in the same environment.',
    tools: [
      ['Start in the terminal', 'Open a project and enter claude in a terminal. Sign in through the built-in browser on first use.', 'Use Claude Code'],
      ['Review your files', 'Inspect edits line by line. Changes to shared files are written directly to the original folder.', 'Manage files'],
      ['Preview the result', 'Start your development server and open the page in the browser. Sessions and extensions stay in the VM.', 'Use the browser'],
    ],
    setup: ['Set up once', 'in ', 'three steps'], setupText: 'Choose a proxy and create your environment. Your tools and files stay there between sessions.',
    manual: 'Build a development environment yourself', tasks: 'By hand', todo: ['Prepare a VM and OS image', 'Set a proxy for each tool', 'Check the exit IP and DNS', 'Set language and time zone', 'Install developer tools', 'Configure shared folders'],
    ready: 'Set up with CCBox', resume: 'Reuse the same environment next time.', prompt: 'Ask your agent to install CCBox',
    compare: ['Choose where', 'your project lives'], compareText: 'Use a local VM or connect to your own Linux server over SSH.',
    table: [
      ['Workspace', 'Host system', 'Your Linux server', 'CCBox local VM'],
      ['Runs on', 'Your computer', 'Remote server', 'A local VM'],
      ['Files', 'Local folders', 'Server folders', 'Selected shared folders'],
      ['Network', 'Host settings', 'Server settings', 'Separate proxy and checks'],
      ['Tools and sessions', 'On your host', 'On your server', 'On the virtual disk'],
    ],
    group: ['Separate networking', 'Pick up where you left off'], groupText: ['If critical checks fail, the environment stays offline.', 'Keep your tools, manage accounts and connect to your server.'],
    feature: ['Work in one window', 'Choose an OS', 'Share projects', 'Check the network', 'Save your progress', 'Manage accounts', 'Connect via SSH', 'Private networks'],
    limits: ['Know what', 'you share'], privacy: 'Privacy', finish: ['Open CCBox.', 'Work with Claude.'], copy: 'Copy', copied: 'Copied',
  },
};
