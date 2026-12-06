# Package the executable and record SHA-256 for the ZIP and its contents
[CmdletBinding()]
param(
    [string]$Tag = 'manual',
    [string]$OutputDir = (Join-Path ([IO.Path]::GetTempPath()) 'BorderlessFS-build')
)

$ErrorActionPreference = 'Stop'
if ($Tag -cnotmatch '^[A-Za-z0-9][A-Za-z0-9._-]*$') {
    throw 'The tag contains unsupported filename characters.'
}
$repo = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$output = (Resolve-Path -LiteralPath $OutputDir).Path
$prefix = [IO.Path]::TrimEndingDirectorySeparator($repo) + [IO.Path]::DirectorySeparatorChar
if ($output -eq $repo -or $output.StartsWith($prefix, [StringComparison]::OrdinalIgnoreCase)) {
    throw 'Choose an output directory outside the checkout.'
}

$names = 'BorderlessFS.exe', 'LICENSE', 'THIRD_PARTY_NOTICES'
$files = (Join-Path $output $names[0]), (Join-Path $repo $names[1]), (Join-Path $repo $names[2])
if (-not (Test-Path -LiteralPath $files[0] -PathType Leaf)) {
    throw 'BorderlessFS.exe is missing. Run scripts/build.ps1 first.'
}
$exeName = "BorderlessFS-$Tag.exe"
$exePath = Join-Path $output $exeName
$zipName = "BorderlessFS-$Tag-x64.zip"
$zipPath = Join-Path $output $zipName
$tempZip = Join-Path $output ('.borderlessfs-' + [guid]::NewGuid() + '.tmp')
try {
    Copy-Item -LiteralPath $files[0] -Destination $exePath -Force
    $archive = [IO.Compression.ZipFile]::Open($tempZip, [IO.Compression.ZipArchiveMode]::Create)
    try {
        $checksums = for ($i = 0; $i -lt $names.Count; $i++) {
            [void][IO.Compression.ZipFileExtensions]::CreateEntryFromFile($archive, $files[$i], $names[$i])
            $hash = (Get-FileHash -Algorithm SHA256 -LiteralPath $files[$i]).Hash.ToLowerInvariant()
            "$hash  $($names[$i])"
        }
        $writer = [IO.StreamWriter]::new($archive.CreateEntry('SHA256SUMS.txt').Open(), [Text.UTF8Encoding]::new($false))
        try { $writer.Write(($checksums -join [char]10) + [char]10) } finally { $writer.Dispose() }
    } finally { $archive.Dispose() }

    $hash = (Get-FileHash -Algorithm SHA256 -LiteralPath $tempZip).Hash.ToLowerInvariant()
    Move-Item -LiteralPath $tempZip -Destination $zipPath -Force
    [IO.File]::WriteAllText("$zipPath.sha256", "$hash  $zipName" + [char]10, [Text.UTF8Encoding]::new($false))
    Get-Item -LiteralPath $exePath, $zipPath, "$zipPath.sha256"
} finally {
    if (Test-Path -LiteralPath $tempZip) { Remove-Item -LiteralPath $tempZip }
}
