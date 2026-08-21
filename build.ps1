<#
.SYNOPSIS
    Builds SephiriaSaveManager.exe.

.DESCRIPTION
    Always CGO_ENABLED=0 (this machine has no C compiler; the walk fork
    and every other dependency are pure Go) targeting windows/amd64, per
    CLAUDE.md. The icon, version resource, and Common Controls v6
    manifest are picked up automatically from resource_windows_amd64.syso
    (see tools/genicon and versioninfo.json) -- nothing extra to pass at
    build time for those.

.PARAMETER Test
    Run `go test ./...` and `go vet ./...` first; the build only proceeds
    if both are clean.

.EXAMPLE
    powershell -File build.ps1
    powershell -File build.ps1 -Test
#>
param(
    [switch]$Test
)

$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot

if ($Test) {
    Write-Host "Running go test ./..." -ForegroundColor Cyan
    go test ./...
    if ($LASTEXITCODE -ne 0) {
        Write-Host "go test failed -- build aborted." -ForegroundColor Red
        exit $LASTEXITCODE
    }

    Write-Host "Running go vet ./..." -ForegroundColor Cyan
    go vet ./...
    if ($LASTEXITCODE -ne 0) {
        Write-Host "go vet failed -- build aborted." -ForegroundColor Red
        exit $LASTEXITCODE
    }
}

Write-Host "Building SephiriaSaveManager.exe..." -ForegroundColor Cyan

$env:CGO_ENABLED = "0"
$env:GOOS = "windows"
$env:GOARCH = "amd64"

go build -ldflags "-H windowsgui -s -w" -o SephiriaSaveManager.exe .
if ($LASTEXITCODE -ne 0) {
    Write-Host "go build failed." -ForegroundColor Red
    exit $LASTEXITCODE
}

$exe = Get-Item "SephiriaSaveManager.exe"
$sizeMB = [math]::Round($exe.Length / 1MB, 2)
Write-Host "Built $($exe.FullName)" -ForegroundColor Green
Write-Host "Size: $($exe.Length) bytes ($sizeMB MB)" -ForegroundColor Green
