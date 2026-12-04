param(
    [ValidateSet("up", "down")]
    [string]$Direction = "up"
)

$ErrorActionPreference = "Stop"
$dbUrl = "postgres://incidentiq:incidentiq_secret@postgres:5432/incidentiq?sslmode=disable"

$files = Get-ChildItem -Path "services/api/migrations" -Filter "*.$Direction.sql" | Sort-Object Name
if ($Direction -eq "down") {
    $files = $files | Sort-Object Name -Descending
}

foreach ($file in $files) {
    Write-Host "Applying $($file.Name)..."
    Get-Content -Path $file.FullName -Raw | docker compose exec -T postgres psql -U incidentiq -d incidentiq
}

Write-Host "Migrations ($Direction) complete against $dbUrl." -ForegroundColor Green
