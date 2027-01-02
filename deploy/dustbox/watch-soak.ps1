param([Parameter(Mandatory)][string]$Run)
$ErrorActionPreference='Stop'
$runDirectory=(Resolve-Path -LiteralPath $Run).Path
$repo=(Resolve-Path "$PSScriptRoot/../..").Path
$record=Get-Content "$runDirectory/run.json" -Raw | ConvertFrom-Json -DateKind String
$ends=[DateTimeOffset]::Parse($record.ends)
$log="$runDirectory/monitor.ndjson"
function Read-Samples {
    if(Test-Path "$runDirectory/samples.ndjson"){
        foreach($line in Get-Content "$runDirectory/samples.ndjson"){
            try {$line | ConvertFrom-Json -DateKind String -ErrorAction Stop} catch { }
        }
    }
}
function Write-MonitorEvent([string]$state,[hashtable]$fields){
    @{state=$state;at=[DateTimeOffset]::UtcNow.ToString('o');data=$fields} |
        ConvertTo-Json -Depth 6 -Compress | Add-Content $log -Encoding utf8
}
do {
    $rows=@(Read-Samples)
    $now=[DateTimeOffset]::UtcNow
    $alive=$null -ne (Get-Process -Id $record.pid -ErrorAction SilentlyContinue)
    $last=$rows | Select-Object -Last 1
    $state=if(Test-Path "$runDirectory/complete.json"){'complete'}elseif(!$alive){'runner_missing'}elseif($last -and ($now-[DateTimeOffset]::Parse($last.at)).TotalMinutes -gt 8){'stale'}else{'collecting'}
    Write-MonitorEvent $state @{samples=$rows.Count;successful=@($rows | Where-Object ok -eq $true).Count;runnerAlive=$alive}
    if($state -eq 'complete' -or !$alive -or $now -gt $ends.AddMinutes(5)){break}
    Start-Sleep -Seconds 60
} while($true)
if($state -ne 'complete'){
    Write-MonitorEvent 'unverified' @{reason='Completion marker absent';samples=$rows.Count}
    exit 1
}
$summary=Get-Content "$runDirectory/summary.json" -Raw | ConvertFrom-Json -DateKind String
$attempted=[int]$summary.passed + [int]$summary.failed
$missed=@($rows | Where-Object missed -eq $true).Count
$passed=@($rows | Where-Object ok -eq $true).Count
$expectedFailure=$rows.Count-$passed-$missed
$countsOk=$rows.Count -eq $record.samples -and $passed -eq $summary.passed -and $expectedFailure -eq $summary.failed -and $missed -eq $summary.missed
$invariant=[Globalization.CultureInfo]::InvariantCulture
function Number-Text($value,[int]$digits){([double]$value).ToString("F$digits",$invariant)}
$failureRate=if($attempted){(Number-Text ($summary.failed*100/$attempted) 2)+'%'}else{'—'}
function Metric-Text($metric,[int]$digits,[string]$first,[string]$second,[string]$third){
    if(!$metric){return '—'}
    (@($metric.$first,$metric.$second,$metric.$third) | ForEach-Object {Number-Text $_ $digits}) -join ' / '
}
$expected=@(
    "$($record.samples) / $attempted / $($summary.passed) / $($summary.missed)",
    "$($summary.failed) / $failureRate",
    (Metric-Text $summary.ttft 0 'p50' 'p95' 'max'),
    (Metric-Text $summary.rate 2 'p50' 'p95' 'max'),
    (Metric-Text $summary.free 0 'min' 'p50' 'max'),
    (Metric-Text $summary.modelMemory 0 'min' 'p50' 'max')
)
$results=@{}
$runName=Split-Path -Leaf $runDirectory
$pattern='(?s)<!-- dustbox-soak:'+ [regex]::Escape($runName)+':start -->(.*?)<!-- dustbox-soak:'+ [regex]::Escape($runName)+':end -->'
foreach($name in 'PROGRESS.md','PROGRESS.en.md'){
    $document=Get-Content (Join-Path $repo $name) -Raw
    $section=[regex]::Match($document,$pattern)
    $body=$section.Groups[1].Value
    $missing=@($expected | Where-Object {!$body.Contains($_)})
    $missingEvents=@($summary.events | Where-Object {
        $status=if($_.online){'online'}else{'offline'}
        !$body.Contains(('`{0}` · {1} · {2}' -f $_.at,$_.component,$status))
    })
    $results[$name]=@{ok=($section.Success -and $missing.Count -eq 0 -and $missingEvents.Count -eq 0);missingMetrics=$missing;missingEvents=$missingEvents.Count}
}
$verification=@{
    verifiedAt=[DateTimeOffset]::UtcNow.ToString('o'); countsMatch=$countsOk
    reports=$results; samples=$rows.Count; summary=$summary; failureRate=$failureRate
    ok=($countsOk -and $results['PROGRESS.md'].ok -and $results['PROGRESS.en.md'].ok)
}
$verification | ConvertTo-Json -Depth 12 | Set-Content "$runDirectory/verification.json" -Encoding utf8
Write-MonitorEvent 'verified' @{ok=$verification.ok}
if(!$verification.ok){exit 1}
