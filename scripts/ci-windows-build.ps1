#requires -Version 7.0
# CI orchestration only. Builds the checked-out version and never publishes it.
[CmdletBinding()]
param([switch]$Release, [switch]$UnsignedPreview)
if ($Release -and $UnsignedPreview) { throw 'Choose either a signed release or an unsigned preview.' }
# Both are release candidates: corresponding sources, the release file name and
# release metadata. Only a signed release imports and uses signing credentials.
$candidate = $Release -or $UnsignedPreview
. (Join-Path $PSScriptRoot 'windows-common.ps1')
if (-not $IsWindows) { throw 'This CI entry point requires a disposable Windows runner.' }
if ($env:CAGE_BUILD_REF -notmatch '^[0-9A-Fa-f]{40}$') { throw 'CAGE_BUILD_REF must be a complete commit SHA.' }
$repository = Split-Path $PSScriptRoot -Parent
Push-Location $repository
$pfx = $null
$certificate = $null
$certificates = @()
$qemuSource = $null
$savedPath = $env:PATH
$savedCertificate = $env:CAGE_WINDOWS_CERT_SHA1
$savedStorageVolume = $env:CAGE_TEST_STORAGE_VOLUME
$storageTestRoot = $null
# One step runs every phase, because signing state must not outlive this
# process. Name each phase so a failure shows where it happened and how long
# the earlier phases took, without reading the whole log.
$script:phase = $null
$script:phaseStarted = $null
$script:phases = [System.Collections.Generic.List[object]]::new()
function Complete-CiPhase {
    param([string]$Result = 'passed')
    if (-not $script:phase) { return }
    $seconds = [int]([DateTime]::UtcNow - $script:phaseStarted).TotalSeconds
    $script:phases.Add([pscustomobject]@{ Name = $script:phase; Seconds = $seconds; Result = $Result })
    if ($env:GITHUB_ACTIONS) { Write-Host '::endgroup::' }
    Write-Host "Phase $Result after ${seconds}s: $($script:phase)"
    $script:phase = $null
}
function Enter-CiPhase {
    param([Parameter(Mandatory)][string]$Name)
    Complete-CiPhase
    $script:phase = $Name
    $script:phaseStarted = [DateTime]::UtcNow
    if ($env:GITHUB_ACTIONS) { Write-Host "::group::$Name" } else { Write-Host "== $Name" }
}
function Write-CiPhaseSummary {
    if (-not $env:GITHUB_STEP_SUMMARY -or $script:phases.Count -eq 0) { return }
    $lines = @('| Windows phase | Seconds | Result |', '| --- | ---: | --- |')
    $lines += $script:phases | ForEach-Object { "| $($_.Name) | $($_.Seconds) | $($_.Result) |" }
    $lines + '' | Out-File -FilePath $env:GITHUB_STEP_SUMMARY -Append -Encoding utf8
}
try {
    Enter-CiPhase 'Checkout identity and script tests'
    $actual = (& git rev-parse HEAD).Trim()
    if ($LASTEXITCODE -ne 0 -or $actual -ne $env:CAGE_BUILD_REF) { throw 'Checkout differs from the requested commit.' }
    $windowsPowerShell = Join-Path ([Environment]::SystemDirectory) 'WindowsPowerShell/v1.0/powershell.exe'
    # These tests read only the checkout. Run them before the long build so
    # a broken script fails in the first minute instead of after packaging.
    $scriptTests = @('windows-workbench-packages.tests.ps1', 'claude-desktop-windows.tests.ps1', 'windows-claude-cli.tests.ps1',
        'windows-host-enrollment.tests.ps1', 'windows-iso-setup.tests.ps1', 'windows-host-image.tests.ps1', 'new-windows-test-vm.tests.ps1')
    if (-not $Release) { $scriptTests += @('install-guest-powershell.tests.ps1', 'windows-evaluation.tests.ps1') }
    foreach ($test in $scriptTests) {
        Invoke-BuildTool $windowsPowerShell @('-NoProfile', '-NonInteractive', '-File', "scripts/guest-os/$test")
    }
    Invoke-BuildTool 'node' @('scripts/check-version.mjs')
    Invoke-BuildTool 'uv' @('run', '--no-project', '--python', '3.13', 'internal/workbench/cache_maintenance_test.py')
    $guestPython = (Get-Content -Raw 'scripts/guest-os/guest-clipboard-windows/cli-dependencies.json' | ConvertFrom-Json).python.version
    foreach ($suite in 'windows_cli_channel', 'windows_ccs_context', 'windows_ccs_policy', 'browser_assist', 'memory_guest') {
        Invoke-BuildTool 'uv' @('run', '--no-project', '--python', $guestPython, 'python', '-I', "internal/workbench/${suite}_test.py")
    }
    Invoke-BuildTool 'node' @('--test', 'internal/cage/browser-clipboard.test.mjs', 'scripts/windows-native-bridge.test.mjs')
    if ($candidate -and $env:GITHUB_EVENT_NAME -ne 'workflow_dispatch') { throw 'Release candidates require an explicitly dispatched release workflow.' }
    if ($Release) {
        Enter-CiPhase 'Release signing configuration'
        if ($env:CAGE_WINDOWS_SIGNING_PROVIDER -eq 'esigner') {
            foreach ($name in @('CAGE_ESIGNER_USERNAME', 'CAGE_ESIGNER_PASSWORD', 'CAGE_ESIGNER_CREDENTIAL_ID', 'CAGE_ESIGNER_CERTIFICATE_SERIAL', 'CAGE_ESIGNER_TOTP_SECRET')) {
                if (-not [Environment]::GetEnvironmentVariable($name)) { throw "Missing cage-release setting: $name" }
            }
            Assert-WindowsSigningConfiguration
            Invoke-BuildTool 'node' @('scripts/esigner.mjs', 'install')
        } elseif ($env:CAGE_WINDOWS_SIGNING_PROVIDER -and $env:CAGE_WINDOWS_SIGNING_PROVIDER -ne 'certificate-store') {
            throw 'Unknown Windows signing provider.'
        } elseif (-not $env:CAGE_WINDOWS_PFX_BASE64 -or -not $env:CAGE_WINDOWS_PFX_PASSWORD) {
            throw 'Configure CAGE_WINDOWS_PFX_BASE64 and CAGE_WINDOWS_PFX_PASSWORD in the cage-release environment.'
        }
        if ($env:CAGE_WINDOWS_SIGNING_PROVIDER -ne 'esigner') {
            $pfx = Join-Path $env:RUNNER_TEMP ('cage-signing-' + [guid]::NewGuid().ToString('N') + '.pfx')
            [IO.File]::WriteAllBytes($pfx, [Convert]::FromBase64String($env:CAGE_WINDOWS_PFX_BASE64))
            $password = ConvertTo-SecureString $env:CAGE_WINDOWS_PFX_PASSWORD -AsPlainText -Force
            $certificates = @(Import-PfxCertificate -FilePath $pfx -CertStoreLocation Cert:\CurrentUser\My -Password $password)
            Remove-Item -LiteralPath $pfx -Force
            $signers = @($certificates | Where-Object {
                $_.HasPrivateKey -and @($_.EnhancedKeyUsageList | Where-Object { $_.ObjectId -eq '1.3.6.1.5.5.7.3.3' }).Count -gt 0
            })
            if ($signers.Count -ne 1) { throw 'PFX must contain exactly one code-signing certificate with its private key.' }
            $certificate = $signers[0]
            $env:CAGE_WINDOWS_CERT_SHA1 = $certificate.Thumbprint
            Remove-Item Env:CAGE_WINDOWS_PFX_BASE64, Env:CAGE_WINDOWS_PFX_PASSWORD
        }
    }

    Enter-CiPhase 'Installer compiler and installation helper tests'
    & (Join-Path $PSScriptRoot 'install-nsis.ps1') -Destination $env:RUNNER_TEMP
    $env:PATH = (Join-Path $env:RUNNER_TEMP 'nsis-3.13') + [IO.Path]::PathSeparator + $env:PATH
    Invoke-BuildTool (Get-BuildCommand @('pwsh.exe', 'pwsh')) @('-NoProfile', '-NonInteractive', '-File', 'scripts/windows-workbench-smoke.test.ps1')
    # NSIS is x86 and resolves $SYSDIR to SysWOW64. Match its real helper host.
    $installationPowerShell = Join-Path $env:SystemRoot 'SysWOW64/WindowsPowerShell/v1.0/powershell.exe'
    & (Join-Path $PSScriptRoot 'test-windows-installation-files.ps1') -HelperShell $installationPowerShell -InstallerSmoke
    if ($candidate) {
        Enter-CiPhase 'Corresponding sources'
        & (Join-Path $PSScriptRoot 'prepare-qemu-release.ps1')
        $qemuSource = Join-Path $repository '_output/windows-qemu-sources/full-source.tar.gz'
    }
    Enter-CiPhase $(if ($Release) { 'Build and sign the application' } else { 'Build the application' })
    & (Join-Path $PSScriptRoot 'build-windows.ps1') -Release:$Release -OutputDirectory "$repository/_output/windows-amd64/app"
    Enter-CiPhase 'Go, PowerShell media and desktop shell tests'
    Invoke-BuildTool 'go' @('test', './internal/guestos', '-run', '^TestWindows(HostEnrollment|UserToolACL)', '-count=1')
    Invoke-BuildTool 'go' @('test', './internal/hostproxy', './internal/guestos', './cmd/cage', '-run', '^Test(ParallelPackage|DownloadLockCancellationAndReuse|WindowsPackageDownloadUsesBundledHostDownloader|HostDownloadParentExitCancels)', '-count=1')
    if (-not $Release) {
        Invoke-BuildTool $windowsPowerShell @('-NoProfile', '-NonInteractive', '-File', 'scripts/guest-os/windows-powershell-media.smoke.ps1',
            '-GuestToolsDirectory', "$repository/_output/windows-amd64/app/resources/guest-os")
    }
    Invoke-BuildTool 'dotnet' @('run', '--project', 'desktop/windows.tests/CCBox.Windows.Tests.csproj')
    # RUNNER_TEMP and the checkout share D: on hosted runners. Use a
    # unique system-drive directory, outside user data, for the other side.
    if (-not $env:CAGE_TEST_STORAGE_VOLUME) {
        $systemDrive = [IO.Path]::GetPathRoot($env:SystemRoot)
        $testDrive = [IO.Path]::GetPathRoot((Get-WindowsWorkbenchTestBase))
        if ($systemDrive -ne $testDrive) {
            $storageTestRoot = (New-Item -ItemType Directory -Path (Join-Path $systemDrive ('cage-storage-volume-' + [guid]::NewGuid().ToString('N')))).FullName
            $env:CAGE_TEST_STORAGE_VOLUME = $storageTestRoot
            Write-Host "Storage migration tests use separate drives: $testDrive -> $systemDrive"
        } else {
            Write-Warning 'No second test volume is configured; the cross-volume storage test will be skipped.'
        }
    }
    Invoke-InIsolatedTestTemp {
        Invoke-BuildTool 'go' @('test', './internal/workbench', './internal/appupdate', './internal/clipboardfiles', './internal/host', './internal/managedproxy', './internal/env', './internal/paths', './internal/mounts')
        Invoke-BuildTool 'go' @('test', './internal/cage', '-run', 'Test(Storage|Gate|ProxyRevision|ConfigChange|JobStop|CONNECT|SOCKS|DNS|RejectHostLAN|Credentials|ProxyHostname|SafetyReport|Renew)')
        Invoke-BuildTool 'go' @('test', './internal/vm', '-run', 'Test(NetworkConfined|WindowsQEMUIdentity)')
        Invoke-BuildTool 'go' @('test', 'github.com/lima-vm/lima/v2/pkg/driver/qemu', '-run', 'Test(WindowsFirmwareArgument|WindowsPackagedFirmwareBeatsOldUserCopy|WHPXQEMU64Features|WindowsCPUResolution)$')
        Invoke-BuildTool 'go' @('test', 'github.com/lima-vm/lima/v2/pkg/hostagent', '-run', '^TestResourceProbeCommand$')
        Invoke-BuildTool 'go' @('test', 'github.com/lima-vm/lima/v2/pkg/networks/usernet', '-run', 'TestNetstackWindowsNativeSocketPaths')
        Invoke-BuildTool 'go' @('vet', './cmd/cage', './internal/cage', './internal/workbench', './internal/appupdate', './internal/host')
    }
    Enter-CiPhase 'Package the installer'
    # Each isolated workflow job uploads one primary artifact at the established path.
    $version = Get-CageVersion $repository
    $packageArguments = @{ Release = $Release; UnsignedPreview = $UnsignedPreview; SkipBuild = $true
        AppDirectory = "$repository/_output/windows-amd64/app"; OutputDirectory = "$repository/_output/releases/$version/windows" }
    if ($candidate) { $packageArguments.QemuSourceArchive = $qemuSource }
    & (Join-Path $PSScriptRoot 'package-windows.ps1') @packageArguments
    $suffix = if ($candidate) { '' } else { '-unsigned' }
    $installTests = @{ Installer = "$repository/_output/releases/$version/windows/CCBox-$version-windows-amd64-setup$suffix.exe" }
    $installTests.PreviousLite = $false
    if (!$candidate -and $env:CCBOX_PACKAGE_MODE -eq 'lite' -and $env:CCBOX_TEST_LITE_UPGRADE -eq 'true') {
        $installTests.PreviousLite = $true
    }
    if (!$candidate -and $env:CCBOX_PACKAGE_MODE -in @('full', 'lite')) {
        Enter-CiPhase 'Build a separate host update for the first installation'
        $installMode = $env:CCBOX_PACKAGE_MODE
        $image = $env:CCBOX_BASE_IMAGE_FILE
        $pin = $env:CCBOX_BASE_IMAGE_SHA512
        $updateRoot = Join-Path $repository '_output/windows-test-update'
        try {
            $env:CCBOX_PACKAGE_MODE = 'update'
            $env:CCBOX_BASE_IMAGE_FILE = $null
            $env:CCBOX_BASE_IMAGE_SHA512 = $null
            & (Join-Path $PSScriptRoot 'build-windows.ps1') -SkipUI -OutputDirectory "$updateRoot/app"
            & (Join-Path $PSScriptRoot 'package-windows.ps1') -SkipBuild -AppDirectory "$updateRoot/app" -OutputDirectory "$updateRoot/package"
            $installTests.UpdateInstaller = "$updateRoot/package/CCBox-$version-windows-amd64-setup-unsigned.exe"
        } finally {
            $env:CCBOX_PACKAGE_MODE = $installMode
            $env:CCBOX_BASE_IMAGE_FILE = $image
            $env:CCBOX_BASE_IMAGE_SHA512 = $pin
        }
    }
    Enter-CiPhase 'Install, update and uninstall with isolated data'
    & (Join-Path $PSScriptRoot 'test-windows-install.ps1') @installTests
    if ($Release) {
        Enter-CiPhase 'Signed automatic update and rollback transactions'
        & (Join-Path $PSScriptRoot 'test-windows-update-flow.ps1')
    }
    if ($candidate) {
        if ($UnsignedPreview) { $env:CCBOX_UNSIGNED_PREVIEW = '1' }
        try { Invoke-BuildTool 'node' @('scripts/release-version.mjs', 'metadata', 'windows', "_output/releases/$version/windows/build-metadata.json") }
        finally { Remove-Item Env:CCBOX_UNSIGNED_PREVIEW -ErrorAction SilentlyContinue }
    }
    Complete-CiPhase
} catch {
    $failedPhase = $script:phase
    Complete-CiPhase 'failed'
    if ($env:GITHUB_ACTIONS -and $failedPhase) {
        # Workflow commands are single-line; the full error follows below.
        $message = ("$($_.Exception.Message)" -replace '\r?\n', ' ')
        Write-Host "::error title=Windows phase failed: ${failedPhase}::${message}"
    }
    throw
} finally {
    Write-CiPhaseSummary
    if ($pfx) { Remove-Item -LiteralPath $pfx -Force -ErrorAction SilentlyContinue }
    foreach ($imported in $certificates) {
        if ($imported.HasPrivateKey) {
            Remove-Item "Cert:\CurrentUser\My\$($imported.Thumbprint)" -DeleteKey -Force -ErrorAction SilentlyContinue
        } else {
            Remove-Item "Cert:\CurrentUser\My\$($imported.Thumbprint)" -Force -ErrorAction SilentlyContinue
        }
    }
    # Verified QEMU sources remain in the build cache; packaging copies them separately.
    $env:PATH = $savedPath
    $env:CAGE_WINDOWS_CERT_SHA1 = $savedCertificate
    $env:CAGE_TEST_STORAGE_VOLUME = $savedStorageVolume
    if ($storageTestRoot) { Remove-Item -LiteralPath $storageTestRoot -Recurse -Force -ErrorAction SilentlyContinue }
    Remove-Item Env:CAGE_ESIGNER_PASSWORD, Env:CAGE_ESIGNER_TOTP_SECRET -ErrorAction SilentlyContinue
    Pop-Location
}
