CCBox for Windows 10 and Windows 11 (x64)

Install CCBox for the current Windows user. On the Shortcuts page, choose a
desktop shortcut and Start menu entries. Both are selected on a fresh install.
Upgrades remember the selection. Open CCBox from either selected location.
The launcher is CCBox.exe and the backend is resources\ccbox-core.exe.
Upgrades from earlier versions also retain compatible copies at the old
paths for existing shortcuts, update helpers and command-line scripts.
For a first installation, the default is D:\CCBox when D: is a local fixed
drive, or %LOCALAPPDATA%\Programs\CCBox otherwise. Upgrades keep the existing
installation folder. You can choose another location in the installer.
No Go, Node.js, .NET SDK, QEMU, OpenSSH or Clash installation is required.
CCBox uses the installed Microsoft WebView2 runtime. If needed, the
installer downloads the runtime from Microsoft with ccbox.org
as a backup. To import the exact x64 installer, copy the Microsoft link in
setup and transfer the downloaded file to this computer. Update packages
require WebView2 to be installed already.

Requirements: Windows 10 22H2 (build 19045) or Windows 11, Intel/AMD 64-bit
processor with hardware virtualization enabled, and Windows Hypervisor Platform.
Enable Windows Hypervisor Platform in "Turn Windows features on or off", then
restart Windows if CCBox reports that the hypervisor is unavailable.
Windows on ARM and 32-bit Windows are not supported by this package.

In CCBox, choose an environment data folder before starting the environment if
you want the Linux image, cache and virtual disks on another drive. Follow the
setup prompts to download the Linux image and configure your own proxy for tools.
Proxy service and Claude account are not included. Changes to shared projects
affect the original files.

Updates preserve the CCBox configuration, virtual disk and project files.
Projects and links inside the installation folder are retained. Modified files
that conflict with the new program, and unrecognized libraries in program load
directories, are kept in CCBox-preserved-files inside that folder. Changes made
during installation can also be retained in its late-* subdirectories.
If recovery is interrupted, a .ccbox-installation.json record beside the
application folder identifies the retained installation, staged and backup
folders. Keep the record and those folders until recovery is complete.
Automatic updates stop application launch while recovery remains incomplete.
Stop the environment and quit CCBox before running an installer manually.
In-app updates stop the environment after your confirmation, verify the new
installer and publisher, and restart the application after installation.
If installation fails while the original program is intact, CCBox reopens it
without replacing its directory. If the new version cannot become ready, CCBox
attempts to restore the previous program and keeps the latest personal files.
Unsigned development builds cannot install automatic updates.

When upgrading from Windows v0.1.7 to a version containing the updater fix,
run the current CCBox installer manually once. Save work, stop the environment,
and quit CCBox, then run the installer under the same Windows user and keep the
existing installation folder. Accounts, configuration, credentials, projects
and environment disks are preserved. After checking the reopened application,
use in-app updates for subsequent versions. Resolve any pending recovery record
before attempting another installation.

Uninstall using Windows Settings > Apps > Installed apps (Windows 11) or
Apps & features (Windows 10). Uninstall removes application files and shortcuts.
By default, CCBox keeps the Debian environment for reuse after reinstallation.
To permanently delete its virtual disk, installed software and files, clear
"Keep my Debian environment" and confirm deletion when prompted. Host projects,
shared folders and account settings are kept in either case.
If personal files remain inside the installation folder, the folder remains
available for a later installation.
Microsoft WebView2 is a shared runtime and is not removed by CCBox uninstall.


See docs/windows.md in the CCBox source for installation and support instructions.
