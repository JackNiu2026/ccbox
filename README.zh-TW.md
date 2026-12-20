<div align="center">

<h1>CCBox</h1>

**把 Claude 大小姐關起來，為了更好地保護我們的相遇**

<img src="assets/ccbox-logo.png" alt="CCBox" width="320" />

[MIT](LICENSE)

**[專案主頁](https://ccbox.org/zh-TW/) · [下載應用程式](https://ccbox.org/zh-TW/#download) · [使用文件（簡體中文）](./docs/guide/index.md) · [常見問題](./docs/guide/troubleshooting.md)**

[简体中文](README.md) · [繁體中文](README.zh-TW.md) · [English](README.en.md)

</div>

## CCBox 1.3.0（尚未發布）

此儲存庫的程式碼版本為 **1.3.0**。下方的[官網下載](#下載與安裝)和校驗清單仍對應已發布的 **1.2.7**。

| 使用情境 | 1.3.0 的變更 |
| --- | --- |
| 首次安裝 | 完整安裝包內含 Debian 13 映像檔、Chromium、編輯器和基本工具。建立預設虛擬機時無須再次下載這些元件。 |
| 升級既有環境 | 輕量更新包只更新桌面應用程式，沿用原有虛擬磁碟、設定與儲存位置。請先用完整安裝包建立環境，再使用輕量更新包升級。 |
| 管理本機檔案 | 從首頁的共用檔案管理功能查看專案和一般資料夾，調整虛擬機的存取權限。 |
| 備份與移轉 | 可設定 Claude Code 本機記憶的備份間隔與目錄。換電腦時，先停止虛擬機，再從設定中的冷遷移功能匯出環境。 |
| Windows 視窗 | 預設尺寸恢復為 1280 × 850，隨顯示縮放調整。最小化會保留工作列按鈕，點選關閉可選擇縮小至系統匣、結束或取消。 |

登入、授權與線上服務仍需連網。新環境通過連網檢查後會在背景安裝 Claude Code。Linux 主機仍需符合虛擬化和桌面執行環境的需求。詳見[首次安裝與升級](docs/first-run.md)與[冷遷移說明](docs/ccbox-cold-migration.md)。

## 受夠了 Anthropic

作為一個只是想和 Claude 對話與合作的正常使用者，受夠了折騰各種 VPS，指紋瀏覽器，環境檢測，面對封號的擔驚受怕和財產損失。我們提出 **CCBox** 專案：**一個開箱即用的桌面程式，配置好自己的網路代理，集中管理隔離環境、時區語言和環境檢查。**

CCBox 讓你在熟悉的系統裡與 Claude 一起工作：Mac 上使用 macOS 虛擬機器，Windows 上使用 Windows 虛擬機器，也可以選擇輕量的 Linux 環境。終端、瀏覽器、編輯器和官方 Claude Desktop 集中在同一個工作臺，專案按需共享，網路獨立管理；還能連接自己的伺服器。主要功能包括：

- 和主機隔離的網路設定，CCBox 自己接管和代理內部的所有網路流量
- 和主機隔離的指紋設定，包括時區、語言等，支援自動與代理 IP 同步
- 針對 Claude 使用過程中的全鏈路適配（瀏覽器登入，授權，claude code 程序）
- 內建網路與隔離檢查，關鍵檢查失敗或證據不完整時暫停外網；社群和第三方檢測提供補充參考

## 你可以用它做什麼

- **在一個視窗裡完成工作。** 用終端執行 Claude Code，用編輯器檢視改動，用 CCBox 瀏覽器預覽服務和完成登入。
- **快速設定。** 首次使用時，確認系統與儲存目錄即可進入工作台。首次開啟啟動開關時再選擇線路。已有環境沿用原來的虛擬磁碟。 [選擇客機系統](docs/guide/guest-systems.md)
- **控制共享範圍。** 只共享預設工作區和明確開啟的專案資料夾；主機的 Claude 登入、瀏覽器配置和 SSH 金鑰不會自動匯入。
- **一鍵啟動。** 在工作台右上角啟動環境，查看線路、出口和 11 項檢查的進度。關鍵檢查未通過時保持離線，代理無法使用時不會直接連線。
- **下次繼續使用。** 工具、檔案和登入狀態儲存在虛擬磁碟裡，關閉視窗可以保留後臺任務。
- **管理多個 Claude Code 帳號。** 查看額度、為新會話分配帳號，並在明確授權後切換帳號接續歷史。 [Claude Code](docs/guide/accounts.md)
- **在雲端執行環境。** 透過 SSH 連接部署在符合條件的 Linux x86_64 VPS 上的 CCBox，無需 KVM；資料與網路出口位於伺服器。
- **透過私網連接。** 在 CCBox 內登入 Tailscale，讓本機與環境透過 SSH 雙向連接。 [Tailscale / SSH](docs/guide/tailscale.md)

## 快速開始

把這句話發給你的 agent（codex，dsh，workbuddy，反正不會是 claude code😁）

```markdown
幫我安裝 CCBox ，並把 CCBox 的代理配置為我本機 Clash 的 xxx 節點。
```

你唯一需要的，是一個靠譜的代理節點，本專案不做任何代理推廣，可以自行搜尋黑色錯誤網站解決。

## 下載與安裝

**CCBox 1.2.7** · [官網下載](https://ccbox.org/zh-TW/#download) · [版本說明](https://ccbox.org/downloads/1.2.7/release-notes.txt) · [SHA-256 校驗清單](https://ccbox.org/downloads/1.2.7/SHA256SUMS)

| 主機平台 | 1.2.7 安裝檔 | 系統需求 |
| --- | --- | --- |
| Windows x64 | [下載 EXE](https://ccbox.org/downloads/1.2.7/CCBox-1.2.7-windows-amd64-setup.exe) | Windows 10 22H2 或 Windows 11，預覽版，手動安裝，詳見版本說明 |
| Mac · Apple Silicon | [下載 DMG](https://ccbox.org/downloads/1.2.7/CCBox-1.2.7-macos-arm64.dmg) | macOS 14 以上，已公證，手動安裝 |
| Mac · Intel | [下載 DMG](https://ccbox.org/downloads/1.2.7/CCBox-1.2.7-macos-amd64.dmg) | macOS 14 以上，需 VT-x，預覽版未經 Apple 公證 |
| Linux x86_64 | [下載 DEB](https://ccbox.org/downloads/1.2.7/CCBox-1.2.7-linux-amd64.deb) | Debian 12、Ubuntu 22.04 或 24.04，本機虛擬機需要 KVM |

官網提供 1.2.7。Windows 更新通道暫留 1.2.6，其他桌面平台為 1.2.7 手動更新。請先閱讀版本說明。

首次使用請依[安裝指南](docs/guide/installation.md)核對 SHA-256、安裝應用程式。首次啟動環境時再設定線路。暫不支援 Windows ARM64 與 Linux ARM64。執行 Windows 11 客機需要支援 Hyper-V 的 Windows 11 專業版、企業版或教育版主機。

安裝包隨附工作臺和代理核心，無需先安裝 Go、Node.js、Docker 或 Clash。首次建立環境時選擇客機系統與儲存位置，再準備對應的官方系統映像和開發工具。CCBox 不提供作業系統授權、代理服務或 Claude 帳戶。

### 從舊版升級至 1.2.7

1. 支援官網更新通道的舊版桌面程式會在檢查更新時顯示通知。點選「下載安裝包」或「明天提醒」。若未看到通知，可從上表下載。
2. 核對安裝檔的 SHA-256，儲存工作，停止環境並退出 CCBox。
3. 手動在原位置升級。Windows 沿用原安裝目錄，Mac 在「應用程式」中替換 CCBox，Linux 在下載目錄執行 `sudo apt install ./CCBox-1.2.7-linux-amd64.deb`。

這次更新只替換主機應用程式。請保留原有設定、虛擬磁碟和資料目錄（包括 `BoxData`、舊版 `CageData` 及自訂目錄）。若意外出現首次設定，請先檢查原資料磁碟和路徑，避免重新建立環境。[升級與解除安裝](docs/guide/maintenance.md)

## 三步開始（官網版 1.2.7）

### 1. 確認環境和儲存位置

安裝適合電腦的版本。首次開啟時，依照指引完成帳號設定，確認系統與儲存目錄，點選「儲存並進入工作台」。[安裝與首次啟動](docs/guide/installation.md)

### 2. 開啟啟動開關，選擇線路

點選工作台右上角的開關，匯入訂閱、本機設定或手動節點，選擇最終出口後套用代理。安裝後可在側欄「線路」更新訂閱、搜尋節點和測速。[網路與代理](docs/guide/network.md)

### 3. 啟動環境，開啟 Claude

點選「建立並啟動環境」，等待檢查通過。最小化後可繼續在背景執行。需要關閉環境時，點選「停止環境」。首頁可直接開啟 Claude 網頁版、Claude Desktop 或 Claude Code。[工作台使用指南](docs/guide/workbench.md)

## 使用前瞭解這些邊界

- 共享專案中的修改和刪除會直接影響 本機 上的檔案。請使用版本控制或備份；專案內的 `.git` 可讀寫，可直接在 CCBox 中暫存、提交與切換分支。
- 所有專案共用一個 CCBox 環境，也共用其中的工具、賬戶與 macOS / Windows / Debian / Ubuntu 22.04 檔案系統。專案之間沒有獨立隔離。
- 預設公網出站支援 IPv4 TCP，DNS 透過同一代理；公網 UDP、IPv6、ICMP 及主機和區域網路直連受限。主動啟用 Tailscale 後，可依私網權限連接裝置。
- 網路檢查展示當前配置和取樣證據，無法保證賬戶不會受到平臺限制，也不能代替完整的虛擬化安全審計。

詳細機制見[網路與資料邊界](docs/getting-started.md#网络与数据边界)。

## 文件與貢獻

完整入口見[文件導航](docs/README.md)。

| 你要做什麼 | 從這裡開始 |
|---|---|
| macOS / Windows / Debian / Ubuntu 22.04 | [選擇客機系統](./docs/guide/guest-systems.md) |
| 第一次安裝、配置代理、開啟專案 | [開始使用](docs/getting-started.md) |
| 處理下載、啟動、聯網和登入問題 | [常見問題與恢復](docs/troubleshooting.md) |
| 瞭解按鍵、外觀、資料儲存和退出行為 | [日常使用](docs/getting-started.md#日常使用) |

本專案仍在快速迭代中，歡迎加入交流群提意見，歡迎社群大佬一起維護

## 來源與許可

CCBox 基於 agent-vm 二次開發。

專案主許可為 [MIT](LICENSE)。隨附元件保留各自許可，Mihomo 作為獨立可執行檔案按 GPL-3.0 分發；請同時參閱 [NOTICE](NOTICE) · [第三方許可](THIRD_PARTY_LICENSES) · [noVNC](ui/vendor/novnc/LICENSE.txt)。

CCBox 是獨立社群專案，與 Anthropic 無隸屬關係。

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
