<#
.SYNOPSIS
  Unified IncidentIQ launcher for Docker Compose or Kubernetes.

.EXAMPLES
  .\scripts\start.ps1                                 # Pull latest Hub images & start Docker stack
  .\scripts\start.ps1 -ColdStart                      # Wipe state, pull latest images, boot empty
  .\scripts\start.ps1 -Build                          # Build local images & start without pushing
  .\scripts\start.ps1 -Push                           # Build & push images to Docker Hub (requires prior docker login), then start
  .\scripts\start.ps1 -Seed -Eval -Benchmark          # Start, seed 55 incidents + RAG, run AI evals & perf benchmarks
  .\scripts\start.ps1 -Logs                           # Start and tail live service logs
  .\scripts\start.ps1 -Runtime k8s -BypassNetwork     # Deploy K8s, bypass NetworkPolicies & port-forward for dev testing
#>
param(
    [ValidateSet("docker", "k8s")]
    [string]$Runtime = "docker",
    [switch]$Build,
    [switch]$Push,
    [switch]$Seed,
    [switch]$ColdStart,
    [switch]$BypassNetwork,
    [switch]$PortForward,
    [switch]$Eval,
    [switch]$Benchmark,
    [switch]$Logs
)

$ErrorActionPreference = "Stop"
$RepoRoot = Split-Path -Parent $PSScriptRoot
Push-Location $RepoRoot

function Import-DotEnv([string]$Path) {
    if (-not (Test-Path $Path)) {
        Write-Host "No .env file found; using shell environment variables and service defaults." -ForegroundColor DarkGray
        return
    }
    $loaded = 0
    foreach ($rawLine in Get-Content -Path $Path -Encoding UTF8) {
        $line = $rawLine.Trim()
        if (-not $line -or $line.StartsWith("#")) { continue }
        if ($line.StartsWith("export ")) { $line = $line.Substring(7).Trim() }
        $eqIdx = $line.IndexOf("=")
        if ($eqIdx -lt 1) { continue }
        $key = $line.Substring(0, $eqIdx).Trim()
        $val = $line.Substring($eqIdx + 1).Trim()
        if (($val.StartsWith('"') -and $val.EndsWith('"') -and $val.Length -ge 2) -or
            ($val.StartsWith("'") -and $val.EndsWith("'") -and $val.Length -ge 2)) {
            $val = $val.Substring(1, $val.Length - 2)
        }
        $existing = [Environment]::GetEnvironmentVariable($key, "Process")
        if ([string]::IsNullOrEmpty($existing) -and -not [string]::IsNullOrEmpty($val)) {
            [Environment]::SetEnvironmentVariable($key, $val, "Process")
            $loaded++
        }
    }
    Write-Host "Loaded $loaded environment variable(s) from .env (shell overrides preserved)." -ForegroundColor DarkGray
}

function Sync-K8sEnvOverrides {
    $cfgPatch = @{}
    foreach ($k in @("LLM_PROVIDER", "GEMINI_MODEL", "GEMINI_FALLBACK_MODELS", "OPENAI_MODEL", "OPENAI_FALLBACK_MODELS", "LLM_TEMPERATURE", "LLM_MAX_RETRIES", "LLM_TIMEOUT_SECONDS", "LLM_MAX_OUTPUT_TOKENS", "LLM_MAX_INPUT_CHARS", "LLM_MAX_EVENTS", "LLM_MAX_TIMELINE", "LLM_MAX_RAG_HITS", "LLM_RAG_SNIPPET_CHARS", "LOG_LEVEL", "ENVIRONMENT")) {
        $v = [Environment]::GetEnvironmentVariable($k, "Process")
        if (-not [string]::IsNullOrEmpty($v)) { $cfgPatch[$k] = $v }
    }
    if ($cfgPatch.Count -gt 0) {
        $json = @{ data = $cfgPatch } | ConvertTo-Json -Compress
        kubectl -n incidentiq patch configmap incidentiq-config --type=merge -p $json | Out-Null
    }
    $secPatch = @{}
    foreach ($k in @("GEMINI_API_KEY", "GOOGLE_API_KEY", "OPENAI_API_KEY")) {
        $v = [Environment]::GetEnvironmentVariable($k, "Process")
        if (-not [string]::IsNullOrEmpty($v)) { $secPatch[$k] = $v }
    }
    if ($secPatch.Count -gt 0) {
        $json = @{ stringData = $secPatch } | ConvertTo-Json -Compress
        kubectl -n incidentiq patch secret incidentiq-secrets --type=merge -p $json | Out-Null
    }
}

