# Build the desktop executable with its Windows icon outside the checkout
[CmdletBinding()]
param([string]$OutputDir = (Join-Path ([IO.Path]::GetTempPath()) 'BorderlessFS-build'))

$ErrorActionPreference = 'Stop'
$repo = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$output = [IO.Path]::GetFullPath($OutputDir)
$prefix = $repo.TrimEnd([IO.Path]::DirectorySeparatorChar, [IO.Path]::AltDirectorySeparatorChar) + [IO.Path]::DirectorySeparatorChar
if ($output -eq $repo -or $output.StartsWith($prefix, [StringComparison]::OrdinalIgnoreCase)) {
    throw 'Choose an output directory outside the checkout.'
}
[void][IO.Directory]::CreateDirectory($output)
# CreateTempSubdirectory is .NET Core only; build the path by hand for PS 5.1
$stagePath = Join-Path ([IO.Path]::GetTempPath()) ('borderlessfs-build-' + [guid]::NewGuid().ToString('N'))
[void][IO.Directory]::CreateDirectory($stagePath)
$stage = Get-Item -LiteralPath $stagePath
Push-Location $stage.FullName
try {
    # Copy the app inputs so the generated resource never enters the checkout
    foreach ($name in @('go.mod', 'go.sum', 'appinfo.toml', 'LICENSE', 'THIRD_PARTY_NOTICES', 'assets')) {
        Copy-Item -LiteralPath (Join-Path $repo $name) -Destination . -Recurse
    }
    Get-ChildItem -LiteralPath $repo -Filter '*.go' -File |
        Where-Object { $_.Name -notlike '*_test.go' } | Copy-Item -Destination .
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    $env:CGO_ENABLED = '0'
    $env:GOWORK = 'off'
    $env:GOFLAGS = ''
    go run github.com/akavel/rsrc@v0.10.2 -arch amd64 -ico assets/icon.ico -o rsrc_windows_amd64.syso
    if ($LASTEXITCODE -ne 0) { throw 'Could not build the Windows icon resource.' }
    $exe = Join-Path $output 'BorderlessFS.exe'
    go build -mod=readonly -trimpath -buildvcs=false -ldflags '-H=windowsgui -s -w' -o $exe .
    if ($LASTEXITCODE -ne 0) { throw 'Go build failed.' }
    Get-Item -LiteralPath $exe
} finally {
    Pop-Location
    $resolved = (Resolve-Path -LiteralPath $stage.FullName).Path
    $tempRoot = ([IO.Path]::GetTempPath()).TrimEnd([IO.Path]::DirectorySeparatorChar, [IO.Path]::AltDirectorySeparatorChar) + [IO.Path]::DirectorySeparatorChar
    if ($resolved.StartsWith($tempRoot, [StringComparison]::OrdinalIgnoreCase) -and $resolved -eq $stage.FullName) {
        Remove-Item -LiteralPath $resolved -Recurse -Force
    }
}
