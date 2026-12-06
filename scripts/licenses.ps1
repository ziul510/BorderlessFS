# Audit shipped Go dependencies and update notices on eligible Dependabot branches
[CmdletBinding()]
param(
    [ValidateSet('Refresh', 'Verify', 'Audit', 'Publish', 'Target')]
    [string]$Mode = 'Verify',
    [string]$Revision,
    [int]$PullRequest,
    [string]$ResultDir
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$repo = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$tracked = @('THIRD_PARTY_NOTICES', 'third_party/licenses.csv')
$assetFile = 'third_party/feathericon.LICENSE'
$utf8 = [Text.UTF8Encoding]::new($false)

# Return one consistent representation for local and hosted scans
function Read-Notice([string]$Path) {
    [IO.File]::ReadAllText($Path).Replace(([string][char]13 + [char]10), [string][char]10).TrimEnd()
}

# Scan modules from trusted app files and manifests only
function Get-Inventory([string]$Ref) {
    $stagePath = Join-Path ([IO.Path]::GetTempPath()) ('borderlessfs-audit-' + [guid]::NewGuid().ToString('N'))
    [void][IO.Directory]::CreateDirectory($stagePath)
    $stage = Get-Item -LiteralPath $stagePath
    Push-Location $stage.FullName
    try {
        foreach ($file in @('appinfo.toml', 'LICENSE', 'THIRD_PARTY_NOTICES', 'assets')) {
            Copy-Item -LiteralPath (Join-Path $repo $file) -Destination . -Recurse
        }
        Get-ChildItem -LiteralPath $repo -Filter '*.go' -File |
            Where-Object { $_.Name -notlike '*_test.go' } | Copy-Item -Destination .

        foreach ($file in @('go.mod', 'go.sum')) {
            $path = Join-Path $stage.FullName $file
            if ($Ref) {
                $lines = git -C $repo show "${Ref}:$file"
                [IO.File]::WriteAllLines($path, [string[]]$lines, $utf8)
            } else {
                Copy-Item -LiteralPath (Join-Path $repo $file) -Destination $path
            }
        }
        $manifest = go mod edit -json | ConvertFrom-Json
        if ($manifest.Replace -or $manifest.Toolchain -or $manifest.Module.Path -ne 'github.com/ziul510/BorderlessFS') {
            throw 'Go replacements, toolchain overrides, and module renames require manual review.'
        }
        $refs = @(go list -deps -mod=readonly -f '{{if .Module}}{{if not .Module.Main}}{{.Module.Path}}@{{.Module.Version}}{{end}}{{end}}' . |
            Where-Object { $_ } | Sort-Object -CaseSensitive -Unique)
        $goRoot = go env GOROOT
        $noticePattern = '^(?:licen[cs]e|unlicen[cs]e|copying|notice|patents|third.party.notices)(?:$|[._-])'
        $primary = '^(?:licen[cs]e|unlicen[cs]e|copying)(?:$|[._-])'
        $result = foreach ($refName in $refs) {
            $dependency = go mod download -json $refName | ConvertFrom-Json
            if (-not $dependency.Dir -or $dependency.Error) { throw "Missing module: $refName" }
            $files = @(Get-ChildItem -LiteralPath $dependency.Dir -File | Where-Object Name -Match $noticePattern | Sort-Object Name)
            $main = @($files | Where-Object Name -Match $primary)
            if ($main.Count -eq 0) { throw "Missing license: $refName" }
            $report = Join-Path $stage.FullName 'classification.json'
            $null = & identify_license -json $report @($main.FullName)
            $licenses = @(Get-Content -Raw -LiteralPath $report | ConvertFrom-Json | ForEach-Object {
                $ids = @($_.Classifications | Where-Object { $_.Name -ne 'Copyright' -and $_.Confidence -ge 0.90 } |
                    Select-Object -ExpandProperty Name -Unique)
                if ($ids.Count -lt 1) { throw "Ambiguous license: $refName" }
                $ids
            } | Sort-Object -Unique)
            if ($licenses.Count -eq 0 -or ($licenses | Where-Object { $_ -notmatch '^(?:MIT|BSD-[23]-Clause|Apache-2\.0|ISC|0BSD|Unlicense|Zlib|OFL-1\.1)$' })) {
                throw "License requires manual review: $refName"
            }
            $notices = @(foreach ($file in $files) { "$($file.Name)$([char]10)$(Read-Notice $file.FullName)" })
            if ($dependency.Path -eq 'github.com/go-gui-org/go-gui') {
                $font = Join-Path $dependency.Dir 'gui/assets/feathericon.ttf'
                $expected = (Get-Content -LiteralPath (Join-Path $repo 'third_party/feathericon.sha256')).Trim()
                if ((Get-FileHash -LiteralPath $font).Hash -ne $expected) {
                    throw 'The embedded icon font changed. Verify its license and hash.'
                }
                $notices += "Feathericon font (MIT)$([char]10)$(Read-Notice (Join-Path $repo $assetFile))"
                $notices += "SVG Spinners (MIT)$([char]10)$(Read-Notice (Join-Path $dependency.Dir 'gui/assets/svg-spinners/LICENSE'))"
            }
            $notice = ($notices -join ([string][char]10 + [char]10))
            # ComputeHash + manual hex instead of .NET Core-only HashData/ToHexString
            $sha = [Security.Cryptography.SHA256]::Create()
            try { $noticeBytes = $sha.ComputeHash($utf8.GetBytes($notice)) } finally { $sha.Dispose() }
            $noticeHash = (($noticeBytes | ForEach-Object { $_.ToString('x2') }) -join '')
            [PSCustomObject]@{
                Dependency = $dependency.Path; Version = $dependency.Version; License = ($licenses -join ' AND ')
                NoticeSHA256 = $noticeHash
                Notice = $notice
            }
        }
        return [PSCustomObject]@{ Dependencies = @($result); Runtime = (Read-Notice (Join-Path $goRoot 'LICENSE')) }
    } finally {
        Pop-Location
        $resolved = (Resolve-Path -LiteralPath $stage.FullName).Path
        $tempRoot = ([IO.Path]::GetTempPath()).TrimEnd([IO.Path]::DirectorySeparatorChar, [IO.Path]::AltDirectorySeparatorChar) + [IO.Path]::DirectorySeparatorChar
        if ($resolved.StartsWith($tempRoot, [StringComparison]::OrdinalIgnoreCase) -and $resolved -eq $stage.FullName) {
            Remove-Item -LiteralPath $resolved -Recurse -Force
        }
    }
}

# Render both generated files without relying on platform line endings
function Get-Snapshot($Inventory) {
    $notice = @('BorderlessFS third-party notices', '', 'Go standard library and runtime', $Inventory.Runtime)
    foreach ($dependency in $Inventory.Dependencies) {
        $notice += @('', "=== $($dependency.Dependency) $($dependency.Version) [$($dependency.License)] ===", $dependency.Notice)
    }
    $lines = @($Inventory.Dependencies | Select-Object Dependency,Version,License,NoticeSHA256 | ConvertTo-Csv -UseQuotes Never)
    @{
        'THIRD_PARTY_NOTICES' = ($notice -join [char]10) + [char]10
        'third_party/licenses.csv' = ($lines -join [char]10) + [char]10
    }
}

# List license and notice changes in the pull request summary
function Compare-Inventory($Before, $After) {
    $old = @{}
    foreach ($dep in $Before.Dependencies) { $old[$dep.Dependency] = $dep }
    foreach ($dep in $After.Dependencies) {
        $prior = $old[$dep.Dependency]
        if (-not $prior) {
            "- Added $($dep.Dependency) $($dep.Version) ($($dep.License))."
        } elseif ($prior.License -ne $dep.License -or $prior.NoticeSHA256 -ne $dep.NoticeSHA256) {
            "- License or notices changed for $($dep.Dependency) $($dep.Version) ($($dep.License))."
        }
        $old.Remove($dep.Dependency)
    }
    foreach ($name in ($old.Keys | Sort-Object)) { "- Removed $name." }
}

# Use the GitHub workflow token only in the two API modes that require it
function GitHub([string]$Endpoint, [string]$Method = 'GET', $Value = $null) {
    $params = @{
        Uri = "https://api.github.com/$Endpoint"; Method = $Method
        Headers = @{ Authorization = "Bearer $env:GH_TOKEN"; Accept = 'application/vnd.github+json' }
    }
    if ($null -ne $Value) {
        $params.Body = $Value | ConvertTo-Json -Depth 12 -Compress
        $params.ContentType = 'application/json'
    }
    Invoke-RestMethod @params
}

# Recheck Dependabot identity and branch ownership before using write permissions
function Get-EligiblePR {
    if ($PullRequest -lt 1) { throw 'An open Dependabot PR number is required.' }
    $pr = GitHub "repos/$env:GITHUB_REPOSITORY/pulls/$PullRequest"
    if ($pr.state -ne 'open' -or $pr.user.login -ne 'dependabot[bot]' -or $pr.base.ref -ne 'main' -or
        $pr.head.repo.full_name -ne $env:GITHUB_REPOSITORY -or $pr.head.ref -notlike 'dependabot/*') {
        throw 'Select an open Dependabot pull request from this repository targeting main.'
    }
    $pr
}

# Keep one current audit comment on the pull request
function Publish-Comment([string]$Body) {
    $marker = '<!-- borderlessfs-dependency-licenses -->'
    $link = "$env:GITHUB_SERVER_URL/$env:GITHUB_REPOSITORY/actions/runs/$env:GITHUB_RUN_ID"
    $text = "$marker\n$Body\n\n[License check]($link)".Replace('\n', [string][char]10)
    $endpoint = "repos/$env:GITHUB_REPOSITORY/issues"
    $existing = $null
    for ($page = 1; -not $existing; $page++) {
        $comments = @(GitHub "$endpoint/$PullRequest/comments?per_page=100&page=$page")
        $existing = $comments | Where-Object { $_.user.login -eq 'github-actions[bot]' -and $_.body.StartsWith($marker) } |
            Select-Object -First 1
        if ($comments.Count -lt 100) { break }
    }
    if ($existing) {
        $null = GitHub "$endpoint/comments/$($existing.id)" PATCH @{body=$text}
    } else {
        $null = GitHub "$endpoint/$PullRequest/comments" POST @{body=$text}
    }
}

# Commit only generated notice files and refuse a changed PR head
function Publish-Notices {
    $pr = Get-EligiblePR
    if ($pr.head.sha -ne $Revision) { return }
    if (-not (Test-Path -LiteralPath (Join-Path $ResultDir 'report.txt'))) {
        Publish-Comment 'The license check failed. Review the workflow run before merging.'
        return
    }
    $body = Read-Notice (Join-Path $ResultDir 'report.txt')
    $commentError = $null
    try { Publish-Comment $body } catch { $commentError = $_ }
    $additions = @(foreach ($path in $tracked) {
        $source = Join-Path $ResultDir $path
        if (Test-Path -LiteralPath $source -PathType Leaf) {
            @{path=$path; contents=[Convert]::ToBase64String([IO.File]::ReadAllBytes($source))}
        }
    })
    if ($additions.Count -gt 0) {
        $result = GitHub 'graphql' POST @{
            query = 'mutation($input: CreateCommitOnBranchInput!) { createCommitOnBranch(input: $input) { commit { oid } } }'
            variables = @{input = @{
                branch = @{repositoryNameWithOwner=$env:GITHUB_REPOSITORY; branchName=$pr.head.ref}
                expectedHeadOid = $Revision
                message = @{headline='Refresh dependency license notices [skip dependabot]'}
                fileChanges = @{additions=$additions}
            }}
        }
        if ($result.errors -or -not $result.data.createCommitOnBranch.commit.oid) { throw 'Could not update the Dependabot branch.' }
    }
    if ($commentError) { throw $commentError }
}

if ($Mode -eq 'Target') { (Get-EligiblePR).head.sha; return }
if ($Mode -eq 'Publish') { Publish-Notices; return }

$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
$env:GOWORK = 'off'
$env:GOTOOLCHAIN = 'local'
$env:GOPROXY = 'https://proxy.golang.org'
$env:GOSUMDB = 'sum.golang.org'
$env:GOPRIVATE = ''
$env:GONOPROXY = ''
$env:GONOSUMDB = ''
$env:GOFLAGS = ''
$env:GOENV = 'off'

if ($Mode -eq 'Audit') {
    if ($Revision -cnotmatch '^[a-f0-9]{40,64}$' -or -not $ResultDir) { throw 'Supply a commit SHA and result directory.' }
    $base = git -C $repo merge-base HEAD $Revision
    $before = Get-Inventory $base
    $after = Get-Inventory $Revision
    $snapshot = Get-Snapshot $after
    $changes = @(Compare-Inventory $before $after)
    [void][IO.Directory]::CreateDirectory($ResultDir)
    foreach ($file in $tracked) {
        $existing = git -C $repo ls-tree --name-only $Revision -- $file
        $text = if ($existing) { ((git -C $repo show "${Revision}:$file") -join [char]10) + [char]10 }
        if ($text -cne $snapshot[$file]) {
            $dest = Join-Path $ResultDir $file
            [void][IO.Directory]::CreateDirectory([IO.Path]::GetDirectoryName($dest))
            [IO.File]::WriteAllText($dest, $snapshot[$file], $utf8)
        }
    }
    $report = 'The dependency licenses and notice text are unchanged.'
    if ($changes.Count -gt 0) {
        $report = 'Review these dependency license changes before merging.' + [char]10 + [char]10 + ($changes -join [char]10)
    }
    [IO.File]::WriteAllText((Join-Path $ResultDir 'report.txt'), $report, $utf8)
    return
}

$snapshot = Get-Snapshot (Get-Inventory '')
foreach ($file in $tracked) {
    $dest = Join-Path $repo $file
    if ($Mode -eq 'Refresh') {
        [IO.File]::WriteAllText($dest, $snapshot[$file], $utf8)
    } elseif (-not (Test-Path -LiteralPath $dest) -or (Read-Notice $dest) -cne $snapshot[$file].TrimEnd()) {
        throw "License baseline differs: $file"
    }
}