Import-DotEnv (Join-Path $RepoRoot ".env")

function Wait-Endpoint([string]$Name, [string]$Url, [int]$TimeoutSec = 90) {
    $deadline = (Get-Date).AddSeconds($TimeoutSec)
    while ((Get-Date) -lt $deadline) {
        try {
            $resp = Invoke-WebRequest -Uri $Url -TimeoutSec 3 -UseBasicParsing
            if ($resp.StatusCode -ge 200 -and $resp.StatusCode -lt 300) {
                Write-Host "[OK]   $Name ($Url)" -ForegroundColor Green
                return $true
            }
        } catch { }
        Start-Sleep -Seconds 2
    }
    Write-Host "[FAIL] $Name timed out ($Url)" -ForegroundColor Red
    return $false
}

function Invoke-Checked {
    param([Parameter(Mandatory = $true)][scriptblock]$Command, [string]$ErrorMessage = "Command failed.")
    & $Command
    if ($LASTEXITCODE -ne 0) {
        throw "$ErrorMessage (exit code $LASTEXITCODE)"
    }
}

$pfJobs = @()
try {
    if ($Push) {
        Write-Host "Building & pushing IncidentIQ images to Docker Hub (bhargavasai9999/incidentiq)..." -ForegroundColor Cyan
        $env:PULL_POLICY = "never"
        Invoke-Checked { docker compose build api worker ai-engine frontend } "Docker image build failed"
        Invoke-Checked { docker compose push api worker ai-engine frontend } "Docker Hub push failed (ensure you ran 'docker login' beforehand)"
    }

    if ($Runtime -eq "docker") {
        if ($ColdStart) {
            Write-Host "Cold start requested: wiping existing Docker volumes..." -ForegroundColor Yellow
            Invoke-Checked { docker compose down -v --remove-orphans } "Docker Compose down failed"
        }
        $upArgs = @("compose", "up", "-d")
        if ($Build -and -not $Push) {
            $env:PULL_POLICY = "never"
            $upArgs += "--build"
        } elseif (-not $Push) {
            $env:PULL_POLICY = "always"
            Invoke-Checked { docker compose pull api worker ai-engine frontend } "Docker image pull failed"
        } else {
            $env:PULL_POLICY = "never"
        }
        Invoke-Checked { & docker @upArgs } "Docker Compose up failed"

        Write-Host "`nChecking service health..." -ForegroundColor Cyan
        $ok = $true
        $ok = (Wait-Endpoint "API" "http://localhost:8080/health" 90) -and $ok
        $ok = (Wait-Endpoint "Worker" "http://localhost:8081/health" 60) -and $ok
        $ok = (Wait-Endpoint "AI Engine" "http://localhost:8000/health" 90) -and $ok
        $ok = (Wait-Endpoint "Frontend" "http://localhost:3001/" 60) -and $ok
        $ok = (Wait-Endpoint "Jaeger" "http://localhost:16686" 60) -and $ok
        $ok = (Wait-Endpoint "Prometheus" "http://localhost:9090/-/healthy" 60) -and $ok
        $ok = (Wait-Endpoint "Grafana" "http://localhost:3000/api/health" 60) -and $ok
        $ok = (Wait-Endpoint "Qdrant" "http://localhost:6333/healthz" 60) -and $ok
        if (-not $ok) { throw "One or more services failed health checks." }
    }
    else {
        if ($ColdStart) {
            Write-Host "Cold start requested: recreating incidentiq namespace..." -ForegroundColor Yellow
            kubectl delete namespace incidentiq --ignore-not-found
        }
        $hadDeployments = $false
        if (-not $ColdStart) {
            $existing = kubectl -n incidentiq get deploy/api --ignore-not-found -o name
            if ($existing) { $hadDeployments = $true }
        }
        if ($Build -and -not $Push) {
            docker compose build api worker ai-engine frontend
        }
        kubectl apply -k infrastructure/k8s
        Sync-K8sEnvOverrides

        if ($Build -and -not $Push) {
            foreach ($dep in @("api", "worker", "ai-engine", "frontend")) {
                kubectl -n incidentiq patch deployment $dep --type=json -p='[{"op":"replace","path":"/spec/template/spec/containers/0/imagePullPolicy","value":"IfNotPresent"}]'
            }
        } elseif ($hadDeployments) {
            Write-Host "Refreshing Kubernetes deployments to pull latest bhargavasai9999/incidentiq images..." -ForegroundColor Cyan
            kubectl -n incidentiq rollout restart deploy/api deploy/worker deploy/ai-engine deploy/frontend
        }

        if ($BypassNetwork) {
            Write-Host "Bypassing Kubernetes NetworkPolicies for dev testing..." -ForegroundColor Yellow
            kubectl -n incidentiq delete networkpolicy --all --ignore-not-found
            $PortForward = $true
        }

        Write-Host "Waiting for Kubernetes deployments..." -ForegroundColor Cyan
        kubectl -n incidentiq rollout status deploy/api deploy/worker deploy/ai-engine deploy/frontend --timeout=120s
        kubectl -n incidentiq get pods

        if ($PortForward) {
            $forwards = @(
                "svc/api 8080:8080", "svc/worker 8081:8081", "svc/ai-engine 8000:8000",
                "svc/frontend 3001:80", "svc/postgres 5432:5432", "svc/redis 6379:6379",
                "svc/qdrant 6333:6333", "svc/jaeger 16686:16686", "svc/prometheus 9090:9090", "svc/grafana 3000:3000"
            )
            foreach ($fw in $forwards) {
                $parts = $fw -split " "
                $pfJobs += Start-Job -ScriptBlock { param($s, $p) kubectl -n incidentiq port-forward $s $p } -ArgumentList $parts[0], $parts[1]
            }
            Start-Sleep -Seconds 3
            Wait-Endpoint "API (port-forward)" "http://localhost:8080/health" 30 | Out-Null
        }
    }

    if ($Seed -and -not $ColdStart) {
        Write-Host "`nSeeding 55 sample incidents, topology, and Qdrant RAG docs..." -ForegroundColor Cyan
        python scripts/seed.py
        try { python scripts/generate-traces.py } catch { Write-Host "Trace generator skipped (install opentelemetry-sdk if needed)" -ForegroundColor Yellow }
    }

    if ($Eval) {
        Write-Host "`nRunning Agentic AI Evaluations..." -ForegroundColor Cyan
        if ($Runtime -eq "docker") {
            docker compose exec -T -e QDRANT_URL=http://qdrant:6333 ai-engine python -m evaluations.eval_hypotheses --dataset golden --with-rag
        } else {
            kubectl -n incidentiq exec deploy/ai-engine -- python -m evaluations.eval_hypotheses --dataset golden --with-rag
        }
    }

    if ($Benchmark) {
        Write-Host "`nRunning Performance & Efficiency Benchmark..." -ForegroundColor Cyan
        python scripts/benchmark.py --strict
    }

    if ($Logs) {
        Write-Host "`nStreaming logs (Ctrl+C to exit)..." -ForegroundColor Cyan
        if ($Runtime -eq "docker") {
            docker compose logs -f api worker ai-engine frontend
        } else {
            kubectl -n incidentiq logs -f -l "app in (api,worker,ai-engine,frontend)" --max-log-requests=10
        }
    } elseif ($pfJobs.Count -gt 0) {
        Write-Host "`nKubernetes port-forwards active on localhost (:3001, :8080, :8000, :3000, :16686, :9090, :6333). Press Ctrl+C to stop." -ForegroundColor Green
        Wait-Job -Job $pfJobs | Out-Null
    }
}
finally {
    if ($pfJobs.Count -gt 0) {
        $pfJobs | Stop-Job -ErrorAction SilentlyContinue
        $pfJobs | Remove-Job -ErrorAction SilentlyContinue
    }
    Pop-Location
}
