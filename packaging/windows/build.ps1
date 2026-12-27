[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [string]$WrapperDir,
    [string]$FfmpegHome = 'C:\ProgramData\chocolatey\lib\ffmpeg-full\tools\ffmpeg',
    [string]$FfmpegSourceArchive = '',
    [string]$Iscc = '',
    [string]$Rsrc = ''
)

$ErrorActionPreference = 'Stop'
$Here = $PSScriptRoot
$Version = & (Join-Path $Here 'release-version.ps1')
$Repo = (Resolve-Path (Join-Path $Here '..\..')).Path
$BuildRoot = Join-Path $Repo '.build\release'
$PortableRoot = Join-Path $BuildRoot 'portable'
$Stage = Join-Path $PortableRoot 'AM Hub'
$OutputDir = Join-Path $Repo 'dist\release'
$Bootstrap = Join-Path $Here 'bootstrap'
$InnerIss = Join-Path $Here 'inner.iss'
$Go = (Get-Command go -ErrorAction Stop).Source
$ZipPath = Join-Path $OutputDir "AM-Hub-Windows-x64-Portable-$Version.zip"
$Installer = Join-Path $OutputDir "AM-Hub-Windows-x64-Offline-Setup-$Version.exe"

if (-not $Iscc) {
    $Iscc = @(
        'C:\Program Files (x86)\Inno Setup 6\ISCC.exe',
        'C:\Program Files\Inno Setup 6\ISCC.exe',
        "$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe"
    ) | Where-Object { Test-Path -LiteralPath $_ -PathType Leaf } | Select-Object -First 1
}
if (-not $Rsrc) {
    $Rsrc = (Get-Command rsrc.exe -ErrorAction SilentlyContinue | Select-Object -First 1).Source
}
if (-not $FfmpegSourceArchive) {
    $FfmpegSourceArchive = Join-Path $BuildRoot 'ffmpeg-7.1.tar.xz'
}

foreach ($required in @(
    $Iscc, $Rsrc, $Go,
    (Join-Path $Repo 'go.mod'),
    (Join-Path $Repo 'icon_windows.go'),
    (Join-Path $Repo 'amdl\go.mod'),
    (Join-Path $WrapperDir 'guest-init.sh'),
    (Join-Path $WrapperDir 'qemu\lite-initramfs.cpio.gz'),
    (Join-Path $WrapperDir 'qemu\bin\qemu-system-x86_64.exe'),
    (Join-Path $FfmpegHome 'bin\ffmpeg.exe'),
    (Join-Path $FfmpegHome 'bin\ffprobe.exe'),
    $FfmpegSourceArchive,
    $InnerIss,
    (Join-Path $Bootstrap 'main.go'),
    (Join-Path $Bootstrap 'go.mod'),
    (Join-Path $Bootstrap 'amhub.manifest'),
    (Join-Path $Bootstrap 'AMHub.ico'),
    (Join-Path $Here 'assets\AMHub.ico'),
    (Join-Path $Here 'assets\ChineseSimplified.isl')
)) {
    if (-not $required -or -not (Test-Path -LiteralPath $required -PathType Leaf)) {
        throw "Required build input is missing: $required"
    }
}

