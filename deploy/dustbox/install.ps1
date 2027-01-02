param([ValidateSet('Startup','Logon')][string]$Mode='Startup')
$ErrorActionPreference='Stop'
$root=(Resolve-Path "$PSScriptRoot/../..").Path
$name='KIKI Gateway Dustbox'
$config="$root/bin/dustbox-host.json"
if(!(Test-Path $config)){
    $gw=@(Get-CimInstance Win32_Process -Filter "Name='kiki-beta8.exe'" | Where-Object { $_.ExecutablePath -eq "$root\bin\oci\kiki-beta8.exe" -and $_.CommandLine.Contains('-listen 127.0.0.1:19328 -local-ui -upstream http://127.0.0.1:19326 -shared-model Qwen3-8B ') })
    $bridge=@(Get-CimInstance Win32_Process -Filter "Name='python.exe'" | Where-Object {$_.CommandLine.Replace('/','\').Contains("$root\deploy\dustbox\bridge.py ")})
    if($gw.Count -ne 1 -or $bridge.Count -ne 1){throw 'Expected one running shared gateway and bridge'}
    function Get-LaunchSpec($p){
        $argsText=$p.CommandLine -replace '^("[^"]+"|\S+)\s+',''
        if($argsText -match '(token|password|secret)'){throw 'Refusing to store credentials'}
        @{exe=$p.ExecutablePath;arguments=$argsText}
    }
    @{gateway=Get-LaunchSpec $gw[0];relay=Get-LaunchSpec $bridge[0]}|ConvertTo-Json|Set-Content $config -Encoding utf8
}
$user=[Security.Principal.WindowsIdentity]::GetCurrent().Name
$action=New-ScheduledTaskAction -Execute "$env:SystemRoot\System32\WindowsPowerShell\v1.0\powershell.exe" -Argument ('-NoProfile -NonInteractive -WindowStyle Hidden -File "'+$PSScriptRoot+'\watch.ps1"') -WorkingDirectory $root
$settings=New-ScheduledTaskSettingsSet -StartWhenAvailable -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -MultipleInstances IgnoreNew -ExecutionTimeLimit ([timespan]::Zero) -RestartCount 999 -RestartInterval (New-TimeSpan -Minutes 1)
if($Mode -eq 'Startup'){
    $name+=' Boot'
    if(!([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)){throw 'Administrator approval required for boot registration'}
    $trigger=New-ScheduledTaskTrigger -AtStartup
    $principal=New-ScheduledTaskPrincipal -UserId $user -LogonType S4U -RunLevel Limited
}else{
    $trigger=New-ScheduledTaskTrigger -AtLogOn -User $user
    $principal=New-ScheduledTaskPrincipal -UserId $user -LogonType Interactive -RunLevel Limited
}
Register-ScheduledTask -TaskName $name -Action $action -Settings $settings -Trigger $trigger -Principal $principal -Description 'Supervise only the shared KIKI Gateway and Dustbox SSH bridge' -Force -ErrorAction Stop
Start-ScheduledTask -TaskName $name -ErrorAction Stop
