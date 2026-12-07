# Runs inside the Windows 11 VM, in the signed-in user's session (oem/watch.cmd starts it): checks the reqfire.exe
# found in the shared folder and writes result.json, window.png and explorer.png back to it.
$ErrorActionPreference = 'Continue'
$share = '\\host.lan\Data'
$work = Join-Path $env:TEMP 'reqfire-qa'
Get-Process reqfire -ErrorAction SilentlyContinue | Stop-Process -Force # one left by an earlier check would hold the file
Remove-Item -Recurse -Force $work -ErrorAction SilentlyContinue
New-Item -ItemType Directory $work | Out-Null
Copy-Item "$share\reqfire.exe" $work
Set-Location $work
$exe = "$work\reqfire.exe"
$env:REQFIRE_DATA_DIR = "$work\data"
Add-Type -AssemblyName System.Windows.Forms, System.Drawing

$checks = [ordered]@{}
function Check($name, [scriptblock]$body) {
    try { $r = & $body } catch { $r = @{ ok = $false; detail = "$_" } }
    $checks[$name] = [ordered]@{ ok = [bool]$r.ok; detail = "$($r.detail)" }
}
function Shot($file) {
    $b = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
    $bmp = New-Object System.Drawing.Bitmap $b.Width, $b.Height
    $g = [System.Drawing.Graphics]::FromImage($bmp)
    $g.CopyFromScreen($b.Location, [System.Drawing.Point]::Empty, $b.Size)
    $bmp.Save("$share\$file", [System.Drawing.Imaging.ImageFormat]::Png)
    $g.Dispose(); $bmp.Dispose()
}
# the reqfire process that owns the window titled "Reqfire", waiting up to $seconds for it
function Window($seconds) {
    for ($i = 0; $i -lt $seconds * 4; $i++) {
        $p = Get-Process reqfire -ErrorAction SilentlyContinue | Where-Object { $_.MainWindowTitle -eq 'Reqfire' } | Select-Object -First 1
        if ($p) { return $p }
        Start-Sleep -Milliseconds 250
    }
}
function CloseWindow($p) {
    [void]$p.CloseMainWindow()
    if (-not $p.WaitForExit(15000)) { Stop-Process $p -Force; return $false }
    return $true
}

Check 'version' {
    $o = & $exe version 2>&1
    @{ ok = ($LASTEXITCODE -eq 0 -and "$o" -match 'windows/amd64'); detail = "$o" }
}

Check 'paths' {
    $o = (& $exe version --paths 2>&1) -join ' | '
    @{ ok = ($LASTEXITCODE -eq 0 -and $o -match 'reqfire-qa'); detail = $o }
}

Check 'desktop --self-test' {
    $o = (& $exe desktop --self-test 2>&1) -join ' | '
    @{ ok = ($LASTEXITCODE -eq 0); detail = "exit $LASTEXITCODE $o" }
}

# a run that fails its criteria ends with exit code 2, which a GUI-subsystem program would not hand to the shell
Check 'run exit code 2' {
    $mock = Start-Process $exe -ArgumentList 'mock', '--addr', '127.0.0.1:19090' -PassThru -WindowStyle Hidden
    Start-Sleep 2
    & $exe target add 127.0.0.1 | Out-Null
    $o = (& $exe run --url http://127.0.0.1:19090/x --agents 2 --duration 5s --slo-p95 1ms 2>&1) | Select-Object -Last 2
    $code = $LASTEXITCODE
    Stop-Process $mock -Force
    @{ ok = ($code -eq 2); detail = "exit $code $($o -join ' | ')" }
}

# started from a terminal (it shares this script's console): the window opens, shows the console, and closes when
# asked to
Check 'window from a terminal' {
    $p0 = Start-Process $exe -ArgumentList 'desktop' -PassThru -NoNewWindow
    $p = Window 30
    if (-not $p) { Stop-Process $p0 -Force -ErrorAction SilentlyContinue; return @{ ok = $false; detail = 'no window titled Reqfire after 30 s' } }
    Start-Sleep 6
    Shot 'window.png'
    $closed = CloseWindow $p
    @{ ok = $closed; detail = "window opened; closed on request: $closed" }
}

# started by Explorer, as a double click starts it (no arguments, a console of its own, and not this script's
# environment: it uses the per-user data folder): the window opens and the console goes away. The console host is a
# child of the process for as long as its console exists.
Check 'window from Explorer' {
    $t0 = Get-Date
    Start-Process explorer.exe -ArgumentList $exe
    $first = $null; $last = $null; $p = $null
    for ($i = 0; $i -lt 600 -and -not $p; $i++) {
        $r = Get-Process reqfire -ErrorAction SilentlyContinue | Select-Object -First 1
        if ($r) {
            $host1 = Get-CimInstance Win32_Process -Filter "ParentProcessId=$($r.Id)" | Where-Object { $_.Name -match 'conhost|OpenConsole' }
            if ($host1) { if (-not $first) { $first = Get-Date }; $last = Get-Date }
            if ($r.MainWindowTitle -eq 'Reqfire') { $p = $r }
        }
        Start-Sleep -Milliseconds 20
    }
    if (-not $p) {
        Get-Process reqfire -ErrorAction SilentlyContinue | Stop-Process -Force
        return @{ ok = $false; detail = 'no window titled Reqfire' }
    }
    $open = [int]((Get-Date) - $t0).TotalMilliseconds
    Start-Sleep 6
    Shot 'explorer.png'
    $parent = (Get-Process -Id (Get-CimInstance Win32_Process -Filter "ProcessId=$($p.Id)").ParentProcessId -ErrorAction SilentlyContinue).Name
    $left = @(Get-CimInstance Win32_Process -Filter "ParentProcessId=$($p.Id)" | Where-Object { $_.Name -match 'conhost|OpenConsole' }).Count
    $flash = if ($first) { [int]($last - $first).TotalMilliseconds } else { 0 }
    $closed = CloseWindow $p
    @{ ok = ($left -eq 0 -and $closed -and $parent -eq 'explorer'); detail = "started by: $parent; console hosts left: $left; console seen for about $flash ms; window after about $open ms; closed on request: $closed" }
}

$os = (Get-CimInstance Win32_OperatingSystem)
[ordered]@{
    windows = "$($os.Caption) $($os.Version)"
    checks  = $checks
} | ConvertTo-Json -Depth 4 | Set-Content -Encoding UTF8 "$share\result.json"
