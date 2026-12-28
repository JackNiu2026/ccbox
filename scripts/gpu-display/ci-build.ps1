#requires -Version 7.0
# Provision only GitHub-hosted ephemeral Windows workers.
. "$PSScriptRoot/../windows-common.ps1"
if ($env:GITHUB_ACTIONS -ne 'true' -or $env:CCBOX_RUNNER_KIND -ne 'github-hosted' -or !$IsWindows) {
    throw 'This step installs SDL2 only on disposable GitHub-hosted Windows runners.'
}
$pin = (Get-Content "$PSScriptRoot/dependencies.json" -Raw | ConvertFrom-Json).msys2SDL2
$sdl = Get-VerifiedDependency $pin "$PWD/_output/windows-deps"
$env:MSYSTEM = 'UCRT64'
$env:CHERE_INVOKING = '1'
& "$env:CAGE_MSYS2_ROOT/usr/bin/bash.exe" -lc "pacman -U --noconfirm --needed '$($sdl.Replace('\','/'))'"
& "$PSScriptRoot/build.ps1" -RuntimeOnly
