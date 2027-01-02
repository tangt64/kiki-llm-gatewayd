$ErrorActionPreference='Stop'
$root=(Resolve-Path "$PSScriptRoot/../..").Path
$cfg=Get-Content "$root/bin/dustbox-host.json" -Raw|ConvertFrom-Json
$log="$root/bin/dustbox-watch.log"
function Write-EventLine($message){
    if((Test-Path $log) -and (Get-Item $log).Length -gt 1048576){Move-Item $log "$log.old" -Force}
    Add-Content $log "$(Get-Date -Format o) $message"
}
$retry=@{}
$observed=@{}
Write-EventLine "watch started $PID"
while($true){
    foreach($role in 'gateway','relay'){
        try{
            $spec=$cfg.$role
            $image=[IO.Path]::GetFileName($spec.exe)
            if(($role -eq 'gateway' -and ($spec.exe -ne "$root\bin\oci\kiki-beta8.exe" -or !$spec.arguments.StartsWith('-listen 127.0.0.1:19328 -local-ui -upstream http://127.0.0.1:19326 -shared-model Qwen3-8B '))) -or ($role -eq 'relay' -and ($image -ne 'python.exe' -or !$spec.arguments.Replace('/','\').StartsWith("-u $root\deploy\dustbox\bridge.py ")) )){throw 'Invalid launch spec'}
            $active=Get-CimInstance Win32_Process -Filter "Name='$image'"|Where-Object {$_.ExecutablePath -eq $spec.exe -and $_.CommandLine.EndsWith($spec.arguments)}
            if($active){
                if($observed[$role] -ne $active[0].ProcessId){Write-EventLine "$role running $($active[0].ProcessId)";$observed[$role]=$active[0].ProcessId}
                continue
            }
            if($retry[$role] -gt (Get-Date)){continue}
            $retry[$role]=(Get-Date).AddSeconds(15)
            if($role -eq 'gateway' -and [Net.NetworkInformation.IPGlobalProperties]::GetIPGlobalProperties().GetActiveTcpListeners().Port -contains 19328){continue}
            $p=[Diagnostics.ProcessStartInfo]::new($spec.exe,$spec.arguments)
            $p.UseShellExecute=$false
            $p.CreateNoWindow=$true
            $p.WorkingDirectory=$root
            if($role -eq 'gateway'){
                foreach($key in 'KIKI_API_TOKEN','KIKI_WORKER_TOKEN'){
                    $bytes=New-Object byte[] 32
                    $rng=[Security.Cryptography.RandomNumberGenerator]::Create()
                    try{$rng.GetBytes($bytes)}finally{$rng.Dispose()}
                    $p.EnvironmentVariables[$key]=[Convert]::ToBase64String($bytes)
                }
            }
            $child=[Diagnostics.Process]::Start($p)
            Write-EventLine "$role started $($child.Id)"
            $child.Dispose()
        }catch{Write-EventLine "$role error $($_.Exception.GetType().Name) $($_.InvocationInfo.ScriptLineNumber)"}
    }
    Start-Sleep 4
}
