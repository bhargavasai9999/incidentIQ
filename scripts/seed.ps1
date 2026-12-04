param(
    [string]$AiEngineUrl = "http://localhost:8000",
    [string]$ApiUrl = "http://localhost:8080"
)

$ErrorActionPreference = "Stop"

$collections = @{
    "runbooks"     = "seed-data/runbooks"
    "postmortems"  = "seed-data/postmortems"
    "architecture" = "seed-data/architecture"
    "adrs"         = "seed-data/adrs"
}

foreach ($col in $collections.Keys) {
    $dir = $collections[$col]
    if (-not (Test-Path $dir)) { continue }
    Get-ChildItem -Path $dir -Filter "*.md" | ForEach-Object {
        $text = Get-Content -Path $_.FullName -Raw
        $body = @{
            collection = $col
            text       = $text
            metadata   = @{
                filename = $_.Name
                source   = $dir
            }
        } | ConvertTo-Json -Depth 5

        try {
            $utf8Body = [System.Text.Encoding]::UTF8.GetBytes($body)
            $resp = Invoke-RestMethod -Uri "$AiEngineUrl/api/v1/rag/ingest" -Method Post -ContentType "application/json; charset=utf-8" -Body $utf8Body
            Write-Host "[OK] Ingested $($_.Name) into $col ($($resp.id))" -ForegroundColor Green
        } catch {
            Write-Host "[FAIL] $($_.Name): $($_.Exception.Message)" -ForegroundColor Red
        }
    }
}

$incidentsFile = "seed-data/incidents/sample-incidents.json"
if (Test-Path $incidentsFile) {
    $incidents = Get-Content -Path $incidentsFile -Raw | ConvertFrom-Json
    foreach ($inc in $incidents) {
        $ragBody = @{
            collection = "incidents"
            text       = "$($inc.title). Root cause: $($inc.root_cause). Resolution: $($inc.resolution)."
            metadata   = @{
                incident_number = $inc.incident_number
                severity        = $inc.severity
                root_cause      = $inc.root_cause
            }
        } | ConvertTo-Json -Depth 5

        try {
            Invoke-RestMethod -Uri "$AiEngineUrl/api/v1/rag/ingest" -Method Post -ContentType "application/json" -Body $ragBody | Out-Null
            Write-Host "[OK] Indexed historical incident #$($inc.incident_number)" -ForegroundColor Green
        } catch {
            Write-Host "[FAIL] Historical incident #$($inc.incident_number): $($_.Exception.Message)" -ForegroundColor Red
        }
    }
}
