#Requires -Version 7.4
# Starts only the gateway. The model server remains independently managed.
param(
    [string]$Gateway = (Join-Path $PSScriptRoot 'kiki-gatewayd.exe'),
    [string]$State = '.\bin\shared',
    [string]$Report = '.\bin\cuda-report\cuda.json',
    [string]$ServerLog,
    [string]$GGUF,
    [ValidateRange(1,65535)][int]$Port = 19328
)
$ErrorActionPreference = 'Stop'
$upstream = 'http://127.0.0.1:19326'
$headers = @{}
if ($env:KIKI_UPSTREAM_TOKEN) { $headers.Authorization = "Bearer $env:KIKI_UPSTREAM_TOKEN" }
foreach ($path in '/health','/v1/models') {
    $result = Invoke-RestMethod "$upstream$path" -Headers $headers -TimeoutSec 5 -MaximumRedirection 0 -NoProxy
    if ($path -eq '/health' -and $result.status -ne 'ok') { throw 'Shared server is not ready' }
    if ($path -eq '/v1/models' -and $result.data.id -cnotcontains 'Qwen3-8B') { throw 'Shared model unavailable' }
}
$binary = (Resolve-Path -LiteralPath $Gateway).Path
$root = (New-Item -ItemType Directory -Path $State -Force).FullName
$sample = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Report)
$bind = "127.0.0.1:$Port"
$secrets = @{}
foreach ($key in 'KIKI_WORKER_TOKEN','KIKI_API_TOKEN') {
    $secrets[$key] = [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(32))
}
$arguments = "-listen $bind -local-ui -upstream $upstream -shared-model Qwen3-8B -shared-inspect -cuda-report `"$sample`""
if ($ServerLog) { $arguments += ' -shared-log "' + (Resolve-Path -LiteralPath $ServerLog).Path + '"' }
if ($GGUF) { $arguments += ' -shared-gguf "' + (Resolve-Path -LiteralPath $GGUF).Path + '"' }
$process = Start-Process -WindowStyle Hidden -FilePath $binary -ArgumentList $arguments -Environment $secrets -WorkingDirectory $root -RedirectStandardError "$root\gateway-$Port.log" -PassThru
for ($i=0; $i -lt 30; $i++) {
    Start-Sleep -Milliseconds 250
    if ($process.HasExited) { throw "Gateway exited. Check $root\gateway-$Port.log" }
    try {
        $ui = Invoke-RestMethod "http://$bind/internal/ui/shared" -NoProxy -TimeoutSec 5 -Headers @{Authorization="Bearer $($secrets.KIKI_WORKER_TOKEN)"}
        if ($ui.model -eq 'Qwen3-8B') { Write-Output "PID $($process.Id) http://$bind/#/chat"; return }
    } catch { if ($i -eq 29) { throw } }
}
throw 'Shared mode not active'
