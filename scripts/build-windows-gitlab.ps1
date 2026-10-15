#requires -Version 5.1
$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue"
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
$repo = Split-Path -Parent $PSScriptRoot
Set-Location $repo

$jdk = @(Get-ChildItem "C:\Program Files\Eclipse Adoptium" -Directory -Filter "jdk-21*" -ErrorAction SilentlyContinue | Sort-Object Name -Descending)
if ($jdk.Count -eq 0) {
    & choco.exe install temurin21 -y --no-progress
    if ($LASTEXITCODE -notin @(0, 3010)) { throw "JDK 21 installation failed." }
    $jdk = @(Get-ChildItem "C:\Program Files\Eclipse Adoptium" -Directory -Filter "jdk-21*" | Sort-Object Name -Descending)
}
if ($jdk.Count -eq 0) { throw "JDK 21 was not found." }
$env:JAVA_HOME = $jdk[0].FullName
$env:PATH = "$(Join-Path $env:JAVA_HOME 'bin');$env:PATH"

$goRelease = @(Invoke-RestMethod -Uri "https://go.dev/dl/?mode=json&include=all") | Where-Object { $_.version -eq "go1.23.5" } | Select-Object -First 1
$goFile = $goRelease.files | Where-Object { $_.filename -eq "go1.23.5.windows-amd64.zip" } | Select-Object -First 1
if (-not $goFile) { throw "Go 1.23.5 download metadata was not found." }
$goZip = Join-Path $env:TEMP "blockads-go.zip"
Invoke-WebRequest -UseBasicParsing -Uri ("https://go.dev/dl/" + $goFile.filename) -OutFile $goZip
if ((Get-FileHash -LiteralPath $goZip -Algorithm SHA256).Hash -ine $goFile.sha256) { throw "Go archive checksum mismatch." }
$goDir = Join-Path $env:TEMP "blockads-go"
Expand-Archive -LiteralPath $goZip -DestinationPath $goDir -Force
$env:GOROOT = Join-Path $goDir "go"
$env:PATH = "$(Join-Path $env:GOROOT 'bin');$env:PATH"
$env:GOTOOLCHAIN = "auto"

if (-not (Get-Command candle.exe -ErrorAction SilentlyContinue)) {
    & choco.exe install wixtoolset --version=3.14.1.20250415 -y --no-progress
    if ($LASTEXITCODE -notin @(0, 3010)) { throw "WiX installation failed." }
}
$wix = @(Get-ChildItem "${env:ProgramFiles(x86)}\WiX Toolset*" -Directory -ErrorAction SilentlyContinue | Sort-Object Name -Descending)
if ($wix.Count -gt 0) { $env:PATH = "$(Join-Path $wix[0].FullName 'bin');$env:PATH" }
if (-not (Get-Command candle.exe -ErrorAction SilentlyContinue)) { throw "WiX candle.exe was not found." }
& (Join-Path $repo "windows\build.ps1")
if ($LASTEXITCODE -ne 0) { throw "BlockAds Windows build failed." }
