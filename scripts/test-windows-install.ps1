#requires -Version 7.0
# Runs only on a disposable Windows test user. Does not start a VM.
[CmdletBinding()]
param([Parameter(Mandatory)][string]$Installer, [string]$UpdateInstaller, [switch]$PreviousLite)
. (Join-Path $PSScriptRoot 'windows-common.ps1')
if (-not $IsWindows) { throw 'Installation smoke tests must run on Windows.' }
$target = Join-Path $env:LOCALAPPDATA ('Programs/Cage-test-' + [guid]::NewGuid().ToString('N'))
$savedKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\ccBox'
if (Test-Path $savedKey) { throw 'Use a disposable Windows user without an existing Cage installation.' }
$fixture = Join-Path $PSScriptRoot 'personal-data-fixture.mjs'
$manifest = Join-Path ([IO.Path]::GetTempPath()) ('cage-personal-data-' + [guid]::NewGuid().ToString('N') + '.json')
Invoke-BuildTool 'node' @($fixture, 'seed', $env:USERPROFILE, $manifest)
function Assert-PersonalData {
    Invoke-BuildTool 'node' @($fixture, 'verify', $env:USERPROFILE, $manifest)
}
function Run-Installer {
    param([switch]$Update, [int]$ExpectedExitCode = 0, [string[]]$ShortcutOptions = @())
    $installationReport = Join-Path (Get-WindowsWorkbenchTestBase) ('cage-smoke-installation-' + [guid]::NewGuid().ToString('N') + '.json')
    $arguments = @('/S', "/DIAGNOSTICS=$installationReport")
    if ($Update) { $arguments += '/UPDATE' }
    $arguments += $ShortcutOptions
    $arguments += "/D=$target"
    $process = Start-Process -FilePath $Installer -ArgumentList $arguments -PassThru
    if (-not $process.WaitForExit(300000)) { throw 'Installer exceeded five minutes.' }
    if ($process.ExitCode -ne $ExpectedExitCode) {
        foreach ($path in @($installationReport, "$installationReport.helper.json")) {
            try {
                if ((Test-Path -LiteralPath $path -PathType Leaf) -and (Get-Item -LiteralPath $path).Length -le 8192) {
                    $value = Get-Content -LiteralPath $path -Raw | ConvertFrom-Json -AsHashtable
                    $safe = @{phase = $value['phase']; status = $value['status']; helperExit = $value['helperExit']; operation = $value['operation']; pointerSize = $value['pointerSize']}
                    if ($value['errors']) { $safe.errors = @($value['errors'] | Select-Object -First 4 | ForEach-Object { @{type = $_['type']; hresult = $_['hresult']} }) }
                    Write-Host ('Cage installer diagnostic: ' + ($safe | ConvertTo-Json -Depth 4 -Compress))
                }
            } catch { Write-Warning 'The bounded installer diagnostic could not be read.' }
        }
        throw "Installer returned $($process.ExitCode), expected $ExpectedExitCode"
    }
}
$desktopShortcut = Join-Path ([Environment]::GetFolderPath('DesktopDirectory')) 'CCBox.lnk'
$startMenuDirectory = Join-Path ([Environment]::GetFolderPath('Programs')) 'CCBox'
$otherDesktop = Join-Path ([Environment]::GetFolderPath('DesktopDirectory')) 'IndependentApp.lnk'
$otherMenu = Join-Path ([Environment]::GetFolderPath('Programs')) 'IndependentApp'
if ((Test-Path -LiteralPath $otherDesktop) -or (Test-Path -LiteralPath $otherMenu)) { throw 'The other product shortcut fixture requires a disposable user.' }
New-Item -ItemType Directory -Path $otherMenu | Out-Null
$otherShortcuts = @($otherDesktop, (Join-Path $otherMenu 'IndependentApp.lnk'), (Join-Path $otherMenu 'Uninstall IndependentApp.lnk'))
foreach ($path in $otherShortcuts) { Set-Content -LiteralPath $path -Value 'Independent other product shortcut fixture' -Encoding utf8NoBOM }
$otherHashes = @($otherShortcuts | Get-FileHash -Algorithm SHA256)
function Assert-Shortcuts {
    param([bool]$Desktop, [bool]$StartMenu)
    foreach ($file in $otherHashes) {
        if (!(Test-Path -LiteralPath $file.Path -PathType Leaf) -or (Get-FileHash -LiteralPath $file.Path -Algorithm SHA256).Hash -ne $file.Hash) {
            throw 'CCBox changed a shortcut belonging to another product.'
        }
    }
    if ((Test-Path -LiteralPath $desktopShortcut) -ne $Desktop) { throw 'Desktop shortcut differs from the installer selection.' }
    foreach ($name in @('CCBox.lnk', '卸载 CCBox.lnk')) {
        if ((Test-Path -LiteralPath (Join-Path $startMenuDirectory $name)) -ne $StartMenu) { throw "Start menu shortcut differs from the installer selection: $name" }
    }
    if ($Desktop) {
        $shell = New-Object -ComObject WScript.Shell
        if ($shell.CreateShortcut($desktopShortcut).TargetPath -ne (Join-Path $target 'CCBox.exe')) { throw 'Desktop shortcut targets a different installation.' }
    }
}
# Cover the directory-picker path where the user creates an empty folder first.
New-Item -ItemType Directory -Path $target | Out-Null
if ($PreviousLite) {
    if ($env:GITHUB_ACTIONS -ne 'true' -or $env:CCBOX_PACKAGE_MODE -ne 'lite') {
        throw 'Historical upgrades require an isolated Lite CI job.'
    }
    $candidatePath = $Installer
    $Installer = Get-VerifiedDependency @{
        file = 'CCBox-1.3.1-windows-amd64-setup.exe'
        url = 'https://ccbox.org/downloads/1.3.1/lite/CCBox-1.3.1-windows-amd64-setup.exe'
        algorithm = 'SHA256'
        hash = '64644cd4dfbdb04c837460e37ba7e76a0540261e0b57ff78f64c159bbb5022d3'
    } (Join-Path $env:RUNNER_TEMP 'previous-lite')
    Run-Installer
    Assert-PersonalData
    $Installer = $candidatePath
    $exe = Join-Path $target 'CCBox.exe'
    if ((Get-ItemProperty -LiteralPath $savedKey).DisplayVersion -ne '1.3.1') { throw 'Wrong baseline' }
    $oldHash = (Get-FileHash -LiteralPath $exe).Hash
    $markers = foreach ($folder in @("$target/BoxData", "$target/CageData", "$env:RUNNER_TEMP/custom-storage")) {
        New-Item -ItemType Directory -Path $folder | Out-Null
        $path = Join-Path $folder 'disk-marker'
        [IO.File]::WriteAllBytes($path, [guid]::NewGuid().ToByteArray())
        Get-FileHash -LiteralPath $path
    }
    function Assert-PreviousData {
        Assert-PersonalData
        foreach ($marker in $markers) {
            if ((Get-FileHash -LiteralPath $marker.Path).Hash -ne $marker.Hash) { throw 'Storage marker changed' }
        }
    }
    $lock = [IO.File]::Open($exe, 'Open', 'Read', 'Read')
    try { Run-Installer -Update -ExpectedExitCode 2 } finally { $lock.Dispose() }
    if ((Get-FileHash -LiteralPath $exe).Hash -ne $oldHash) { throw 'Failed upgrade changed 1.3.1' }
    Assert-PreviousData
    Run-Installer -Update -ShortcutOptions @('/DESKTOPSHORTCUT=1', '/STARTMENUSHORTCUT=1')
    Assert-PreviousData
    if ((Get-FileHash -LiteralPath $exe).Hash -ne (Get-FileHash "$PSScriptRoot/../_output/windows-amd64/app/CCBox.exe").Hash) {
        throw 'Candidate was not installed'
    }
    foreach ($marker in $markers) {
        [IO.File]::Delete($marker.Path)
        [IO.Directory]::Delete((Split-Path -Parent $marker.Path))
    }
    Write-Host 'Verified 1.3.1 Lite, locked-file failure, retry, candidate binary and preserved storage markers.'
} else {
    Run-Installer
}
if ($env:CCBOX_PACKAGE_MODE -eq 'lite' -and $env:CCBOX_GPU_MANIFEST_SHA256) {
    $gpu = Join-Path $target 'resources/runtime/qemu/ccbox-gpu'
    if ((Get-FileHash "$gpu/display.json").Hash -ne $env:CCBOX_GPU_MANIFEST_SHA256) { throw 'Installed GPU manifest mismatch' }
    $files = Get-Content "$gpu/display.json" -Raw | ConvertFrom-Json -AsHashtable
    foreach ($name in $files.Keys) {
        if ((Get-FileHash -LiteralPath (Join-Path $gpu $name)).Hash -ne $files[$name]) { throw "Installed GPU mismatch: $name" }
    }
    Write-Host "Verified $($files.Count) installed GPU binaries."
}
Assert-PersonalData
Assert-Shortcuts $true $true
$registration = Get-ItemProperty -LiteralPath $savedKey
if ($registration.Publisher -ne 'CCBox' -or $registration.URLInfoAbout -ne 'https://ccbox.org/') { throw 'Incorrect CCBox publisher or homepage.' }
if (-not (Test-Path -LiteralPath (Join-Path $target 'CCBox.exe'))) { throw 'Installer did not create CCBox.exe.' }
$runtimeBundled = Test-Path -LiteralPath (Join-Path $target 'resources/runtime/MicrosoftEdgeWebView2RuntimeInstallerX64.exe')
if ($runtimeBundled -ne ($env:CCBOX_PACKAGE_MODE -notin @('lite', 'update'))) {
    throw "WebView2 payload differs from expected package mode: $env:CCBOX_PACKAGE_MODE"
}
foreach ($program in @('CCBox.exe', 'resources/ccbox-core.exe')) {
    $identity = [Diagnostics.FileVersionInfo]::GetVersionInfo((Join-Path $target $program))
    if ($identity.FileDescription -cne 'CCBox' -or $identity.ProductName -cne 'CCBox') {
        throw "Windows application display name is incorrect for $program"
    }
}
if ($registration.DisplayIcon -ne "$(Join-Path $target 'CCBox.exe'),0") { throw 'Incorrect CCBox display icon.' }
foreach ($old in @('Cage.exe', 'resources/cage.exe')) {
    if (Test-Path -LiteralPath (Join-Path $target $old)) { throw "Fresh install contains a legacy executable: $old" }
}
foreach ($file in @('new-windows-guest.ps1', 'windows-guest-media.ps1', 'install-guest-powershell.cmd', 'publish-windows-component-manifest.ps1')) {
    if (!(Test-Path -LiteralPath (Join-Path $target "resources/guest-os/$file") -PathType Leaf)) {
        throw "Installed app is missing a Windows guest setup file: $file"
    }
}
$phoneImports = @'
import { pathToFileURL } from 'node:url';
import { join } from 'node:path';
for (const file of ['windows-phone-browser.mjs', 'modules/browser-phone.mjs'])
  await import(pathToFileURL(join(process.argv[1], file)));
