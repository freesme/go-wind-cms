<#
.SYNOPSIS
Start isolated dependencies and prepare GoLand for local CMS debugging.
.PARAMETER ComposeFile
Alternative compose file, relative to backend or absolute. Custom files
skip the GoLand overrides and config generation.
.PARAMETER AppRoot
Optional APP_ROOT for custom Compose files which use bind mounts.
#>
param(
    [string]$AppRoot,
    [string]$ComposeFile = 'docker-compose.libs.yaml'
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
$backend = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$previousRoot = $env:APP_ROOT
Push-Location -LiteralPath $backend
try {
    $file = (Resolve-Path -LiteralPath $ComposeFile).Path
    $local = $file -eq (Join-Path $backend 'docker-compose.libs.yaml')
    $options = @('-p', 'rarcms', '-f', $file)
    if ($AppRoot) { $env:APP_ROOT = $AppRoot }
    if ($local) { $options += @('-f', 'docker-compose.goland.yaml') }

    docker compose @options config --quiet
    if ($LASTEXITCODE -ne 0) { throw 'Check Docker Compose (v2.24.4+ for GoLand) and YAML files.' }

    if ($local) { & "$PSScriptRoot\prepare_goland.ps1" }

    docker compose @options up -d --wait --wait-timeout 210
    if ($LASTEXITCODE -ne 0) { throw 'CMS dependencies failed. Check docker compose -p rarcms logs.' }
    docker compose @options ps
    if ($LASTEXITCODE -ne 0) { throw 'Cannot query CMS dependencies.' }
    if ($local) { Write-Host 'GoLand: select CMS - All and press Shift+F9.' }
} finally {
    $env:APP_ROOT = $previousRoot
    Pop-Location
}
