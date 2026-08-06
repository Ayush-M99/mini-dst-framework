# Builds mini-dst.exe — one self-contained executable containing the
# simulation engine, the HTTP/WebSocket API, and the web UI.
#
# Run from the repo root:   .\build.ps1
#
# The UI must be compiled BEFORE the Go build, because Go embeds
# pkg/visualization/dist at compile time. Skipping that is the most common
# way to end up with an .exe that serves a blank page, so this script always
# does both, and then VERIFIES that the binary really contains the UI it just
# built — Go's build cache has been observed serving a stale embed, which is
# invisible until you notice the app behaving like an older version.

$ErrorActionPreference = 'Stop'

$root = $PSScriptRoot
Set-Location $root

Write-Host ''
Write-Host '[1/4] Building the web UI...' -ForegroundColor Cyan
Set-Location (Join-Path $root 'pkg\visualization')

if (-not (Test-Path 'node_modules')) {
    Write-Host '      node_modules missing - running npm install' -ForegroundColor DarkGray
    npm install --legacy-peer-deps
    if ($LASTEXITCODE -ne 0) { throw 'npm install failed' }
}

# Remove the previous build so no stale hashed asset can survive into the
# embed and mask a failed rebuild.
if (Test-Path 'dist') { Remove-Item -Recurse -Force 'dist' }

npm run build
if ($LASTEXITCODE -ne 0) { throw 'npm run build failed' }

Set-Location $root

$indexPath = 'pkg\visualization\dist\index.html'
if (-not (Test-Path $indexPath)) { throw "$indexPath is missing after the UI build" }

# The hashed bundle name is the fingerprint used to prove the embed is fresh.
$expected = (Select-String -Path $indexPath -Pattern 'assets/index-[A-Za-z0-9_-]+\.js' -AllMatches).Matches[0].Value
Write-Host "      UI bundle: $expected" -ForegroundColor DarkGray

Write-Host ''
Write-Host '[2/4] Running Go checks...' -ForegroundColor Cyan
go vet ./...
if ($LASTEXITCODE -ne 0) { throw 'go vet failed' }

go test ./...
if ($LASTEXITCODE -ne 0) { throw 'go test failed' }

Write-Host ''
Write-Host '[3/4] Building mini-dst.exe...' -ForegroundColor Cyan
if (Test-Path 'mini-dst.exe') { Remove-Item -Force 'mini-dst.exe' }

# -s -w strip the symbol table and DWARF info: this is a local tool, not
# something anyone will attach a debugger to, and it removes several MB.
go build -ldflags '-s -w' -o mini-dst.exe ./cmd/mini-dst
if ($LASTEXITCODE -ne 0) { throw 'go build failed' }

Write-Host ''
Write-Host '[4/4] Verifying the embedded UI is current...' -ForegroundColor Cyan

# Search the binary for the bundle name. If Go embedded a cached copy of an
# older dist, the name will not be there and the app would silently run an
# old frontend.
$bytes = [System.IO.File]::ReadAllBytes('mini-dst.exe')
$text = [System.Text.Encoding]::ASCII.GetString($bytes)
if ($text.Contains($expected)) {
    Write-Host "      OK - binary contains $expected" -ForegroundColor DarkGray
} else {
    Write-Host '      STALE EMBED DETECTED - clearing the Go build cache and rebuilding' -ForegroundColor Yellow
    go clean -cache
    go build -ldflags '-s -w' -o mini-dst.exe ./cmd/mini-dst
    if ($LASTEXITCODE -ne 0) { throw 'go build failed on retry' }

    $bytes = [System.IO.File]::ReadAllBytes('mini-dst.exe')
    $text = [System.Text.Encoding]::ASCII.GetString($bytes)
    if (-not $text.Contains($expected)) {
        throw "mini-dst.exe still does not contain $expected - the embedded UI is stale"
    }
    Write-Host "      OK after cache clear - binary contains $expected" -ForegroundColor DarkGray
}

$size = [math]::Round((Get-Item 'mini-dst.exe').Length / 1MB, 1)

Write-Host ''
Write-Host "Done. mini-dst.exe ($size MB)" -ForegroundColor Green
Write-Host 'Double-click it, or run .\mini-dst.exe' -ForegroundColor Green
Write-Host ''
