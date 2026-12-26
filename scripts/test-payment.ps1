#requires -Version 7.0
# Browser test uses a disposable account, profile, key and loopback-only server.
param([switch]$Interactive)
$ErrorActionPreference = 'Stop'
# Prefer the caller's tools. Use the existing local workspace tools when
# running from a development shell without Go or a Playwright installation.
$localGo = Join-Path $PSScriptRoot '../_output/dev128/go/bin/go.exe'
$go = if (Get-Command go -ErrorAction SilentlyContinue) { 'go' } elseif (Test-Path $localGo) { (Resolve-Path $localGo).Path } else { throw 'Go is required.' }
$runtime = Join-Path $HOME '.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'
& (Join-Path $PSScriptRoot 'dev-local.ps1') -Test {
    $output = Join-Path (Get-Location) '_output/payment'
    [IO.Directory]::CreateDirectory($output) | Out-Null
    $binary = Join-Path $output ('ccbox-license-sandbox' + $(if ($IsWindows) { '.exe' }))
    & $go build -tags ccbox_payment_sandbox -buildvcs=false -o $binary ./cmd/ccbox-license
    $saved = $env:CCBOX_TEST_PAYMENT_SERVER, $env:SHOP_SCREENSHOT, $env:CCBOX_PAYMENT_INTERACTIVE, $env:CAGE_PLAYWRIGHT_MODULE, $env:CAGE_TEST_BROWSER_PATH
    try {
        if (!$env:CAGE_PLAYWRIGHT_MODULE -and !(Test-Path 'ui/node_modules/playwright') -and (Test-Path $runtime)) {
            $env:CAGE_PLAYWRIGHT_MODULE = $runtime
        }
        if ($IsWindows -and !$env:CAGE_TEST_BROWSER_PATH) {
            $chrome = Join-Path $env:ProgramFiles 'Google/Chrome/Application/chrome.exe'
            if (Test-Path $chrome) { $env:CAGE_TEST_BROWSER_PATH = $chrome }
        }
        $env:CCBOX_TEST_PAYMENT_SERVER = $binary
        $env:SHOP_SCREENSHOT = Join-Path $output 'sandbox.png'
        $env:CCBOX_PAYMENT_INTERACTIVE = $(if ($Interactive) { '1' })
        & $go test ./internal/workbench -run '^TestPaymentDesktop$' -v -count=1 -timeout 15m
    } finally {
        $env:CCBOX_TEST_PAYMENT_SERVER, $env:SHOP_SCREENSHOT, $env:CCBOX_PAYMENT_INTERACTIVE, $env:CAGE_PLAYWRIGHT_MODULE, $env:CAGE_TEST_BROWSER_PATH = $saved
    }
}
