$ErrorActionPreference = "Stop"

Write-Host "Starting kubectl port-forwards for IncidentIQ dev testing..." -ForegroundColor Cyan

$forwards = @(
    "svc/api 8080:8080",
    "svc/worker 8081:8081",
    "svc/ai-engine 8000:8000",
    "svc/postgres 5432:5432",
    "svc/redis 6379:6379",
    "svc/qdrant 6333:6333",
    "svc/jaeger 16686:16686",
    "svc/prometheus 9090:9090",
    "svc/grafana 3000:3000",
    "svc/frontend 3001:80"
)

$jobs = @()
foreach ($fw in $forwards) {
    $parts = $fw -split " "
    $jobs += Start-Job -ScriptBlock {
        param($svc, $ports)
        kubectl -n incidentiq port-forward $svc $ports
    } -ArgumentList $parts[0], $parts[1]
}

Write-Host "All IncidentIQ services forwarded to standard localhost ports. Press Ctrl+C to stop." -ForegroundColor Green
try {
    Wait-Job -Job $jobs | Out-Null
} finally {
    $jobs | Stop-Job
    $jobs | Remove-Job
}
