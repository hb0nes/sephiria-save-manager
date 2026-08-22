<#
.SYNOPSIS
  Builds the Wails app and publishes it as a GitHub release.

.DESCRIPTION
  Refuses to publish from a dirty tree or an unpushed commit, so a release
  always corresponds to something on the remote. Builds fresh rather than
  trusting whatever happens to be in build/bin.

.EXAMPLE
  .\scripts\release.ps1 -Version v1.0.0
  .\scripts\release.ps1 -Version v1.1.0 -Notes "Adds the inventory tab."
  .\scripts\release.ps1 -Version v1.1.0 -DryRun
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [ValidatePattern('^v\d+\.\d+\.\d+')]
    [string]$Version,

    [string]$Notes = '',

    [switch]$Draft,

    [switch]$DryRun
)

$ErrorActionPreference = 'Stop'
$repoRoot = Split-Path -Parent $PSScriptRoot
$exeName = 'SephiriaSaveManager-wails.exe'
$exePath = Join-Path $repoRoot "wailsapp\build\bin\$exeName"

function Find-Gh {
    $c = Get-Command gh -ErrorAction SilentlyContinue
    if ($c) { return $c.Source }
    $fallback = 'C:\Program Files\GitHub CLI\gh.exe'
    if (Test-Path $fallback) { return $fallback }
    throw "gh not found. Install with: winget install --id GitHub.cli"
}

$gh = Find-Gh

# Probe a native command without ErrorActionPreference=Stop turning its
# stderr into a terminating error; only the exit code is of interest.
function Test-Exit {
    param([scriptblock]$Command)
    $prev = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    try {
        & $Command *>$null
        return $LASTEXITCODE -eq 0
    } finally {
        $ErrorActionPreference = $prev
    }
}

# Auth is a browser flow, so it cannot be scripted; fail early and clearly.
if (-not (Test-Exit { & $gh auth status })) {
    throw "Not logged in to GitHub. Run: gh auth login"
}

Push-Location $repoRoot
try {
    if (git status --porcelain) {
        throw "Working tree is dirty. Commit or stash before releasing."
    }

    $sha = (git rev-parse HEAD).Trim()
    $branch = (git rev-parse --abbrev-ref HEAD).Trim()
    git fetch --quiet origin 2>$null

    # A release tag must point at a commit that exists on the remote,
    # otherwise the tag on GitHub refers to something nobody can fetch.
    $onRemote = git branch -r --contains $sha 2>$null
    if (-not $onRemote) {
        throw "HEAD ($($sha.Substring(0,7))) is not on any remote branch. Push $branch first."
    }

    if (Test-Exit { & $gh release view $Version }) {
        throw "Release $Version already exists. Pick another version or delete it first."
    }

    Write-Host "Building $Version from $($sha.Substring(0,7))..." -ForegroundColor Cyan
    $env:PATH = "C:\msys64\ucrt64\bin;$env:PATH"
    $env:CGO_ENABLED = '1'

    Push-Location (Join-Path $repoRoot 'wailsapp')
    try {
        wails build
        if ($LASTEXITCODE -ne 0) { throw "wails build failed" }
    } finally { Pop-Location }

    if (-not (Test-Path $exePath)) { throw "Build produced no exe at $exePath" }
    $size = [math]::Round((Get-Item $exePath).Length / 1MB, 1)
    Write-Host "Built $exeName ($size MB)" -ForegroundColor Green

    if (-not $Notes) {
        $Notes = "Windows build of the Sephiria Save Manager.`n`n" +
                 "Download ``$exeName`` and run it. It sits in the tray and needs the " +
                 "WebView2 runtime, which ships with Windows 11.`n`n" +
                 "Built from $sha."
    }

    if ($DryRun) {
        Write-Host "`n-- dry run, nothing published --" -ForegroundColor Yellow
        Write-Host "tag:    $Version"
        Write-Host "commit: $sha"
        Write-Host "asset:  $exePath"
        Write-Host "notes:`n$Notes"
        return
    }

    $ghArgs = @('release', 'create', $Version, $exePath,
                '--title', "Sephiria Save Manager $Version",
                '--notes', $Notes,
                '--target', $sha)
    if ($Draft) { $ghArgs += '--draft' }

    & $gh @ghArgs
    if ($LASTEXITCODE -ne 0) { throw "gh release create failed" }

    Write-Host "`nPublished $Version" -ForegroundColor Green
    & $gh release view $Version --web
} finally {
    Pop-Location
}
