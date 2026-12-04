param(
    [string]$ApiUrl = "http://localhost:8080",
    [string]$AiEngineUrl = "http://localhost:8000"
)

$env:API_URL = $ApiUrl
$env:AI_ENGINE_URL = $AiEngineUrl
python (Join-Path $PSScriptRoot "seed.py")
