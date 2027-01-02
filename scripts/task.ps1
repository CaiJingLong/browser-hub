param([ValidateSet('install','status','uninstall')][string]$Action = 'status')
$ErrorActionPreference = 'Stop'
$identity = [Security.Principal.WindowsIdentity]::GetCurrent()
$name = "BrowserHub-$($identity.User.Value)"
$dir = Join-Path $env:LOCALAPPDATA 'BrowserHub'
$exe = Join-Path $dir 'bh.exe'
$source = Join-Path $PSScriptRoot '..\bin\bh.exe'
$job = Get-ScheduledTask -TaskName $name -ErrorAction SilentlyContinue
if ($Action -eq 'status') {
    if (!$job) { throw 'Browser Hub task is not installed' }
    $job | Select-Object TaskName, State
    & $exe list
    exit $LASTEXITCODE
}
if ($Action -eq 'install' -and !(Test-Path -LiteralPath $source)) {
    throw 'Build bin\bh.exe first'
}
if ($job) {
    if ($job.Actions[0].Execute -ne $exe) { throw "Unexpected task owner for $name" }
    if ($job.State -eq 'Running') {
        & $exe shutdown
        if ($LASTEXITCODE -ne 0) { throw 'Cannot stop the existing service gracefully' }
        for ($i = 0; $i -lt 100; $i++) {
            if ((Get-ScheduledTask -TaskName $name).State -ne 'Running') { break }
            Start-Sleep -Milliseconds 400
        }
        if ((Get-ScheduledTask -TaskName $name).State -eq 'Running') { throw 'Service still stopping' }
    }
    Unregister-ScheduledTask -TaskName $name -Confirm:$false
}
if ($Action -eq 'uninstall') {
    if (Test-Path -LiteralPath $exe) { Remove-Item -LiteralPath $exe }
    $extDir = Join-Path $dir 'extension'
    if (Test-Path -LiteralPath $extDir) { Remove-Item -LiteralPath $extDir -Recurse -Force }
    Write-Output 'Service removed. Browser profiles retained.'
    exit 0
}
New-Item -ItemType Directory -Path $dir -Force | Out-Null
Copy-Item -LiteralPath $source -Destination $exe -Force
$extSource = Join-Path $PSScriptRoot '..\extension'
if (Test-Path -LiteralPath $extSource) {
    $extTarget = Join-Path $dir 'extension'
    if (Test-Path -LiteralPath $extTarget) { Remove-Item -LiteralPath $extTarget -Recurse -Force }
    Copy-Item -LiteralPath $extSource -Destination $extTarget -Recurse -Force
}
$principal = New-ScheduledTaskPrincipal -UserId $identity.Name -LogonType Interactive -RunLevel Limited
$trigger = New-ScheduledTaskTrigger -AtLogOn -User $identity.Name
$run = New-ScheduledTaskAction -Execute $exe -Argument 'serve' -WorkingDirectory $dir
$settings = New-ScheduledTaskSettingsSet -ExecutionTimeLimit ([TimeSpan]::Zero) -MultipleInstances IgnoreNew -RestartCount 3 -RestartInterval (New-TimeSpan -Minutes 1) -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries
Register-ScheduledTask -TaskName $name -Action $run -Trigger $trigger -Principal $principal -Settings $settings | Out-Null
Start-ScheduledTask -TaskName $name
for ($i = 0; $i -lt 30; $i++) {
    Start-Sleep -Milliseconds 350
    & $exe list 2>$null | Out-Null
    if ($LASTEXITCODE -eq 0) {
        Write-Output "Browser Hub ready at $exe"
        exit 0
    }
}
throw "Service did not respond. Inspect scheduled task $name"
