<div align="center">

<h1>CCBox</h1>

<img src="assets/ccbox-logo.png" alt="CCBox" width="320" />

[Proprietary commercial license](LICENSE)

**[Project home](https://ccbox.org/en/) · [Download](https://ccbox.org/installers/) · [User guide (Chinese)](./docs/guide/index.md) · [FAQ (Chinese)](./docs/guide/troubleshooting.md)**

[简体中文](README.md) · [繁體中文](README.zh-TW.md) · [English](README.en.md)

</div>

CCBox brings Claude on the web, Claude Desktop and Claude Code together in one workbench. Choose a separate network route for your environment, control access to local files and review startup checks.

> **1.3.1 is available** · All four platforms offer a signed Lite installer and an unsigned Full installer. Choose Lite for a first installation or Full if you need the default Debian image in advance.

## Inside the workbench

The dashboard shows your route, exit IP and latency. When IP quality data is available, you can also see a risk score, IP origin and network type. During initial setup, the dashboard shows the current step and installation progress. Once installation finishes, the three Claude launchers appear in the same space.

- Import subscriptions and test latency in Routes. Selecting a node applies it automatically.
- Check Claude Code quotas and choose an account for each new session in Accounts.
- Manage projects, folders and guest access permissions in Shared files.
- Manage remote connections in Connection tools or open the browser from the sidebar.

![CCBox 1.3.1 workbench](www/public/workbench-1.3.1.png)

## Daily use and remote access

- **Work in one window.** Run Claude Code in the terminal, review changes in the editor, and use the CCBox browser to preview services and sign in.
- **Control what you share.** Only the default workspace and project folders you explicitly open are shared; the host's Claude sign-in, browser profiles and SSH keys are never imported automatically.
- **One-click startup.** Use the switch in the top right to start the environment and follow all 11 checks. Failed critical checks keep the environment offline. CCBox never falls back to a direct connection.
- **Pick up where you left off.** Tools, files and sign-in state persist on the virtual disk, and background tasks can keep running after you close the window.
- **Manage several Claude Code subscriptions.** Check quotas, assign accounts to new sessions, and with explicit permission switch accounts while keeping history. [Claude Code](docs/guide/accounts.md)
- **Put the environment on your own server.** Deploy to or connect a Linux VPS over SSH; tools, tasks and data stay on the server, no KVM required. [Cloud and SSH](docs/guide/cloud.md)
- **Reach devices over a private network.** Sign in to Tailscale inside CCBox, see the devices on your network, and use SSH, web and other TCP services. [Tailscale](docs/guide/tailscale.md)

Browser bookmarks, private sessions, cookies, extensions, plus appearance, resources, storage and tool updates are covered in the [full user guide](./docs/guide/index.md).

## Choose an edition

**Lite** is recommended for trials and routine upgrades. When creating the default environment, the wizard downloads and verifies the Debian 13 image. Software installation continues after you configure a route in the workbench. The Linux Lite package has a detached signature.

**Full** includes the Debian 13 image, Chromium, the editor and essential tools. All Full installers are unsigned. Neither Mac DMG in this edition is notarized. If your system blocks installation, use the signed Lite edition.

Both editions require network access for trials, sign-in, activation and online services. CCBox does not provide proxy services, Claude accounts, subscriptions or operating system licenses.

## Download and install

**CCBox 1.3.1** · [Download center](https://ccbox.org/installers/) · [Release notes](https://ccbox.org/releases/#v1.3.1)

| Host | Lite | Full | Requirements |
| --- | --- | --- | --- |
| Windows x64 | [EXE](https://ccbox.org/downloads/1.3.1/lite/CCBox-1.3.1-windows-amd64-setup.exe) | [EXE](https://ccbox.org/downloads/1.3.1/full/CCBox-1.3.1-full-unsigned-windows-amd64-setup.exe) | Windows 10 22H2 / 11 |
| Mac · Apple Silicon | [DMG](https://ccbox.org/downloads/1.3.1/lite/CCBox-1.3.1-macos-arm64.dmg) | [DMG](https://ccbox.org/downloads/1.3.1/full/CCBox-1.3.1-full-unsigned-macos-arm64.dmg) | macOS 14+ |
| Mac · Intel | [DMG](https://ccbox.org/downloads/1.3.1/lite/CCBox-1.3.1-macos-amd64.dmg) | [DMG](https://ccbox.org/downloads/1.3.1/full/CCBox-1.3.1-full-unsigned-macos-amd64.dmg) | macOS 14+ · VT-x |
| Linux x86_64 | [DEB](https://ccbox.org/downloads/1.3.1/lite/CCBox-1.3.1-linux-amd64.deb) | [DEB](https://ccbox.org/downloads/1.3.1/full/CCBox-1.3.1-full-unsigned-linux-amd64.deb) | Debian 12 / Ubuntu 22.04 / 24.04 · KVM |

[Lite SHA-256](https://ccbox.org/downloads/1.3.1/lite/SHA256SUMS) · [Full SHA-256](https://ccbox.org/downloads/1.3.1/full/SHA256SUMS)

Match the filename and SHA-256 digest before installing. See the [installation guide](docs/guide/installation.md) for signature checks. Windows and Linux on ARM64 are currently unsupported.

**Upgrading an existing installation** requires saving your work, stopping the environment and quitting CCBox before installing in place. Desktop updates replace only the host app and preserve the existing configuration, virtual disk and storage location, including `BoxData`, legacy `CageData` and custom paths. If setup unexpectedly reappears, reconnect the original drive and check its path before creating another environment. [Maintenance and upgrades](docs/guide/maintenance.md)

## Get started in three steps

### 1. Confirm the system and storage location

In Lite, choose a folder in the wizard and enter the workbench after image verification. In Full, you can adjust the guest and storage location in the workbench. The app and environment data can reside on different drives. [Installation and first launch](docs/guide/installation.md)

### 2. Choose a route in the workbench

Open Routes and import a subscription or local configuration, or add a node manually. Test latency, select a node and confirm the exit IP on the dashboard. [Network and proxy](docs/guide/network.md)

### 3. Start the environment and open Claude

On first launch, wait for software installation to finish and review the environment checks. New users can try CCBox without registering. The trial starts once the environment is ready and passes its first connectivity check. Choose Claude on the web, Claude Desktop or Claude Code and sign in with your Claude account. [Workbench guide](docs/guide/workbench.md)

## Know these limits before you start

- **Shared projects are your real files.** Edits and deletions in shared projects, including Git operations, change the original files on your computer. Use version control or backups and review your commits.
- **Projects are not isolated from each other.** Projects in the same CCBox configuration share the guest system, tools, accounts and file system. Switching guest systems needs a separate installation; data in the original environment is kept.
- **Network access is deliberately limited.** By default public egress supports IPv4 TCP, and DNS goes through the same proxy; public UDP, IPv6, ICMP and direct connections to the host or LAN are restricted. Once you enable Tailscale, devices are reachable according to your private network's permissions.
- **Checks are evidence, not a guarantee.** Network checks show the current configuration and sampled evidence; they cannot guarantee that an account will avoid platform restrictions and do not replace a full virtualization security audit.

See [Network and data boundaries](docs/getting-started.md#网络与数据边界) for details.

## Documentation and feedback

The [user guide](./docs/guide/index.md) on the website can be browsed by feature, searched, and linked by section; it is currently written in Chinese. See the [guide index](docs/README.md) for every task.

| What you want to do | Start here |
|---|---|
| Let your own agent download, install, configure and troubleshoot CCBox | [Agent guide](./docs/guide/agent.md) |
| Install for the first time, configure a proxy, open a project | [Installation and first launch](./docs/guide/installation.md) |
| Choose a macOS, Windows, Debian or Ubuntu 22.04 guest and use native tools | [Choose a guest system](./docs/guide/guest-systems.md) |
| Add several subscriptions, check quotas and assign terminals | [Accounts and quotas](./docs/guide/accounts.md) |
| Deploy and connect an environment on your own VPS | [Cloud and SSH](./docs/guide/cloud.md) |
| Learn every setting and when it takes effect | [Settings reference](./docs/guide/settings.md) |
| Maintain storage, resources, updates and backups | [Maintenance, resources and data](./docs/guide/maintenance.md) |
| Fix download, startup, network and sign-in problems | [Troubleshooting](./docs/guide/troubleshooting.md) |
| Understand files, keys, and close and quit behavior | [Projects, terminals and files](./docs/guide/workbench.md) |

Check [troubleshooting](docs/guide/troubleshooting.md) before reporting a problem. Include the operating system, version and steps to reproduce. Remove subscription URLs, credentials and personal information.

## Origins and license

Original CCBox material that the licensor has authority to license commercially is governed by the [CCBox Proprietary Commercial License](LICENSE). Official trials are for evaluation only. Continued use requires a valid grant. Copying, modifying, rebranding, distributing, reselling or hosting proprietary material requires prior written permission except as expressly authorized. Statutory exceptions and prior grants remain unaffected.

CCBox builds on Claude Cage and agent-vm. Appendix A reproduces their upstream MIT notice. Third-party components, including noVNC (MPL-2.0) and the separate Mihomo executable (GPL-3.0), retain their own licenses. See [NOTICE](NOTICE), [third-party licenses](THIRD_PARTY_LICENSES) and the [noVNC license](ui/vendor/novnc/LICENSE.txt). Earlier releases retain the license terms under which they were obtained.

CCBox is independently developed and is unaffiliated with Anthropic.

## References and thanks

Thanks to the following projects for foundations and design references:

- agent-vm: the base CCBox is developed from.
- Lima: virtual machine management and the runtime for macOS and Linux guests.
- gvisor-tap-vsock: virtual machine networking.
- sshocker and SFTP: file sharing between the virtual machine and the host.
- noVNC: remote display and interaction in the browser.
- Mihomo: the built-in proxy core.
- code-server: the code editor in the browser.
- AIO Sandbox: references for the work environment and interaction design.
- claude-switcher and Claude-Guardian: references for network checks and security diagnostics.
