<#
.SYNOPSIS
  Stop all IncidentIQ services in Docker Compose and/or Kubernetes.

.EXAMPLES
  .\scripts\stop.ps1                    # Stop Docker Compose containers
  .\scripts\stop.ps1 -Clean             # Stop Docker Compose and wipe volumes
  .\scripts\stop.ps1 -Runtime k8s       # Scale K8s workloads down to 0 (keeps PVCs)
  .\scripts\stop.ps1 -Runtime k8s -Clean # Delete entire incidentiq K8s namespace
  .\scripts\stop.ps1 -Runtime all -Clean # Clean up both Docker and Kubernetes
#>
param(
    [ValidateSet("docker", "k8s", "all")]
    [string]$Runtime = "docker",
    [switch]$Clean
)

$ErrorActionPreference = "Stop"
$RepoRoot = Split-Path -Parent $PSScriptRoot
Push-Location $RepoRoot

try {
    if ($Runtime -eq "docker" -or $Runtime -eq "all") {
        Write-Host "Stopping Docker Compose stack..." -ForegroundColor Cyan
        if ($Clean) {
            docker compose down -v --remove-orphans
        } else {
            docker compose down --remove-orphans
        }
    }

    if ($Runtime -eq "k8s" -or $Runtime -eq "all") {
        if ($Clean) {
            Write-Host "Deleting Kubernetes namespace 'incidentiq'..." -ForegroundColor Yellow
            kubectl delete namespace incidentiq --ignore-not-found
        } else {
            Write-Host "Scaling down all Kubernetes deployments & statefulsets in 'incidentiq'..." -ForegroundColor Cyan
            $nsExists = kubectl get namespace incidentiq --ignore-not-found -o name
            if ($nsExists) {
                kubectl -n incidentiq scale deployment --all --replicas=0
                kubectl -n incidentiq scale statefulset --all --replicas=0
            } else {
                Write-Host "Namespace 'incidentiq' not found; skipping scale down." -ForegroundColor Yellow
            }
        }
    }

    Write-Host "Done." -ForegroundColor Green
}
finally {
    Pop-Location
}
