$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue"
$env:GOTOOLCHAIN = "go1.23.5"

$repo = Split-Path -Parent $PSScriptRoot
$core = Join-Path $PSScriptRoot "core"
$desktop = Join-Path $PSScriptRoot "desktop"
$backendResource = Join-Path $desktop "src\main\resources\backend"
$dist = Join-Path $PSScriptRoot "dist"
$go = (Get-Command go.exe -ErrorAction Stop).Source
$gradle = Join-Path $repo "gradlew.bat"

New-Item -ItemType Directory -Force $backendResource | Out-Null
New-Item -ItemType Directory -Force $dist | Out-Null

Copy-Item (Join-Path $repo "app\src\main\assets\preset\default_filters.json") (Join-Path $core "assets\default_filters.json") -Force
Copy-Item (Join-Path $repo "rules\browser_rules.json") (Join-Path $core "assets\browser_rules.json") -Force
Copy-Item (Join-Path $repo "app\src\main\assets\https_passthrough.txt") (Join-Path $core "assets\https_passthrough.txt") -Force
foreach ($name in @("adblock_cosmetic.css", "adguard_scriptlets.js", "youtube_sanitizer.js")) {
    Copy-Item (Join-Path $repo "app\src\main\assets\browser\$name") (Join-Path $core "assets\$name") -Force
}

Push-Location $core
& $go test ./...
if ($LASTEXITCODE -ne 0) { Pop-Location; exit $LASTEXITCODE }
& $go build -trimpath -ldflags "-H=windowsgui" -o (Join-Path $backendResource "BlockAdsCore.exe") .\cmd\blockadscore
if ($LASTEXITCODE -ne 0) { Pop-Location; exit $LASTEXITCODE }
Pop-Location

& $gradle --no-daemon -p $desktop clean test createDistributable packageExe
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

$installer = Get-ChildItem (Join-Path $desktop "build\compose\binaries\main\exe") -Filter "*.exe" | Select-Object -First 1
if (-not $installer) { throw "Compose installer was not produced" }
$setupOut = Join-Path $dist "BlockAds-Windows-Setup-v2.0.0.exe"
Copy-Item $installer.FullName $setupOut -Force

$appDir = Join-Path $desktop "build\compose\binaries\main\app\BlockAds"
if (-not (Test-Path $appDir)) { throw "Compose portable app image was not produced" }
$portableOut = Join-Path $dist "BlockAds-Windows-Portable-v2.0.0.zip"
Compress-Archive -Path (Join-Path $appDir "*") -DestinationPath $portableOut -CompressionLevel Optimal -Force

Write-Host "Built:"
Get-Item $setupOut, $portableOut | Select-Object Name, Length, LastWriteTime
Write-Host "SHA256:"
Get-FileHash $setupOut, $portableOut -Algorithm SHA256 | Select-Object Path, Hash
