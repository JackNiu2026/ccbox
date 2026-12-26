<div align="center">

<h1>CCBox</h1>

<img src="assets/ccbox-logo.png" alt="CCBox" width="320" />

[專有商業授權](LICENSE)

**[專案主頁](https://ccbox.org/zh-TW/) · [下載應用程式](https://ccbox.org/installers/) · [使用文件（簡體中文）](./docs/guide/index.md) · [常見問題](./docs/guide/troubleshooting.md)**

[简体中文](README.md) · [繁體中文](README.zh-TW.md) · [English](README.en.md)

</div>

CCBox 將 Claude 網頁版、Claude 桌面版和 Claude Code 放在同一個工作台。你可以為工作環境單獨選擇網路線路，控制它能存取的本機檔案，並在啟動時查看檢查結果。

> **1.3.1 已發布** · 四個平台均可選擇已簽署的輕量版或未簽署的完整版。首次安裝建議選輕量版。需要預先下載預設 Debian 環境時，可選完整版。

## 工作台預覽

首頁顯示目前的線路、出口 IP 和延遲。有可用的 IP 品質資料時，還會顯示風險係數、來源和網路屬性。首次安裝期間，首頁會顯示目前步驟和進度。安裝完成後，三個 Claude 入口會出現在同一個位置。

- 在「線路」匯入訂閱、測速和切換節點，選取節點後自動套用。
- 在「帳號管理」查看 Claude Code 帳號的額度，為新工作階段選擇帳號。
- 在「共享檔案」管理專案和資料夾，調整客機的存取權限。
- 在「連線工具」管理遠端連線，也可以從側欄單獨開啟瀏覽器。

![CCBox 1.3.1 工作台](www/public/workbench-1.3.1.png)

## 日常使用與遠端連線

- **在一個視窗裡完成工作。** 用終端執行 Claude Code，用編輯器檢視改動，用 CCBox 瀏覽器預覽服務和完成登入。
- **控制共享範圍。** 只共享預設工作區和明確開啟的專案資料夾；主機的 Claude 登入、瀏覽器配置和 SSH 金鑰不會自動匯入。
- **一鍵啟動。** 在工作台右上角啟動環境，查看線路、出口和 11 項檢查的進度。關鍵檢查未通過時保持離線，代理無法使用時不會直接連線。
- **下次繼續使用。** 工具、檔案和登入狀態儲存在虛擬磁碟裡，關閉視窗可以保留後臺任務。
- **管理多個 Claude Code 帳號。** 查看額度、為新會話分配帳號，並在明確授權後切換帳號接續歷史。 [Claude Code](docs/guide/accounts.md)
- **在雲端執行環境。** 透過 SSH 連接部署在符合條件的 Linux x86_64 VPS 上的 CCBox，無需 KVM；資料與網路出口位於伺服器。
- **透過私網連接。** 在 CCBox 內登入 Tailscale，讓本機與環境透過 SSH 雙向連接。 [Tailscale / SSH](docs/guide/tailscale.md)

## 選擇安裝套件

**輕量版**適合首次試用和日常升級。首次建立預設環境時，精靈會下載並驗證 Debian 13 映像檔，進入工作台設定線路後再安裝所需軟體。Linux 輕量版使用獨立簽章。

**完整版**內建 Debian 13 映像檔、Chromium、編輯器和基礎工具，適合需要預先準備映像檔的使用者。四個平台的完整版均未簽署，兩款 Mac 的 DMG 也未公證。若系統阻止開啟，請使用已簽署的輕量版。

兩種版本的試用、登入、啟用和線上服務都需要網路連線。CCBox 不提供代理線路、Claude 帳號、訂閱或作業系統授權。

## 下載與安裝

**CCBox 1.3.1** · [下載中心](https://ccbox.org/installers/) · [版本說明](https://ccbox.org/releases/#v1.3.1)

| 主機平台 | 輕量版 | 完整版 | 系統需求 |
| --- | --- | --- | --- |
| Windows x64 | [EXE](https://ccbox.org/downloads/1.3.1/lite/CCBox-1.3.1-windows-amd64-setup.exe) | [EXE](https://ccbox.org/downloads/1.3.1/full/CCBox-1.3.1-full-unsigned-windows-amd64-setup.exe) | Windows 10 22H2 / 11 |
| Mac · Apple Silicon | [DMG](https://ccbox.org/downloads/1.3.1/lite/CCBox-1.3.1-macos-arm64.dmg) | [DMG](https://ccbox.org/downloads/1.3.1/full/CCBox-1.3.1-full-unsigned-macos-arm64.dmg) | macOS 14+ |
| Mac · Intel | [DMG](https://ccbox.org/downloads/1.3.1/lite/CCBox-1.3.1-macos-amd64.dmg) | [DMG](https://ccbox.org/downloads/1.3.1/full/CCBox-1.3.1-full-unsigned-macos-amd64.dmg) | macOS 14+ · VT-x |
| Linux x86_64 | [DEB](https://ccbox.org/downloads/1.3.1/lite/CCBox-1.3.1-linux-amd64.deb) | [DEB](https://ccbox.org/downloads/1.3.1/full/CCBox-1.3.1-full-unsigned-linux-amd64.deb) | Debian 12 / Ubuntu 22.04 / 24.04 · KVM |

[輕量版 SHA-256](https://ccbox.org/downloads/1.3.1/lite/SHA256SUMS) · [完整版 SHA-256](https://ccbox.org/downloads/1.3.1/full/SHA256SUMS)

下載後請依檔名核對 SHA-256，簽章驗證方法見[安裝指南](docs/guide/installation.md)。Windows 和 Linux 暫不支援 ARM64 主機。

**從舊版升級**時，請儲存工作、停止環境並結束 CCBox，再安裝到原位置。桌面更新僅替換主機應用程式，沿用原設定、虛擬磁碟和儲存路徑，包括 `BoxData`、舊版 `CageData` 和自訂目錄。若意外出現首次設定，先確認原資料磁碟已連接，避免重建環境。[升級與解除安裝](docs/guide/maintenance.md)

## 三步開始

### 1. 確認系統和儲存位置

輕量版在精靈中選擇儲存目錄，映像檔驗證完成後進入工作台。完整版可在工作台透過「變更環境設定」調整系統和儲存位置。應用程式和環境資料可以放在不同的磁碟上。[安裝與首次啟動](docs/guide/installation.md)

### 2. 在工作台選擇線路

開啟「線路」，匯入訂閱、本機設定或手動新增節點。測速後選取要使用的節點，回到首頁核對出口資訊。[網路與代理](docs/guide/network.md)

### 3. 啟動環境並開啟 Claude

首次啟動時，先等待軟體安裝完成，再查看環境檢查結果。新使用者無需註冊即可試用，首次環境就緒且連線檢查通過後開始計時。選擇網頁版、桌面版或 Claude Code，依提示登入自己的 Claude 帳號。[工作台使用指南](docs/guide/workbench.md)

## 使用前瞭解這些邊界

- 共享專案中的修改和刪除會直接影響 本機 上的檔案。請使用版本控制或備份；專案內的 `.git` 可讀寫，可直接在 CCBox 中暫存、提交與切換分支。
- 所有專案共用一個 CCBox 環境，也共用其中的工具、賬戶與 macOS / Windows / Debian / Ubuntu 22.04 檔案系統。專案之間沒有獨立隔離。
- 預設公網出站支援 IPv4 TCP，DNS 透過同一代理；公網 UDP、IPv6、ICMP 及主機和區域網路直連受限。主動啟用 Tailscale 後，可依私網權限連接裝置。
- 網路檢查展示當前配置和取樣證據，無法保證賬戶不會受到平臺限制，也不能代替完整的虛擬化安全審計。

詳細機制見[網路與資料邊界](docs/getting-started.md#网络与数据边界)。

## 使用文件與意見回饋

完整入口見[文件導航](docs/README.md)。

| 你要做什麼 | 從這裡開始 |
|---|---|
| macOS / Windows / Debian / Ubuntu 22.04 | [選擇客機系統](./docs/guide/guest-systems.md) |
| 第一次安裝、配置代理、開啟專案 | [開始使用](docs/getting-started.md) |
| 處理下載、啟動、聯網和登入問題 | [常見問題與恢復](docs/troubleshooting.md) |
| 瞭解按鍵、外觀、資料儲存和退出行為 | [日常使用](docs/getting-started.md#日常使用) |

需要協助時，請先查看[疑難排解](docs/guide/troubleshooting.md)。回報問題時請註明系統、版本和重現步驟，隱去訂閱網址、金鑰和個人資訊。

## 來源與授權

CCBox 有權依專有條款授權的原創部分適用[專有商業軟體授權協議](LICENSE)。官方試用僅供評估，正式使用須在有效授權範圍內。未經事先書面許可，不得擅自複製、二次開發、換標、散布、轉售或對外託管這些專有內容。法律規定的例外及既有授權不受影響。

CCBox 基於 Claude Cage 和 agent-vm 開發。上游 MIT 授權全文見協議附錄 A。noVNC（MPL-2.0）、獨立執行的 Mihomo（GPL-3.0）等元件繼續適用各自授權。詳見 [NOTICE](NOTICE)、[第三方授權](THIRD_PARTY_LICENSES) 和 [noVNC 授權](ui/vendor/novnc/LICENSE.txt)。歷史版本依取得時的授權使用。

CCBox 獨立開發，與 Anthropic 無隸屬關係。

## 參考與致謝

感謝以下專案為 CCBox 提供基礎能力或設計參考：

- agent-vm：CCBox 的二次開發底座。
- Lima：Linux 虛擬機器管理。
- gvisor-tap-vsock：虛擬機器網路能力。
- sshocker 和 SFTP：虛擬機器與主機之間的檔案共享能力。
- noVNC：瀏覽器中的遠端畫面與互動。
- Mihomo：內建代理核心。
- code-server：瀏覽器中的程式碼編輯器。
- AIO Sandbox：工作環境和互動體驗參考。
- claude-switcher 和 Claude-Guardian：網路檢查和安全診斷方法參考。
