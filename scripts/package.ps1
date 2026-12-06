# Package the executable and record SHA-256 for the ZIP and its contents
[CmdletBinding()]
param(
    [string]$Tag = 'manual',
    [string]$OutputDir = (Join-Path ([IO.Path]::GetTempPath()) 'BorderlessFS-build')
)

$ErrorActionPreference = 'Stop'
# ZipFile/ZipArchiveMode live in these assemblies on Windows PowerShell 5.1; a no-op on PowerShell 7
try { Add-Type -AssemblyName System.IO.Compression.FileSystem -ErrorAction Stop } catch { }
try { Add-Type -AssemblyName System.IO.Compression -ErrorAction Stop } catch { }
if ($Tag -cnotmatch '^[A-Za-z0-9][A-Za-z0-9._-]*$') {
    throw 'The tag contains unsupported filename characters.'
}
$repo = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$output = (Resolve-Path -LiteralPath $OutputDir).Path
$prefix = $repo.TrimEnd([IO.Path]::DirectorySeparatorChar, [IO.Path]::AltDirectorySeparatorChar) + [IO.Path]::DirectorySeparatorChar
if ($output -eq $repo -or $output.StartsWith($prefix, [StringComparison]::OrdinalIgnoreCase)) {
    throw 'Choose an output directory outside the checkout.'
}

$names = 'BorderlessFS.exe', 'LICENSE', 'THIRD_PARTY_NOTICES'
$files = (Join-Path $output $names[0]), (Join-Path $repo $names[1]), (Join-Path $repo $names[2])
$zipName = "BorderlessFS-$Tag-x64.zip"
$zipPath = Join-Path $output $zipName
$tempZip = Join-Path $output ('.borderlessfs-' + [guid]::NewGuid() + '.tmp')
try {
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
    Get-Item -LiteralPath $zipPath, "$zipPath.sha256"
} finally {
    if (Test-Path -LiteralPath $tempZip) { Remove-Item -LiteralPath $tempZip }
}
