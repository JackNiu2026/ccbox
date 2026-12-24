<div align="center">

<h1>CCBox</h1>

**Keep Claude in a box — to better protect our time together**

<img src="assets/ccbox-logo.png" alt="CCBox" width="320" />

[MIT](LICENSE)

**[Project home](https://ccbox.org/en/) · [Download](https://ccbox.org/en/#download) · [User guide (Chinese)](./docs/guide/index.md) · [FAQ (Chinese)](./docs/guide/troubleshooting.md)**

[简体中文](README.md) · [繁體中文](README.zh-TW.md) · [English](README.en.md)

</div>

> **CCBox 1.3.0 (unreleased)**
>
> The table below describes changes in this repository. The [official downloads](#download-and-install) and checksums still refer to **1.2.7**.

| Task | Changes in 1.3.0 |
| --- | --- |
| First installation | The full installer includes the Debian 13 image, Chromium, the editor and essential tools. Creating the default VM requires no further downloads for these components. |
| Updating an existing environment | The lightweight update replaces the desktop application and keeps the original VM disk, configuration and storage location. Finish creating the environment with the full installer before using lightweight updates. |
| Sharing local files | Open File sharing in the sidebar to review projects and individual folders and adjust the VM’s access permissions. |
| Backup and migration | Choose a backup interval and folder for local Claude Code memory. To move to another computer, stop the VM and export the environment from the cold migration section in Settings. |
| Windows | The default window is 1280 × 850 with display scaling. Minimize keeps the taskbar button. Closing the window lets you move it to the system tray, quit or cancel. |

Sign-in, licensing and online services still require a connection. New environments install Claude Code in the background after network checks pass. Linux hosts still need virtualization support and desktop libraries. See the [installation notes](docs/first-run.md) and [cold migration guide](docs/ccbox-cold-migration.md) in Chinese.

## Fed up with Anthropic

As ordinary users who just want to talk and work with Claude, we got tired of juggling VPS instances, fingerprint browsers and environment checks, and of worrying about account bans and lost money. So we built **CCBox**: **a ready-to-use desktop app where you configure your own network proxy and manage the isolated environment, time zone, language and environment checks in one place.**

CCBox lets you work with Claude in a system you know: a macOS virtual machine on a Mac, a Windows virtual machine on Windows, or a lightweight Linux environment. Terminal, browser, editor and the official Claude Desktop share one workbench; projects are shared only when you choose, and the network is managed separately. You can also connect your own server, or pick up tasks from your phone. Key features:

- Network settings isolated from the host; CCBox routes all network traffic inside its environment through its own proxy
- Fingerprint settings isolated from the host, including time zone and language, which can follow the proxy IP automatically
- End-to-end support for the Claude workflow (browser sign-in, authorization, the Claude Code process)
- Built-in network and isolation checks keep the environment offline when a critical check fails or evidence is incomplete; community and third-party checks add further reference

![CCBox workbench](www/public/workbench-preview.jpg)

## What you can do with it

- **Work in one window.** Run Claude Code in the terminal, review changes in the editor, and use the CCBox browser to preview services and sign in.
- **Quick setup.** Confirm the guest and storage folder. Choose a route when you first turn on the workspace switch. Existing environments keep their virtual disks. [Choose a guest system](docs/guide/guest-systems.md)
- **Control what you share.** Only the default workspace and project folders you explicitly open are shared; the host's Claude sign-in, browser profiles and SSH keys are never imported automatically.
- **One-click startup.** Use the switch in the top right to start the environment and follow all 11 checks. Failed critical checks keep the environment offline. CCBox never falls back to a direct connection.
- **Pick up where you left off.** Tools, files and sign-in state persist on the virtual disk, and background tasks can keep running after you close the window.
- **Manage several Claude Code subscriptions.** Check quotas, assign accounts to new sessions, and with explicit permission switch accounts while keeping history. [Claude Code](docs/guide/accounts.md)
- **Put the environment on your own server.** Deploy to or connect a Linux VPS over SSH; tools, tasks and data stay on the server, no KVM required. [Cloud and SSH](docs/guide/cloud.md)
- **Reach devices over a private network.** Sign in to Tailscale inside CCBox, see the devices on your network, and use SSH, web and other TCP services. [Tailscale](docs/guide/tailscale.md)

Browser bookmarks, private sessions, cookies, extensions, plus appearance, resources, storage and tool updates are covered in the [full user guide](./docs/guide/index.md).

## Quick start

Send this to your agent (Codex, WorkBuddy — anything but Claude Code 😁):

```markdown
Install CCBox for me and set CCBox's proxy to the xxx node of my local Clash.
```

All you need is a reliable proxy node. This project does not promote any proxy provider.

## Download and install

**CCBox 1.2.7** · [Official downloads](https://ccbox.org/en/#download) · [Release notes](https://ccbox.org/downloads/1.2.7/release-notes.txt) · [SHA-256 checksums](https://ccbox.org/downloads/1.2.7/SHA256SUMS)

| Host | 1.2.7 installer | Requirements |
| --- | --- | --- |
| Windows x64 | [Download EXE](https://ccbox.org/downloads/1.2.7/CCBox-1.2.7-windows-amd64-setup.exe) | Windows 10 22H2 or Windows 11. Manual preview. Check the release notes. |
| Mac · Apple Silicon | [Download DMG](https://ccbox.org/downloads/1.2.7/CCBox-1.2.7-macos-arm64.dmg) | macOS 14 or later. Notarized, manual installation. |
| Mac · Intel | [Download DMG](https://ccbox.org/downloads/1.2.7/CCBox-1.2.7-macos-amd64.dmg) | macOS 14 or later with VT-x. Preview without Apple notarization. |
| Linux x86_64 | [Download DEB](https://ccbox.org/downloads/1.2.7/CCBox-1.2.7-linux-amd64.deb) | Debian 12, Ubuntu 22.04 or 24.04. Local VMs require KVM. |

The website offers 1.2.7. Windows update notifications remain on 1.2.6. macOS and Linux offer manual updates to 1.2.7. Read the release notes first.

For a first install, [follow the installation guide](docs/guide/installation.md) to verify the SHA-256 checksum, install CCBox and choose a route on first start. Windows ARM64 and Linux ARM64 are unsupported. A Windows 11 guest requires a Windows 11 Pro, Enterprise or Education host with Hyper-V.

The installer includes the workbench and the proxy core; you do not need Go, Node.js, Docker or Clash first. When you create the environment for the first time, choose the guest system and storage location, then CCBox prepares the official system image and development tools. macOS and Windows are used under their own licenses; CCBox does not provide system licenses, proxy services or Claude accounts.

### Upgrading to 1.2.7

1. Older desktop clients that use the official CCBox update feed show a notice when they check for updates. Download the installer from the notice or choose to be reminded tomorrow. If no notice appears, use the table above.
2. Verify the SHA-256 checksum, save your work, stop the environment and quit CCBox.
3. Upgrade manually in place. On Windows, keep the existing installation folder. On Mac, replace CCBox in Applications. On Linux, run `sudo apt install ./CCBox-1.2.7-linux-amd64.deb` in your download directory.

This update replaces only the host application. Keep the existing profile, virtual disk and data directories, including `BoxData`, legacy `CageData` and custom paths. If first-time setup appears unexpectedly, check the original drive and paths before proceeding. Avoid creating a new environment. [Upgrade and uninstall](docs/guide/maintenance.md)

## Get started in three steps

### 1. Confirm your environment and storage

Install the version for your computer. Set up your account, confirm storage and save to enter the workspace. [Installation](docs/guide/installation.md)

### 2. Turn on the switch and choose a route

Use the switch at the top right. Import a subscription or local configuration, or add a node manually. Choose your exit and apply the proxy. Use Routes in the sidebar to refresh subscriptions and test latency. [Network and proxy](docs/guide/network.md)

### 3. Start the environment and open Claude

Create and start the environment. Wait for the checks to pass. Minimize to keep working in the background, or select Stop environment to shut down. Open Claude on the web, Claude Desktop or Claude Code from the dashboard. [Workspace guide](docs/guide/workbench.md)

## Know these limits before you start

- **Shared projects are your real files.** Edits and deletions in shared projects, including Git operations, change the original files on your computer. Use version control or backups and review your commits.
- **Projects are not isolated from each other.** Projects in the same CCBox configuration share the guest system, tools, accounts and file system. Switching guest systems needs a separate installation; data in the original environment is kept.
- **Network access is deliberately limited.** By default public egress supports IPv4 TCP, and DNS goes through the same proxy; public UDP, IPv6, ICMP and direct connections to the host or LAN are restricted. Once you enable Tailscale, devices are reachable according to your private network's permissions.
- **Checks are evidence, not a guarantee.** Network checks show the current configuration and sampled evidence; they cannot guarantee that an account will avoid platform restrictions and do not replace a full virtualization security audit.

See [Network and data boundaries](docs/getting-started.md#网络与数据边界) for details.

## Documentation and contributing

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

The project is evolving quickly. Join the community group to share feedback; maintainers from the community are welcome.

## Origins and license

CCBox is developed from Claude Cage, which is based on agent-vm.

The project's main license is [MIT](LICENSE). Bundled components keep their own licenses, and Mihomo is distributed as a separate executable under GPL-3.0; see also [NOTICE](NOTICE) · [Third-party licenses](THIRD_PARTY_LICENSES) · [noVNC](ui/vendor/novnc/LICENSE.txt).

CCBox is an independent community project and is not affiliated with Anthropic.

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
