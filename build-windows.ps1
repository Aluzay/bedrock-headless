param([ValidateSet('amd64', 'arm64', '386')][string]$Architecture = 'amd64')
$ErrorActionPreference = 'Stop'
$oldGOOS = $env:GOOS
$oldGOARCH = $env:GOARCH
$oldCGO = $env:CGO_ENABLED
$oldProcs = $env:GOMAXPROCS
Push-Location $PSScriptRoot
try {
    $env:GOOS = 'windows'
    $env:GOARCH = $Architecture
    $env:CGO_ENABLED = '0'
    $env:GOMAXPROCS = '2'
    New-Item -ItemType Directory -Path 'dist' -Force | Out-Null
    & go build -p 2 -trimpath -o "dist/bedrock-headless-windows-$Architecture.exe" .
    if ($LASTEXITCODE -ne 0) { throw 'Windows controller build failed' }
    Write-Host "Built dist/bedrock-headless-windows-$Architecture.exe (controller only; see WINDOWS.md)"
} finally {
    $env:GOOS = $oldGOOS
    $env:GOARCH = $oldGOARCH
    $env:CGO_ENABLED = $oldCGO
    $env:GOMAXPROCS = $oldProcs
    Pop-Location
}
