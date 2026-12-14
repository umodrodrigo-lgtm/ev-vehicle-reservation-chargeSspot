# One-time local database setup for ChargeSpot (PostgreSQL installed on this PC, no Docker).
# Run from the backend folder:   .\scripts\setup-db.ps1
# It asks for the password of the "postgres" superuser you chose when installing PostgreSQL.
# Steps: create role + database + extensions, apply migrations, load demo data. Safe to re-run.
$ErrorActionPreference = 'Stop'
$backend = Split-Path -Parent $PSScriptRoot
Set-Location $backend

function Find-Tool($name, $globs) {
    $cmd = Get-Command $name -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    foreach ($g in $globs) {
        $hit = Get-ChildItem $g -ErrorAction SilentlyContinue | Sort-Object FullName -Descending | Select-Object -First 1
        if ($hit) { return $hit.FullName }
    }
    return $null
}

$psql = Find-Tool 'psql' @('C:\Program Files\PostgreSQL\*\bin\psql.exe')
if (-not $psql) { throw 'psql not found. Install PostgreSQL 16 (see README > Prerequisites).' }
$migrate = Find-Tool 'migrate' @("$env:USERPROFILE\go\bin\migrate.exe")
if (-not $migrate) { throw 'golang-migrate not found. Run: go install -tags "postgres" github.com/golang-migrate/migrate/v4/cmd/migrate@latest' }
if (-not (Test-Path .env)) { Copy-Item .env.example .env; Write-Host 'Created backend\.env from .env.example' }

Write-Host "`n[1/3] Creating role, database and extensions (enter the postgres password)" -ForegroundColor Cyan
& $psql -U postgres -h localhost -v ON_ERROR_STOP=1 -f db/setup.sql
if ($LASTEXITCODE -ne 0) { throw 'Database setup failed. Is PostGIS installed? (Stack Builder > Spatial Extensions)' }

$dbUrl = (Get-Content .env | Where-Object { $_ -match '^\s*DATABASE_URL=' } | Select-Object -First 1) -replace '^\s*DATABASE_URL=', ''
if (-not $dbUrl) { throw 'DATABASE_URL missing in backend\.env' }

Write-Host "`n[2/3] Applying migrations" -ForegroundColor Cyan
& $migrate -path db/migrations -database $dbUrl up
if ($LASTEXITCODE -ne 0) { throw 'Migrations failed.' }

Write-Host "`n[3/3] Loading demo data" -ForegroundColor Cyan
& go run ./cmd/seed
if ($LASTEXITCODE -ne 0) { throw 'Seeding failed.' }

Write-Host "`nDatabase ready. Start the API with:  go run ./cmd/api" -ForegroundColor Green
