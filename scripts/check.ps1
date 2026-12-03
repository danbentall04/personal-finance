<#
.SYNOPSIS
Runs the same checks as CI, so problems are found before pushing.

.DESCRIPTION
Runs every check, even after one fails, then lists the failures and exits
with code 1. The backend checks start the test database server if it isn't
running. CI also runs the Go tests with the race detector, which needs extra
C tools on Windows, so this script runs them without it.

.EXAMPLE
.\scripts\check.ps1
Runs the backend and frontend checks.

.EXAMPLE
.\scripts\check.ps1 -Backend
Runs only the backend checks. Use -Frontend for only the frontend checks.
#>
[CmdletBinding()]
param(
    [switch]$Backend,
    [switch]$Frontend
)

$root = Split-Path -Parent $PSScriptRoot
$runBackend = $Backend -or -not $Frontend
$runFrontend = $Frontend -or -not $Backend
$failed = New-Object System.Collections.Generic.List[string]

# Checks rely on exit codes, so first make sure every tool is installed.
$tools = @()
if ($runBackend) { $tools += 'go', 'gofmt', 'docker' }
if ($runFrontend) { $tools += 'npm.cmd' }
$missing = $tools | Where-Object { -not (Get-Command $_ -ErrorAction SilentlyContinue) }
if ($missing) {
    Write-Host "Not installed or not on PATH: $($missing -join ', ')" -ForegroundColor Red
    exit 1
}

# Runs one check from the given folder and records it if it fails. A check
# fails if its command exits with a non-zero code or throws an error. Native
# programs' error output isn't treated as a failure, because tools such as
# Docker write progress messages there.
function Invoke-Check {
    param(
        [string]$Name,
        [string]$Folder,
        [scriptblock]$Command
    )
    Write-Host ""
    Write-Host "==> $Name" -ForegroundColor Cyan
    Push-Location $Folder
    try {
        $global:LASTEXITCODE = 0
        & $Command
        if ($LASTEXITCODE -ne 0) {
            $failed.Add($Name)
        }
    } catch {
        Write-Host $_ -ForegroundColor Red
        $failed.Add($Name)
    } finally {
        Pop-Location
    }
}

if ($runBackend) {
    Invoke-Check 'Formatting (gofmt)' $root {
        $files = gofmt -l .
        if ($files) {
            Write-Host 'Run gofmt -w on:'
            $files | ForEach-Object { Write-Host "  $_" }
            $global:LASTEXITCODE = 1
        }
    }
    Invoke-Check 'go.mod and go.sum' $root { go mod tidy -diff }
    Invoke-Check 'Vet' $root { go vet ./... }
    Invoke-Check 'Generated sqlc code' $root {
        docker run --rm -v "${root}:/src" -w /src sqlc/sqlc:1.31.1 diff
    }
    Invoke-Check 'Test database server' $root {
        docker compose -f compose.test.yaml up -d --wait
    }
    Invoke-Check 'Go tests' $root { go test ./... }
    Invoke-Check 'Go vulnerabilities' $root { go tool govulncheck ./... }
}

if ($runFrontend) {
    $web = Join-Path $root 'web'
    Invoke-Check 'Frontend lint' $web { npm.cmd run lint }
    Invoke-Check 'Frontend type check' $web { npm.cmd run typecheck }
    Invoke-Check 'Frontend tests' $web { npm.cmd test }
    Invoke-Check 'Frontend build' $web { npm.cmd run build }
    Invoke-Check 'Frontend vulnerabilities' $web {
        npm.cmd audit --omit=dev --audit-level=moderate
    }
}

Write-Host ""
if ($failed.Count -gt 0) {
    Write-Host "Failed: $($failed -join ', ')" -ForegroundColor Red
    exit 1
}
Write-Host 'All checks passed.' -ForegroundColor Green
