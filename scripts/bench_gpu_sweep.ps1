param(
    [Parameter(Mandatory)][string]$Model,
    [Parameter(Mandatory)][string]$OutputDirectory,
    [ValidateRange(1, 1440)][int]$WaitMinutes = 15
)

$ErrorActionPreference = 'Stop'
$Model = (Resolve-Path -LiteralPath $Model).Path
$runner = Join-Path $PSScriptRoot 'bench_local.py'

function Get-GpuAvailableMiB {
    $reported = nvidia-smi.exe --query-gpu=memory.free --format=csv,noheader,nounits
    if ($LASTEXITCODE -ne 0) { throw 'nvidia-smi failed' }
    $device = llama-server.exe --list-devices | Select-String 'Vulkan0:.*\((\d+) MiB, (\d+) MiB free\)'
    if ($LASTEXITCODE -ne 0 -or !$device) { throw 'Vulkan0 memory query failed' }
    [Math]::Min([int]($reported | Select-Object -First 1), [int]$device.Matches[0].Groups[2].Value)
}

$deadline = (Get-Date).AddMinutes($WaitMinutes)
function Wait-GpuAvailable {
    param([int]$RequiredMiB)
    $stable = 0
    do {
        $available = Get-GpuAvailableMiB
        if ($available -ge $RequiredMiB) { $stable++ } else { $stable = 0 }
        if ($stable -ge 2) { return }
        if ((Get-Date) -ge $deadline) {
            throw "GPU wait timed out. Available: $available MiB. Needed: $RequiredMiB MiB."
        }
        Start-Sleep -Seconds 5
    } while ($true)
}

Write-Output 'Waiting for 6,144 MiB free VRAM before the full comparison.'
Wait-GpuAvailable -RequiredMiB 6144
New-Item -ItemType Directory -Path $OutputDirectory | Out-Null

$runs = @(
    @{ Name = 'cpu'; Mode = 'cpu'; Layers = 0; MiB = 0 }
    @{ Name = 'gpu-09'; Mode = 'hybrid'; Layers = 9; MiB = 1600 }
    @{ Name = 'gpu-18'; Mode = 'hybrid'; Layers = 18; MiB = 2800 }
    @{ Name = 'gpu-27'; Mode = 'hybrid'; Layers = 27; MiB = 4000 }
    @{ Name = 'gpu-36'; Mode = 'hybrid'; Layers = 36; MiB = 5300 }
    @{ Name = 'gpu-full'; Mode = 'gpu'; Layers = 0; MiB = 6144 }
)

foreach ($run in $runs) {
    if ($run.MiB) { Wait-GpuAvailable -RequiredMiB $run.MiB }
    $outputFile = Join-Path $OutputDirectory "$($run.Name).json"
    $benchArgs = @('-B', $runner, $Model, $run.Mode, '--repeats', '2', '--out', $outputFile)
    if ($run.Layers) { $benchArgs += @('--gpu-layers', [string]$run.Layers) }
    python.exe @benchArgs
    if ($LASTEXITCODE -ne 0) { throw "Benchmark failed: $($run.Name)" }
}

function Get-PairMedian {
    param([double[]]$Values)
    if ($Values.Count -ne 2) { throw 'Expected two samples' }
    [Math]::Round(($Values[0] + $Values[1]) / 2, 3)
}

$summary = foreach ($run in $runs) {
    $record = Get-Content -Raw -LiteralPath (Join-Path $OutputDirectory "$($run.Name).json") | ConvertFrom-Json
    $short = @($record.samples | Where-Object prompt -eq short)
    $long = @($record.samples | Where-Object prompt -eq long)
    [pscustomobject]@{
        Configuration = $run.Name
        ShortFirstTextSeconds = Get-PairMedian -Values $short.ttft_s
        ShortTokensPerSecond = Get-PairMedian -Values $short.decode_tps
        LongFirstTextSeconds = Get-PairMedian -Values $long.ttft_s
        LongTokensPerSecond = Get-PairMedian -Values $long.decode_tps
    }
}
$summary | Export-Csv -NoTypeInformation -LiteralPath (Join-Path $OutputDirectory 'comparison.csv')
$summary | Format-Table -AutoSize
