$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue"
$env:GOTOOLCHAIN = "go1.26.11"

$repo = Split-Path -Parent $PSScriptRoot
$core = Join-Path $PSScriptRoot "core"
$desktop = Join-Path $PSScriptRoot "desktop"
$resources = Join-Path $desktop "src\main\resources"
$backendResource = Join-Path $resources "backend"
$dist = Join-Path $PSScriptRoot "dist"
$go = (Get-Command go.exe -ErrorAction Stop).Source
$gradle = Join-Path $repo "gradlew.bat"
$versions = Get-Content -Raw -LiteralPath (Join-Path $resources "blockads-version.properties") | ConvertFrom-StringData
$version = $versions.version
if ($version -notmatch '^\d+\.\d+\.\d+$') { throw "Invalid BlockAds Windows version: $version" }

New-Item -ItemType Directory -Force $backendResource | Out-Null
New-Item -ItemType Directory -Force $dist | Out-Null

& $go -C $core test ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
& $go -C $core build -trimpath -ldflags "-H=windowsgui -X=github.com/ltseverydayyou/blockads-windows-core.buildVersion=$version" -o (Join-Path $backendResource "BlockAdsCore.exe") .\cmd\blockadscore
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

& $gradle --no-daemon -p $desktop clean test createDistributable packageExe
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

$installer = Join-Path $desktop "build\compose\binaries\main\exe\BlockAds-$version.exe"
if (-not (Test-Path -LiteralPath $installer)) { throw "Compose installer was not produced" }
$setupOut = Join-Path $dist "BlockAds-Windows-Setup-v$version.exe"
# Embed the standard jpackage wizard in the native preflight bootstrap.
$payload = Join-Path $core "cmd\blockadssetup\payload.exe"
Copy-Item -LiteralPath $installer -Destination $payload -Force
try {
    & $go -C $core build -tags installer_payload -trimpath -ldflags "-H=windowsgui -X main.version=$version" -o $setupOut .\cmd\blockadssetup
    if ($LASTEXITCODE -ne 0) { throw "Setup bootstrap build failed" }
} finally {
    Remove-Item -LiteralPath $payload -Force -ErrorAction SilentlyContinue
}

$appDir = Join-Path $desktop "build\compose\binaries\main\app\BlockAds"
if (-not (Test-Path -LiteralPath $appDir)) { throw "Compose portable app image was not produced" }
$portableOut = Join-Path $dist "BlockAds-Windows-Portable-v$version.zip"
Compress-Archive -Path (Join-Path $appDir "*") -DestinationPath $portableOut -CompressionLevel Optimal -Force

# Generate both public integrity sidecars directly from the final bytes.
foreach ($artifact in @($setupOut, $portableOut)) {
    $file = Get-Item -LiteralPath $artifact
    $digest = (Get-FileHash -LiteralPath $file.FullName -Algorithm SHA256).Hash.ToLowerInvariant()
    $utf8 = [Text.UTF8Encoding]::new($false)
    [IO.File]::WriteAllText($file.FullName + ".sha256", "$digest  $($file.Name)" + [Environment]::NewLine, $utf8)
    $info = [ordered]@{ schema = 1; name = $file.Name; digest = "sha256:$digest"; size = $file.Length }
    [IO.File]::WriteAllText($file.FullName + ".json", ($info | ConvertTo-Json) + [Environment]::NewLine, $utf8)
}

Write-Host "Built:"
Get-Item $setupOut, $portableOut | Select-Object Name, Length, LastWriteTime
Write-Host "SHA256:"
Get-FileHash $setupOut, $portableOut -Algorithm SHA256 | Select-Object Path, Hash
