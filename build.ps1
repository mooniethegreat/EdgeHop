# Requires Go 1.26 and Inno Setup 6 on Windows x64.
# Use -WorkDir for a standalone build, or an untracked local storage manifest.
param([string]$WorkDir, [string]$InnoCompiler, [string]$CacheDir)
$ErrorActionPreference='Stop'
$localManifest=Join-Path $PSScriptRoot 'storage.json'
if ($WorkDir) {
    $dir=$ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($WorkDir)
    $build=Join-Path $dir 'build'
    $scratch=if ($CacheDir) { [IO.Path]::GetFullPath($CacheDir) } else { Join-Path $dir 'scratch' }
    $dest=Join-Path $dir 'Installers'
} elseif (Test-Path -LiteralPath $localManifest) {
    $cfg=Get-Content -LiteralPath $localManifest -Raw | ConvertFrom-Json
    $build=$cfg.build
    $scratch=$cfg.scratch
    $dest=Join-Path $cfg.stage 'Installers'
    if ((Get-PSDrive ([IO.Path]::GetPathRoot($build).Substring(0,1))).Free -lt $cfg.reserveBytes + $cfg.incrementalBudgetMiB*1MB) {throw 'Insufficient free space on the configured build volume.'}
    if ([IO.DriveInfo]::new([IO.Path]::GetPathRoot($build)).VolumeLabel -ne $cfg.volumeLabel) {throw 'Unexpected work volume.'}
} else {
    throw 'Pass -WorkDir with an absolute path to a dedicated build directory.'
}
$env:GOWORK='off'
$env:GOENV='off'
$env:CGO_ENABLED='0'
$env:GOTOOLCHAIN='local'
$env:GOOS='windows'
$env:GOARCH='amd64'
$env:GOPATH="$scratch\gopath"
$env:GOCACHE="$scratch\gocache"
$env:GOMODCACHE="$scratch\gomod"
$env:TEMP=$scratch
$env:TMP=$scratch
if (Test-Path -LiteralPath "$scratch\go\bin\go.exe") {
    $env:GOROOT="$scratch\go"
    $env:Path="$env:GOROOT\bin;$env:Path"
}
$rc="$scratch\apple-codesign-0.29.0-x86_64-pc-windows-msvc\rcodesign.exe"
$iscc="$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe"
if (!(Test-Path -LiteralPath $iscc)) {$iscc=Join-Path ([Environment]::GetFolderPath('ProgramFilesX86')) 'Inno Setup 6\ISCC.exe'}
if ($InnoCompiler) { $iscc=$InnoCompiler }
if (!(Test-Path -LiteralPath $iscc)) { throw 'Install Inno Setup 6 or specify -InnoCompiler.' }
function Invoke-CheckedBuildStep {
    param([string]$Tool)
    & $Tool @args
    if ($LASTEXITCODE -ne 0) {throw "$Tool failed ($LASTEXITCODE)"}
}
New-Item -ItemType Directory -Force -Path $build,$scratch,$dest | Out-Null
Push-Location -LiteralPath $PSScriptRoot
try {
    if (!(Test-Path -LiteralPath $rc)) {
        $url='https://github.com/indygreg/apple-platform-rs/releases/download/apple-codesign/0.29.0/apple-codesign-0.29.0-x86_64-pc-windows-msvc.zip'
        Invoke-CheckedBuildStep curl.exe -fsSL -o "$scratch\rc.zip" $url
        if ((Get-FileHash -LiteralPath "$scratch\rc.zip").Hash -ne '54bb500e2da7a8de02fcae0f331d1cac6e6d7173b4281042ff9c528ba3159aaa') {throw 'rcodesign checksum failed'}
        Invoke-CheckedBuildStep tar.exe -xf "$scratch\rc.zip" -C $scratch
    }
    Invoke-CheckedBuildStep go install github.com/akavel/rsrc@v0.10.2
    Invoke-CheckedBuildStep go mod download
    Invoke-CheckedBuildStep go mod verify
    Invoke-CheckedBuildStep go vet ./...
    Invoke-CheckedBuildStep go test -count=1 ./...
    $env:GOOS='darwin'
    foreach ($arch in 'arm64','amd64') {
        $env:GOARCH=$arch
        Invoke-CheckedBuildStep go vet ./cmd/mac
        Invoke-CheckedBuildStep go build -buildvcs=false -trimpath '-ldflags=-s -w' -o "$build\edgehop-$arch" ./cmd/mac
    }
    $env:GOOS='windows'
    $env:GOARCH='amd64'
    Invoke-CheckedBuildStep go run ./tools/pack prepare $build $dest
    $contents="$build\EdgeHop.app\Contents"
    Copy-Item -LiteralPath '.\packaging\Info.plist' -Destination "$contents\Info.plist"
    $goRootPath=Invoke-CheckedBuildStep go env GOROOT
    $licenses=foreach ($license in "$goRootPath\LICENSE","$env:GOMODCACHE\github.com\ebitengine\purego@v0.11.3\LICENSE","$env:GOMODCACHE\golang.org\x\sys@v0.51.0\LICENSE") {
        Split-Path -Leaf (Split-Path -Parent $license)
        [IO.File]::ReadAllText($license)
    }
    [IO.File]::WriteAllLines("$build\THIRD-PARTY.txt",[string[]]$licenses)
    Copy-Item -LiteralPath "$build\THIRD-PARTY.txt" -Destination "$contents\Resources\THIRD-PARTY.txt"
    Copy-Item -LiteralPath '.\LICENSE' -Destination "$build\LICENSE.txt"
    Copy-Item -LiteralPath '.\LICENSE' -Destination "$contents\Resources\LICENSE.txt"
    Invoke-CheckedBuildStep $rc sign "$build\EdgeHop.app"

    # Go requires resources next to the package.
    $win="$build\controller"
    New-Item -ItemType Directory -Force -Path $win | Out-Null
    foreach ($name in 'app_windows.go','handoff_windows.go','paint_windows.go','receive_windows.go','ui_windows_test.go','native_windows_test.go') {
        Copy-Item -LiteralPath ".\cmd\windows\$name" -Destination "$win\$name"
    }
    # Stage only the Go packages linked into the controller. A local Go
    # module replacement can otherwise leave an absolute path in build info.
    foreach ($package in 'link','input') {
        $target=Join-Path $win "internal\$package"
        New-Item -ItemType Directory -Force -Path $target | Out-Null
        foreach ($file in Get-ChildItem -LiteralPath ".\internal\$package" -Filter '*.go' -File) {
            Copy-Item -LiteralPath $file.FullName -Destination (Join-Path $target $file.Name)
        }
    }
    Copy-Item -LiteralPath '.\go.mod' -Destination "$win\go.mod"
    Copy-Item -LiteralPath '.\go.sum' -Destination "$win\go.sum"
    Invoke-CheckedBuildStep "$env:GOPATH\bin\rsrc.exe" -arch amd64 -manifest .\packaging\windows.manifest -ico "$build\EdgeHop.ico" -o "$win\resources_windows_amd64.syso"
    Invoke-CheckedBuildStep go -C $win test -count=1 .
    Invoke-CheckedBuildStep go -C $win build -trimpath '-ldflags=-s -w -H=windowsgui' -o "$build\EdgeHop.exe" .
    $metadata=Invoke-CheckedBuildStep go version -m "$build\EdgeHop.exe"
    if (($metadata | Select-Object -Skip 1) -match '([A-Za-z]:[\\/]|/Users/|/home/)') { throw 'Local path in executable metadata.' }
    Invoke-CheckedBuildStep go run ./tools/pack zip $build $dest
    Invoke-CheckedBuildStep $iscc /Q "/DBuild=$build" "/DDest=$dest" .\packaging\setup.iss
    $hashes=foreach ($name in 'EdgeHop-Windows-Setup.exe','EdgeHop-Mac.zip') {
        $hash=(Get-FileHash -LiteralPath "$dest\$name" -Algorithm SHA256).Hash.ToLowerInvariant()
        "$hash  $name"
    }
    [IO.File]::WriteAllLines("$dest\SHA256SUMS.txt",[string[]]$hashes)
    $hashes
} finally {
    Pop-Location
}