'@
Invoke-BuildTool 'node' @('--input-type=module', '--eval', $phoneImports, (Join-Path $target 'resources/guest-os/payload'))
Invoke-BuildTool (Join-Path $target 'resources/ccbox-core.exe') @('--help')
Invoke-BuildTool (Join-Path $target 'resources/ccbox-core.exe') @('verify-vm-assets')
Invoke-BuildTool (Join-Path $target 'resources/ccbox-core.exe') @('verify-web-assets')
Invoke-BuildTool (Join-Path $target 'resources/mihomo.exe') @('-v')
Invoke-BuildTool (Join-Path $target 'resources/runtime/qemu/qemu-system-x86_64.exe') @('--version')
Invoke-BuildTool (Join-Path $target 'resources/runtime/openssh/ssh.exe') @('-V')
# Use the same isolated profile, process lifetime and retained diagnostics as
# build acceptance. The pre-existing default profile holds preservation markers.
Assert-WindowsWorkbench -AppDirectory $target
Assert-PersonalData
Invoke-BuildTool 'node' @((Join-Path $PSScriptRoot 'verify-package-media.mjs'), $target, 'resources', 'amd64')
if ($env:CCBOX_PACKAGE_MODE -eq 'lite' -and $env:CCBOX_QA_VERIFY_MEDIA -eq '1') {
    $handoff = [guid]::NewGuid().ToString('N')
    $mediaCheck = @((Join-Path $PSScriptRoot '../ui/scripts/packaged-startup-smoke.mjs'), (Join-Path $target 'resources/ccbox-core.exe'))
    Invoke-BuildTool 'node' ($mediaCheck + @('prepare', $handoff))
    Invoke-BuildTool 'node' ($mediaCheck + @('reopen', $handoff))
    $handoffRoot = Join-Path $env:CCBOX_QA_TMP "handoff-$handoff"
    $handoffFiles = @(Get-ChildItem -LiteralPath (Join-Path $handoffRoot 'qa-disk') -Recurse -File -Filter '*.qcow2')
    if ($handoffFiles.Count -ne 1) { throw 'Expected one prepared Debian disk.' }
    $handoffHashes = Get-FileHash -LiteralPath @($handoffFiles[0].FullName, (Join-Path $handoffRoot 'profile/initialization.json')) -Algorithm SHA512
}
# Protect each storage convention during both failed and successful updates.
$storageMarkers = @()
if ($UpdateInstaller) {
    $installMode = $env:CCBOX_PACKAGE_MODE
    if ($env:CCBOX_PACKAGE_MODE -notin @('full', 'lite') -or (Get-FileHash $Installer).Hash -eq (Get-FileHash $UpdateInstaller).Hash) {
        throw 'Expected distinct first-install and host-update packages.'
    }
    $Installer = $UpdateInstaller
    $storageMarkers = foreach ($folder in @("$target/BoxData", "$target/CageData", "$env:RUNNER_TEMP/ccbox-custom-storage")) {
        New-Item -ItemType Directory -Path $folder | Out-Null
        $path = Join-Path $folder 'disk-id'
        [IO.File]::WriteAllBytes($path, [guid]::NewGuid().ToByteArray())
        Get-FileHash -LiteralPath $path
    }
}
function Assert-StorageMarkers {
    foreach ($marker in $storageMarkers) {
        if ((Get-FileHash -LiteralPath $marker.Path).Hash -ne $marker.Hash) { throw 'Host update changed storage identity.' }
    }
}
# A locked installed executable must fail before replacing the installation.
$before = (Get-FileHash -LiteralPath (Join-Path $target 'CCBox.exe') -Algorithm SHA256).Hash
$locked = [IO.File]::Open((Join-Path $target 'CCBox.exe'), [IO.FileMode]::Open, [IO.FileAccess]::Read, [IO.FileShare]::Read)
try { Run-Installer -Update -ExpectedExitCode 2 } finally { $locked.Dispose() }
Assert-PersonalData
if ((Get-FileHash -LiteralPath (Join-Path $target 'CCBox.exe') -Algorithm SHA256).Hash -ne $before) { throw 'Failed update replaced the existing application.' }
Assert-StorageMarkers
Run-Installer -Update
Assert-StorageMarkers
Assert-PersonalData
Assert-Shortcuts $true $true
if ($UpdateInstaller) {
    try {
        $env:CCBOX_PACKAGE_MODE = 'update'
        Invoke-BuildTool 'node' @((Join-Path $PSScriptRoot 'verify-package-media.mjs'), $target, 'resources', 'amd64')
        Invoke-BuildTool (Join-Path $target 'resources/ccbox-core.exe') @('verify-vm-assets')
        if (Test-Path -LiteralPath (Join-Path $target 'resources/runtime/MicrosoftEdgeWebView2RuntimeInstallerX64.exe')) {
            throw 'A lightweight upgrade left the previous WebView2 installer behind.'
        }
        if ($installMode -eq 'lite' -and $env:CCBOX_QA_VERIFY_MEDIA -eq '1') {
            foreach ($item in $handoffHashes) {
                if ((Get-FileHash -LiteralPath $item.Path -Algorithm SHA512).Hash -ne $item.Hash) { throw 'Update changed prepared media or progress.' }
            }
            Invoke-BuildTool 'node' ($mediaCheck + @('after-update', $handoff))
        }
        Assert-WindowsWorkbench -AppDirectory $target
        Assert-PersonalData
        Write-Host "$installMode installation to host update retained all original personal data."
    } finally { $env:CCBOX_PACKAGE_MODE = $installMode }
    foreach ($marker in $storageMarkers) {
        [IO.File]::Delete($marker.Path)
        [IO.Directory]::Delete((Split-Path -Parent $marker.Path))
    }
}
Run-Installer -Update -ShortcutOptions @('/DESKTOPSHORTCUT=0', '/STARTMENUSHORTCUT=0')
Assert-Shortcuts $false $false
Run-Installer -Update
Assert-Shortcuts $false $false
Run-Installer -Update -ShortcutOptions @('/DESKTOPSHORTCUT=1', '/STARTMENUSHORTCUT=0')
Assert-Shortcuts $true $false
Run-Installer -Update -ShortcutOptions @('/DESKTOPSHORTCUT=0', '/STARTMENUSHORTCUT=1')
Assert-Shortcuts $false $true
Run-Installer -Update -ShortcutOptions @('/DESKTOPSHORTCUT=1', '/STARTMENUSHORTCUT=1')
Assert-Shortcuts $true $true
Assert-PersonalData
$uninstall = Start-Process -FilePath (Join-Path $target 'Uninstall.exe') -ArgumentList @('/S') -PassThru
if (-not $uninstall.WaitForExit(120000) -or $uninstall.ExitCode -ne 0) { throw 'Uninstall failed.' }
# NSIS may relaunch its uninstaller from TEMP so that it can delete the original.
# The launcher can disappear before the worker clears registration and shortcuts.
$deadline = [DateTime]::UtcNow.AddSeconds(120)
while (((Test-Path -LiteralPath $target) -or (Test-Path $savedKey) -or
        (Test-Path -LiteralPath $desktopShortcut) -or (Test-Path -LiteralPath $startMenuDirectory)) -and
        [DateTime]::UtcNow -lt $deadline) { Start-Sleep -Milliseconds 200 }
if (Test-Path -LiteralPath (Join-Path $target 'CCBox.exe')) { throw 'Uninstall left CCBox.exe behind.' }
if (Test-Path -LiteralPath (Join-Path $target 'Uninstall.exe')) { throw 'Uninstall left its launcher behind.' }
if (Test-Path -LiteralPath $target) { throw 'Uninstall left packaged files or directories that would block installation into the same folder.' }
if (Test-Path $savedKey) { throw 'Uninstall left the Cage registration behind.' }
Assert-PersonalData
Assert-Shortcuts $false $false
foreach ($path in $otherShortcuts) { Remove-Item -LiteralPath $path }
Remove-Item -LiteralPath $otherMenu
Write-Host 'Install, WebView2 workbench, reinstall, uninstall and user-data preservation passed. VM startup was not tested.'
