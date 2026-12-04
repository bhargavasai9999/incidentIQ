$ErrorActionPreference = "Continue"

$endpoints = @(
    @{ Name = "API";        Url = "http://localhost:8080/health" },
    @{ Name = "Worker";     Url = "http://localhost:8081/health" },
    @{ Name = "AI Engine";  Url = "http://localhost:8000/health" },
    @{ Name = "Jaeger";     Url = "http://localhost:16686" },
    @{ Name = "Prometheus"; Url = "http://localhost:9090/-/healthy" },
    @{ Name = "Grafana";    Url = "http://localhost:3000/api/health" },
    @{ Name = "Qdrant";     Url = "http://localhost:6333/healthz" }
)

$failed = 0
foreach ($ep in $endpoints) {
    try {
        $resp = Invoke-WebRequest -Uri $ep.Url -TimeoutSec 5 -UseBasicParsing
        if ($resp.StatusCode -ge 200 -and $resp.StatusCode -lt 300) {
            Write-Host "[OK]   $($ep.Name) ($($ep.Url))" -ForegroundColor Green
        } else {
            Write-Host "[FAIL] $($ep.Name) returned $($resp.StatusCode)" -ForegroundColor Red
            $failed++
        }
    } catch {
        Write-Host "[FAIL] $($ep.Name): $($_.Exception.Message)" -ForegroundColor Red
        $failed++
    }
}

if ($failed -gt 0) {
    exit 1
}
Write-Host "All services healthy." -ForegroundColor Cyan
