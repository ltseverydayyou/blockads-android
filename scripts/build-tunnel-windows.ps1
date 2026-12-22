$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$env:GOTOOLCHAIN = 'go1.26.11'
$repo = Split-Path -Parent $PSScriptRoot
if (-not $env:ANDROID_HOME) { $env:ANDROID_HOME = Join-Path $env:LOCALAPPDATA 'Android\Sdk' }
if (-not (Test-Path $env:ANDROID_HOME)) { throw 'Android SDK was not found.' }
if (-not $env:ANDROID_NDK_HOME) {
    $ndk = Get-ChildItem (Join-Path $env:ANDROID_HOME 'ndk') -Directory | Sort-Object { [version]$_.Name } -Descending | Select-Object -First 1
    if (-not $ndk) { throw 'Install the Android NDK before building the tunnel.' }
    $env:ANDROID_NDK_HOME = $ndk.FullName
}
if (-not $env:JAVA_HOME) {
    $jdk = Get-ChildItem 'C:\Program Files\Eclipse Adoptium' -Directory -Filter 'jdk-21*' | Sort-Object Name -Descending | Select-Object -First 1
    if (-not $jdk) { throw 'JDK 21 was not found.' }
    $env:JAVA_HOME = $jdk.FullName
}
$tools = Join-Path $env:LOCALAPPDATA 'BlockAdsBuildTools\bin'
New-Item -ItemType Directory -Force $tools | Out-Null
$env:GOBIN = $tools
$env:PATH = "$tools;$(Join-Path $env:JAVA_HOME 'bin');$env:PATH"
$env:GOFLAGS = '-buildvcs=false'
$gomobile = Join-Path $tools 'gomobile.exe'
if (-not (Test-Path $gomobile)) {
    & go install github.com/sagernet/gomobile/cmd/gomobile@v0.1.12
    if ($LASTEXITCODE -ne 0) { throw 'gomobile installation failed.' }
}
function Invoke-Mobile([string] $command) {
    $start = New-Object System.Diagnostics.ProcessStartInfo
    $start.FileName = $gomobile
    $start.Arguments = $command
    $start.WorkingDirectory = (Get-Location).Path
    $start.UseShellExecute = $false
    $start.CreateNoWindow = $true
    $start.EnvironmentVariables.Clear()
    foreach ($entry in [Environment]::GetEnvironmentVariables().GetEnumerator()) {
        if (-not $entry.Key.StartsWith('=')) { $start.EnvironmentVariables[$entry.Key] = $entry.Value }
    }
    $child = [Diagnostics.Process]::Start($start)
    $child.WaitForExit()
    $code = $child.ExitCode
    $child.Dispose()
    if ($code -ne 0) { throw "gomobile exited with code $code" }
}
Invoke-Mobile 'init'
$outDir = Join-Path $repo 'build\tunnel'
New-Item -ItemType Directory -Force $outDir | Out-Null
Push-Location (Join-Path $repo 'tunnel')
try {
    $bindArgs = 'bind -target=android -androidapi 24 -trimpath "-ldflags=-s -w -buildid= -extldflags=-Wl,-z,max-page-size=16384" -o "' + (Join-Path $outDir 'tunnel.aar') + '" github.com/nqmgaming/blockads-tunnel'
    Invoke-Mobile $bindArgs
} finally { Pop-Location }
Get-FileHash (Join-Path $outDir 'tunnel.aar') -Algorithm SHA256 | Format-List
