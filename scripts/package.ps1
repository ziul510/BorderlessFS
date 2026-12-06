# Package the executable and record SHA-256 for the ZIP
[CmdletBinding()]
param([string]$Tag = 'manual')

$ErrorActionPreference = 'Stop'
if ($Tag -cnotmatch '^[A-Za-z0-9][A-Za-z0-9._-]*$') {
    throw 'The tag contains unsupported filename characters.'
}
Set-Location (Join-Path $PSScriptRoot '..')
$repo = $PWD.Path
$release = New-Item -ItemType Directory -Path 'dist/release' -Force
$exeName = "BorderlessFS-$Tag.exe"
$exePath = Join-Path $release.FullName $exeName
$zipName = "BorderlessFS-$Tag-x64.zip"
$zipPath = Join-Path $release.FullName $zipName
$partial = "$zipPath.partial"

$names = 'BorderlessFS.exe', 'LICENSE', 'THIRD_PARTY_NOTICES'
$files = (Join-Path $repo 'build/BorderlessFS.exe'), (Join-Path $repo $names[1]), (Join-Path $repo $names[2])
if (-not (Test-Path -LiteralPath $files[0] -PathType Leaf)) {
    throw 'BorderlessFS.exe is missing. Run scripts/build.ps1 first.'
}

$stream = [IO.File]::Create($partial)
try {
    $archive = [IO.Compression.ZipArchive]::new($stream, [IO.Compression.ZipArchiveMode]::Create)
    try {
        for ($i = 0; $i -lt $names.Count; $i++) {
            [void][IO.Compression.ZipFileExtensions]::CreateEntryFromFile($archive, $files[$i], $names[$i])
        }
    } finally { $archive.Dispose() }
} finally { $stream.Dispose() }

Move-Item -LiteralPath $partial -Destination $zipPath -Force
Copy-Item -LiteralPath $files[0] -Destination $exePath -Force
$hash = (Get-FileHash -Algorithm SHA256 -LiteralPath $zipPath).Hash.ToLowerInvariant()
[IO.File]::WriteAllText("$zipPath.sha256", "$hash  $zipName" + [char]10, [Text.UTF8Encoding]::new($false))
Get-Item -LiteralPath $exePath, $zipPath, "$zipPath.sha256"
