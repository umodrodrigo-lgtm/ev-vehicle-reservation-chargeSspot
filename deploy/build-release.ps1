<#
.SYNOPSIS
  Builds a ChargeSpot release for a Linux server: deploy\dist\chargespot-release.tar.gz

.DESCRIPTION
  Builds the website and admin panel, cross-compiles the API and seed tool for Linux, and packs
  them with the database migrations and the server install files. Upload the .tar.gz to the
  server and run install.sh there (see deploy\README.md).

.PARAMETER Arch
  CPU of the server: amd64 (Intel/AMD, e.g. t3) or arm64 (AWS Graviton, e.g. t4g). Default amd64.

.PARAMETER AdminDomain
  Build the admin panel for its own domain (install.sh --admin-domain). Without it, the admin
  panel is built to be served under /admin/ on the website.

.EXAMPLE
  powershell -ExecutionPolicy Bypass -File deploy\build-release.ps1
  powershell -ExecutionPolicy Bypass -File deploy\build-release.ps1 -Arch arm64
  powershell -ExecutionPolicy Bypass -File deploy\build-release.ps1 -AdminDomain
#>
param([ValidateSet('amd64', 'arm64')][string]$Arch = 'amd64', [switch]$AdminDomain)

$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent
$dist = Join-Path $PSScriptRoot 'dist'
$out = Join-Path $dist 'chargespot'
$version = Get-Date -Format 'yyyy.MM.dd-HHmm'

function Step($msg) { Write-Host "`n==> $msg" -ForegroundColor Green }
function Check($what) { if ($LASTEXITCODE -ne 0) { throw "$what failed (exit code $LASTEXITCODE)" } }

if (Test-Path $dist) { Remove-Item -Recurse -Force $dist }
New-Item -ItemType Directory -Force (Join-Path $out 'bin'), (Join-Path $out 'www\admin'), (Join-Path $out 'migrations'), (Join-Path $out 'server') | Out-Null

Step "Building the website and admin panel"
Push-Location $root
$savedBase = $env:ADMIN_BASE
$env:ADMIN_BASE = if ($AdminDomain) { '/' } else { '/admin/' }
try {
  npm.cmd run build; Check 'npm run build'
} finally { Pop-Location; $env:ADMIN_BASE = $savedBase }
Copy-Item -Recurse (Join-Path $root 'web\dist\*') (Join-Path $out 'www')
Copy-Item -Recurse (Join-Path $root 'admin\dist\*') (Join-Path $out 'www\admin')

Step "Building the API and seed tool for linux/$Arch"
$saved = @{ GOOS = $env:GOOS; GOARCH = $env:GOARCH; CGO_ENABLED = $env:CGO_ENABLED }
$env:GOOS = 'linux'; $env:GOARCH = $Arch; $env:CGO_ENABLED = '0'
Push-Location (Join-Path $root 'backend')
try {
  go build -trimpath -ldflags '-s -w' -o (Join-Path $out 'bin\chargespot-api') ./cmd/api; Check 'go build api'
  go build -trimpath -ldflags '-s -w' -o (Join-Path $out 'bin\chargespot-seed') ./cmd/seed; Check 'go build seed'
} finally {
  Pop-Location
  foreach ($k in $saved.Keys) { Set-Item "env:$k" -Value $saved[$k] -ErrorAction SilentlyContinue; if (-not $saved[$k]) { Remove-Item "env:$k" -ErrorAction SilentlyContinue } }
}

Step "Adding migrations and server files"
Copy-Item (Join-Path $root 'backend\db\migrations\*.sql') (Join-Path $out 'migrations')
# Shell scripts and configs must have Linux (LF) line endings.
$utf8 = New-Object System.Text.UTF8Encoding($false)
Get-ChildItem (Join-Path $PSScriptRoot 'server') -File | ForEach-Object {
  $text = [IO.File]::ReadAllText($_.FullName) -replace "`r`n", "`n"
  $target = if ($_.Name -eq 'install.sh') { Join-Path $out 'install.sh' } else { Join-Path $out "server\$($_.Name)" }
  [IO.File]::WriteAllText($target, $text, $utf8)
}
[IO.File]::WriteAllText((Join-Path $out 'ARCH'), $Arch, $utf8)
[IO.File]::WriteAllText((Join-Path $out 'VERSION'), $version, $utf8)

Step "Packing"
$tarball = Join-Path $dist 'chargespot-release.tar.gz'
tar.exe -czf $tarball -C $dist chargespot; Check 'tar'

$size = '{0:N1} MB' -f ((Get-Item $tarball).Length / 1MB)
Write-Host "`nRelease $version ($Arch): $tarball ($size)" -ForegroundColor Cyan
Write-Host 'Next: upload it to the server and run install.sh (see deploy\README.md).'
