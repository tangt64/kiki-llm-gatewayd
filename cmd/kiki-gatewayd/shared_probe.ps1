# Read-only probe. The gateway supplies a numeric loopback port, never a command.
$ErrorActionPreference = 'Stop'
$port = [int]$env:KIKI_PROBE_PORT
$listener = @(Get-NetTCPConnection -LocalAddress 127.0.0.1 -LocalPort $port -State Listen)
if ($listener.Count -ne 1) { exit 1 }
$owner = $listener[0].OwningProcess
$server = Get-Process -Id $owner
if ($server.ProcessName -ne 'llama-server') { exit 1 }
$modules = @($server.Modules | ForEach-Object ModuleName)
if ($modules -notcontains 'ggml.dll') { exit 1 }
$row = @{
    pid = $owner
    started = ([DateTimeOffset]$server.StartTime).ToUnixTimeMilliseconds()
    vulkan = $modules -contains 'ggml-vulkan.dll'
    cuda = $modules -contains 'ggml-cuda.dll'
    cpu = [bool]($modules -like 'ggml-cpu*.dll')
    cpu_ms = [long]$server.TotalProcessorTime.TotalMilliseconds
}
try {
    $filter = "Name LIKE 'pid_" + $owner + "_%'"
    $memory = @(Get-CimInstance Win32_PerfRawData_GPUPerformanceCounters_GPUProcessMemory -Filter $filter |
        Where-Object { $_.Name.StartsWith("pid_" + $owner + "_") })
    if ($memory.Count -gt 0) {
        $row.dedicated_mib = [math]::Round(($memory | Measure-Object DedicatedUsage -Sum).Sum / 1MB)
        $row.shared_mib = [math]::Round(($memory | Measure-Object SharedUsage -Sum).Sum / 1MB)
    }
    $engines = @(Get-CimInstance Win32_PerfRawData_GPUPerformanceCounters_GPUEngine -Filter $filter |
        Where-Object { $_.Name.StartsWith("pid_" + $owner + "_") -and $_.Name -match '_engtype_(3D|Compute)' })
    if ($engines.Count -gt 0) {
        $row.gpu_ms = [long](($engines | Measure-Object RunningTime -Sum).Sum / 10000)
    }
} catch { } # A missing performance counter is not a zero measurement.
if ($server.HasExited) { exit 1 }
$row | ConvertTo-Json -Compress
