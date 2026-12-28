#requires -Version 7.0
# Example: ./scripts/dev-local.ps1 -Test { node scripts/check-ccbox-brand.mjs }
param([Parameter(Mandatory, Position=0)][scriptblock]$Command, [switch]$Test)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$repo = Split-Path $PSScriptRoot -Parent
$temp = Join-Path $repo 'tmp/t'
$cache = Join-Path $repo '_output/cache'
# Keep QA profiles separate from TEMP. Windows control sockets cannot live in TEMP.
$paths = @{
    TEMP = $temp
    TMP = $temp
    TMPDIR = $temp
    CCBOX_QA_TMP = Join-Path $repo 'tmp/q'
    GOCACHE = Join-Path $cache 'go-build'
    GOMODCACHE = Join-Path $cache 'go-mod'
    NUGET_PACKAGES = Join-Path $cache 'nuget'
    DOTNET_CLI_HOME = Join-Path $cache 'dotnet'
    npm_config_cache = Join-Path $cache 'npm'
    NODE_COMPILE_CACHE = Join-Path $cache 'node'
}
if ($Test) {
    # Give child tools a short, separate home for per-user test state and sockets.
    $paths.HOME = Join-Path $repo 'tmp/h'
    if ($IsWindows) {
        $paths.USERPROFILE = $paths.HOME
        $paths.APPDATA = Join-Path $paths.HOME 'AppData/Roaming'
        $paths.LOCALAPPDATA = Join-Path $paths.HOME 'AppData/Local'
    }
}
$saved = @{}
$previousErrorMode = $null
Push-Location -LiteralPath $repo
try {
    foreach ($key in $paths.Keys) {
        $path = $paths[$key]
        [IO.Directory]::CreateDirectory($path) | Out-Null
        $saved[$key] = [Environment]::GetEnvironmentVariable($key)
        [Environment]::SetEnvironmentVariable($key, $path)
    }
    if ($Test -and $IsWindows) {
        # Keep local Go workers from occupying every core alongside a running VM.
        if (!$env:GOMAXPROCS) {
            $saved.GOMAXPROCS = $env:GOMAXPROCS
            $env:GOMAXPROCS = [Math]::Min(2, [Environment]::ProcessorCount)
        }
        # Child tools must report loader failures via their exit status rather
        # than block unattended tests on a Windows error dialog.
        if (-not ('CCBox.QA.ErrorMode' -as [type])) {
            Add-Type -Namespace CCBox.QA -Name ErrorMode -MemberDefinition @'
[System.Runtime.InteropServices.DllImport("kernel32.dll")]
public static extern uint GetErrorMode();
[System.Runtime.InteropServices.DllImport("kernel32.dll")]
public static extern uint SetErrorMode(uint mode);
'@
        }
        # SEM_FAILCRITICALERRORS | SEM_NOGPFAULTERRORBOX
        $previousErrorMode = [CCBox.QA.ErrorMode]::SetErrorMode([CCBox.QA.ErrorMode]::GetErrorMode() -bor 3)
    }
    & $Command
} finally {
    if ($null -ne $previousErrorMode) {
        [void][CCBox.QA.ErrorMode]::SetErrorMode($previousErrorMode)
    }
    foreach ($key in $saved.Keys) {
        if ($null -eq $saved[$key]) {
            Remove-Item -LiteralPath "Env:$key" -ErrorAction SilentlyContinue
        } else {
            [Environment]::SetEnvironmentVariable($key, $saved[$key])
        }
    }
    Pop-Location
}
