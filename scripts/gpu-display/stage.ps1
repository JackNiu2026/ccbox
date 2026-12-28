#requires -Version 7.0
[CmdletBinding()]
param([Parameter(Mandatory)][string]$Source, [Parameter(Mandatory)][string]$Digest,
      [Parameter(Mandatory)][string]$QemuDirectory)
$ErrorActionPreference = 'Stop'
$target = Join-Path $QemuDirectory 'ccbox-gpu'
if (Test-Path -LiteralPath $target) { throw 'Unexpected existing graphics runtime' }
$manifest = Join-Path $Source 'display.json'
if ($Digest -notmatch '^[a-fA-F0-9]{64}$' -or (Get-FileHash -LiteralPath $manifest).Hash -ne $Digest) {
    throw 'GPU runtime manifest identity mismatch'
}
$hashes = Get-Content -LiteralPath $manifest -Raw | ConvertFrom-Json -AsHashtable
foreach ($required in @('SDL2.dll','opengl32.dll','libgallium_wgl.dll','libEGL.dll','libGLESv2.dll','dxil.dll','qemu-system-x86_64.exe')) {
    if ($required -notin $hashes.Keys) { throw "Incomplete graphics runtime: $required" }
}
[void](New-Item -ItemType Directory -Path $target)
foreach ($file in $hashes.Keys) {
    if ($file -notmatch '^[a-zA-Z0-9+_.-]+\.(exe|dll)$') { throw 'Invalid GPU binary name' }
    $item = Get-Item -LiteralPath (Join-Path $Source $file)
    if ($item.PSIsContainer -or $item.LinkType) { throw "Invalid file: $file" }
    Copy-Item -LiteralPath $item.FullName -Destination $target
    if ((Get-FileHash -LiteralPath (Join-Path $target $file)).Hash -ne $hashes[$file]) {
        throw "GPU runtime checksum mismatch: $file"
    }
}
foreach ($file in @('display.json','build-packages.txt','build-source-packages.txt','LICENSE-MS.txt','virglrenderer-COPYING','NOTICE','LICENSE','dependencies.json')) {
    Copy-Item -LiteralPath (Join-Path $Source $file) -Destination $target
}
Copy-Item -LiteralPath "$PSScriptRoot/mesa-licenses" -Destination $target -Recurse
if ((Get-FileHash "$target/display.json").Hash -ne $Digest) { throw 'GPU manifest changed during staging' }
Write-Host "Verified and staged $($hashes.Count) CCBox GPU binaries alongside headless QEMU."