if (Test-Path -LiteralPath $Stage) {
    $resolvedStage = (Resolve-Path -LiteralPath $Stage).Path
    if ($resolvedStage -ne $Stage -or -not $resolvedStage.StartsWith($BuildRoot + '\', [StringComparison]::OrdinalIgnoreCase)) {
        throw "Refusing to remove unexpected staging path: $resolvedStage"
    }
    Remove-Item -LiteralPath $resolvedStage -Recurse -Force
}
New-Item -ItemType Directory -Path $Stage -Force | Out-Null
New-Item -ItemType Directory -Path $OutputDir -Force | Out-Null
New-Item -ItemType Directory -Path (Join-Path $BuildRoot 'source') -Force | Out-Null

# 1. Build the AM Hub desktop client from the checked-out source.
$builtApp = Join-Path $BuildRoot 'source\AM Hub.exe'
if (Test-Path -LiteralPath $builtApp) { Remove-Item -LiteralPath $builtApp -Force }
Push-Location $Repo
try {
    & $Go build -buildvcs=false -mod=readonly -trimpath -ldflags '-s -w -H=windowsgui' -o $builtApp .
    if ($LASTEXITCODE -ne 0) { throw "AM Hub build failed with exit code $LASTEXITCODE" }
    & $Go run icon_windows.go $builtApp
    if ($LASTEXITCODE -ne 0) { throw "AM Hub icon writer failed with exit code $LASTEXITCODE" }
} finally {
    Pop-Location
}
Copy-Item -LiteralPath $builtApp -Destination (Join-Path $Stage 'AM Hub.exe') -Force

# 2. Build the companion AMDL engine (including its live streaming protocol).
$builtAmdl = Join-Path $BuildRoot 'source\amdl.exe'
if (Test-Path -LiteralPath $builtAmdl) { Remove-Item -LiteralPath $builtAmdl -Force }
Push-Location (Join-Path $Repo 'amdl')
try {
    & $Go build -buildvcs=false -mod=readonly -trimpath -ldflags '-s -w -X amdl/internal/version.Commit=792a435-live2' -o $builtAmdl .
    if ($LASTEXITCODE -ne 0) { throw "AMDL build failed with exit code $LASTEXITCODE" }
} finally {
    Pop-Location
}

# 3. Assemble the offline runtime payload.
foreach ($name in @('README.md', 'README.zh-CN.md', 'THIRD-PARTY.txt')) {
    Copy-Item -LiteralPath (Join-Path $Repo $name) -Destination (Join-Path $Stage $name) -Force
}
New-Item -ItemType Directory -Path (Join-Path $Stage 'docs\images') -Force | Out-Null
Get-ChildItem -LiteralPath (Join-Path $Repo 'docs\images') -File | ForEach-Object {
    Copy-Item -LiteralPath $_.FullName -Destination (Join-Path $Stage 'docs\images') -Force
}
$StageTools = Join-Path $Stage 'tools'
New-Item -ItemType Directory -Path $StageTools -Force | Out-Null
Copy-Item -LiteralPath $builtAmdl -Destination (Join-Path $StageTools 'amdl.exe') -Force
Copy-Item -LiteralPath $WrapperDir -Destination (Join-Path $StageTools 'wrapper-lite') -Recurse -Force
foreach ($tool in @('ffmpeg.exe', 'ffprobe.exe')) {
    Copy-Item -LiteralPath (Join-Path $FfmpegHome "bin\$tool") -Destination (Join-Path $StageTools $tool) -Force
}
$Licenses = Join-Path $Stage 'licenses\ffmpeg'
New-Item -ItemType Directory -Path $Licenses -Force | Out-Null
Copy-Item -LiteralPath (Join-Path $FfmpegHome 'LICENSE') -Destination (Join-Path $Licenses 'LICENSE') -Force
Copy-Item -LiteralPath (Join-Path $FfmpegHome 'README.txt') -Destination (Join-Path $Licenses 'README.txt') -Force
Copy-Item -LiteralPath $FfmpegSourceArchive -Destination (Join-Path $Licenses 'ffmpeg-7.1.tar.xz') -Force
Copy-Item -LiteralPath (Join-Path $Here 'PACKAGING-NOTES.txt') -Destination (Join-Path $Licenses 'PACKAGING-NOTES.txt') -Force
$installText = [IO.File]::ReadAllText((Join-Path $Here 'INSTALL.txt')).Replace('@VERSION@', $Version)
[IO.File]::WriteAllText((Join-Path $Stage 'INSTALL.txt'), $installText)

$mustExist = @(
    'AM Hub.exe', 'INSTALL.txt', 'README.md', 'README.zh-CN.md', 'THIRD-PARTY.txt',
    'tools\amdl.exe', 'tools\ffmpeg.exe', 'tools\ffprobe.exe',
    'tools\wrapper-lite\qemu\bin\qemu-system-x86_64.exe',
    'tools\wrapper-lite\qemu\lite-initramfs.cpio.gz',
    'tools\wrapper-lite\qemu\vmlinuz-lite-qemu',
    'tools\wrapper-lite\qemu\data.img',
    'licenses\ffmpeg\LICENSE', 'licenses\ffmpeg\README.txt', 'licenses\ffmpeg\ffmpeg-7.1.tar.xz'
)
foreach ($relative in $mustExist) {
    if (-not (Test-Path -LiteralPath (Join-Path $Stage $relative) -PathType Leaf)) {
        throw "Staged runtime is incomplete: $relative"
    }
}

# 4. Portable archive.
if (Test-Path -LiteralPath $ZipPath) { Remove-Item -LiteralPath $ZipPath -Force }
$sevenZip = (Get-Command 7z -ErrorAction Stop).Source
Push-Location $PortableRoot
try {
    & $sevenZip a -tzip -mx=5 $ZipPath 'AM Hub' | Out-Host
    if ($LASTEXITCODE -ne 0) { throw "7z failed with exit code $LASTEXITCODE" }
} finally {
    Pop-Location
}

# 5. Compile the administrator-level Inno Setup wizard.
& $Iscc /Qp "/DMyVersion=$Version" $InnerIss
if ($LASTEXITCODE -ne 0) { throw "Inno Setup compilation failed with exit code $LASTEXITCODE" }
$innerBuilt = Join-Path $BuildRoot 'bootstrap-assets\AMHub-Inno-Inner.exe'
if (-not (Test-Path -LiteralPath $innerBuilt -PathType Leaf)) { throw 'Inner AM Hub installer was not produced.' }
if ((Get-Item -LiteralPath $innerBuilt).VersionInfo.ProductVersion.Trim() -ne $Version) {
    throw "Inno Setup did not embed version $Version"
}
$bootstrapAssets = Join-Path $Bootstrap 'assets'
New-Item -ItemType Directory -Path $bootstrapAssets -Force | Out-Null
Copy-Item -LiteralPath $innerBuilt -Destination (Join-Path $bootstrapAssets 'AMHub-Inno-Inner.exe') -Force

# 6. Generate resources and build the single-file, requireAdministrator outer EXE.
$manifest = Join-Path $BuildRoot 'amhub.manifest'
$xml = [IO.File]::ReadAllText((Join-Path $Bootstrap 'amhub.manifest')).Replace('@VERSION@', $Version)
[IO.File]::WriteAllText($manifest, $xml)
$syso = Join-Path $Bootstrap 'resource_windows_amd64.syso'
if (Test-Path -LiteralPath $syso) { Remove-Item -LiteralPath $syso -Force }
Push-Location $Bootstrap
try {
    & $Rsrc -arch amd64 -manifest $manifest -ico 'AMHub.ico' -o $syso
    if ($LASTEXITCODE -ne 0) { throw "Go resource generator failed with exit code $LASTEXITCODE" }
    & $Go build -buildvcs=false -mod=readonly -trimpath -ldflags '-s -w -H=windowsgui' -o $Installer .
    if ($LASTEXITCODE -ne 0) { throw "Go bootstrap compilation failed with exit code $LASTEXITCODE" }
} finally {
    Pop-Location
}

$artifacts = @($Installer, $ZipPath)
$hashLines = foreach ($artifact in $artifacts) {
    if (-not (Test-Path -LiteralPath $artifact -PathType Leaf)) { throw "Expected package output is missing: $artifact" }
    $hash = (Get-FileHash -LiteralPath $artifact -Algorithm SHA256).Hash.ToLowerInvariant()
    "$hash  $(Split-Path -Leaf $artifact)"
}
$sums = Join-Path $OutputDir 'SHA256SUMS.txt'
[System.IO.File]::WriteAllLines($sums, [string[]]$hashLines, [System.Text.UTF8Encoding]::new($false))
Copy-Item -LiteralPath (Join-Path $Stage 'INSTALL.txt') -Destination (Join-Path $OutputDir 'INSTALL.txt') -Force

Write-Host "AM Hub client SHA-256: $((Get-FileHash -LiteralPath $builtApp -Algorithm SHA256).Hash.ToLowerInvariant())"
Write-Host "AMDL SHA-256: $((Get-FileHash -LiteralPath $builtAmdl -Algorithm SHA256).Hash.ToLowerInvariant())"
Write-Host "Staged files: $((Get-ChildItem -LiteralPath $Stage -Recurse -File -Force).Count)"
$hashLines | ForEach-Object { Write-Host $_ }
