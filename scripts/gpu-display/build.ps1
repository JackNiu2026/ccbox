#requires -Version 7.0
# Build into a fresh developer tree. Never modify an installed application.
[CmdletBinding()]
param([string]$MsysDirectory = $env:CAGE_MSYS2_ROOT, [switch]$RuntimeOnly)
. (Join-Path $PSScriptRoot '../windows-common.ps1')
$repo = (Resolve-Path "$PSScriptRoot/../..").Path
if (!$IsWindows) { throw 'Requires Windows x64 with MSYS2 UCRT64' }
if (!$MsysDirectory) { $MsysDirectory = 'C:/msys64' }
$bash = Join-Path $MsysDirectory 'usr/bin/bash.exe'
$bin = Join-Path $MsysDirectory 'ucrt64/bin'
foreach ($tool in @($bash, "$bin/ninja.exe", "$bin/gcc.exe", "$bin/pkg-config.exe")) {
    if (!(Test-Path -LiteralPath $tool -PathType Leaf)) { throw "Missing MSYS2 UCRT64 tool $tool" }
}
$cache = "$repo/_output/windows-deps"
[void](New-Item -ItemType Directory -Force -Path $cache)
$base = Get-Content "$repo/packaging/windows/dependencies.json" -Raw | ConvertFrom-Json
$deps = Get-Content "$PSScriptRoot/dependencies.json" -Raw | ConvertFrom-Json
$stage = "$repo/_output/gpu-build-" + [guid]::NewGuid().ToString('N')
[void](New-Item -ItemType Directory -Path $stage)
$gpu = "$stage/runtime"
$seven = Get-BuildCommand @('7z.exe','7zz','7z')
Copy-Item -LiteralPath "$PSScriptRoot/qemu" -Destination "$stage/sdl" -Recurse
$archive = Get-VerifiedGitArchive $base.qemuSource $cache
$keymap = Get-VerifiedDependency $base.qemuKeycodemap $cache
$virgl = Get-VerifiedGitArchive $deps.virglrendererSource $cache
$yaml = Get-VerifiedDependency $deps.virglrendererPyYAML $cache
$wheels = "$cache/qemu-python-wheels"
foreach ($wheel in $deps.qemuPythonWheels) { [void](Get-VerifiedDependency $wheel $wheels) }
$priorPath, $priorSystem = $env:PATH, $env:MSYSTEM
try {
    $env:MSYSTEM = 'UCRT64'
    $env:CHERE_INVOKING = '1'
    $env:PATH = "$bin;$MsysDirectory/usr/bin;$priorPath"
    $shell = @('--noprofile','--norc',"$PSScriptRoot/runtime.sh")
    $sdl = $deps.msys2SDL2
    $installed = & $bash --noprofile --norc -c '/usr/bin/pacman -Q mingw-w64-ucrt-x86_64-SDL2'
    if ($installed -ne "$($sdl.name) $($sdl.version)") { throw 'The original pinned SDL2 package is required.' }
    Invoke-BuildTool $bash ($shell + @('virglrenderer',$stage,$virgl,"$PSScriptRoot/virglrenderer",$yaml,$archive))
    Invoke-BuildTool $bash ($shell + @('configure',$stage,$archive,$keymap,"$repo/patches/qemu",$wheels))
    Invoke-BuildTool "$bin/ninja.exe" @('-C',"$stage/build",'-j','4','qemu-system-x86_64.exe')
    Invoke-BuildTool $bash ($shell + @('package',$stage,$gpu,[Environment]::SystemDirectory))
} finally {
    $env:PATH, $env:MSYSTEM = $priorPath, $priorSystem
}
Expand-BuildArchive (Get-VerifiedDependency $deps.mesa $cache) "$stage/mesa" $seven
foreach ($name in $deps.mesa.runtime) { Copy-Item -LiteralPath "$stage/mesa/x64/$name" -Destination $gpu }
Expand-BuildArchive (Get-VerifiedDependency $deps.dxc $cache) "$stage/dxc" $seven
$dxil = "$stage/dxc/bin/x64/dxil.dll"
$signature = Get-AuthenticodeSignature -LiteralPath $dxil
if ($signature.Status -ne 'Valid' -or $signature.SignerCertificate.Subject -notmatch 'O=Microsoft Corporation,') {
    throw 'Expected Microsoft signed DXIL'
}
Copy-Item -LiteralPath $dxil,"$stage/dxc/LICENSE-MS.txt" -Destination $gpu
Copy-Item -LiteralPath "$PSScriptRoot/mesa-licenses" -Destination $gpu -Recurse
$license = @('COPYING', 'LICENSE', 'LICENSE.md', 'COPYING.MIT') |
    ForEach-Object { Join-Path "$stage/virglrenderer-source" $_ } |
    Where-Object { Test-Path -LiteralPath $_ -PathType Leaf } | Select-Object -First 1
if (!$license) { throw 'Missing virglrenderer license' }
Copy-Item -LiteralPath $license -Destination "$gpu/virglrenderer-COPYING"
Copy-Item -LiteralPath "$repo/NOTICE","$repo/LICENSE","$PSScriptRoot/dependencies.json" -Destination $gpu
$hashes = [ordered]@{}
foreach ($item in (Get-ChildItem $gpu -File | Sort-Object Name)) {
    if ($item.Extension -in @('.dll','.exe')) { $hashes[$item.Name] = (Get-FileHash $item.FullName).Hash }
}
foreach ($required in @('SDL2.dll','opengl32.dll','libgallium_wgl.dll','libEGL.dll','libGLESv2.dll','dxil.dll','qemu-system-x86_64.exe')) {
    if (!$hashes.Contains($required)) { throw "Missing $required" }
}
$hashes | ConvertTo-Json | Set-Content "$gpu/display.json" -Encoding utf8NoBOM
if ($RuntimeOnly) {
    $features = & "$gpu/qemu-system-x86_64.exe" -display help
    $devices = & "$gpu/qemu-system-x86_64.exe" -device help
    if (!($features -match 'sdl')) { throw 'Missing SDL' }
    if (!($devices -match 'virtio-gpu-gl-pci')) { throw 'Missing VirGL' }
    if ($env:GITHUB_OUTPUT) { "runtime=$gpu" >> $env:GITHUB_OUTPUT }
    if ($env:GITHUB_ENV) {
        "CCBOX_GPU_RUNTIME=$gpu" >> $env:GITHUB_ENV
        "CCBOX_GPU_MANIFEST_SHA256=$((Get-FileHash "$gpu/display.json").Hash)" >> $env:GITHUB_ENV
    }
    Write-Host "Verified CCBox GPU runtime: $gpu"
    return
}
$oldRoot, $oldHash = $env:CCBOX_GPU_RUNTIME, $env:CCBOX_GPU_MANIFEST_SHA256
try {
    $env:CCBOX_GPU_RUNTIME = $gpu
    $env:CCBOX_GPU_MANIFEST_SHA256 = (Get-FileHash "$gpu/display.json").Hash
    & "$repo/scripts/build-windows.ps1" -OutputDirectory "$stage/app" -DependencyCache $cache
} finally {
    $env:CCBOX_GPU_RUNTIME, $env:CCBOX_GPU_MANIFEST_SHA256 = $oldRoot, $oldHash
}
Write-Host "CCBox graphics development build: $stage/app"
