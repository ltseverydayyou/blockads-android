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

& $gradle --no-daemon -p $desktop clean test createDistributable unzipWix
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

$appDir = Join-Path $desktop "build\compose\binaries\main\app\BlockAds"
if (-not (Test-Path -LiteralPath $appDir)) { throw "Compose portable app image was not produced" }
$setupOut = Join-Path $dist "BlockAds-Windows-Setup-v$version.exe"

# A rebuilt package must have a fresh ProductCode even when its visible
# version is unchanged. Keep the existing UpgradeCode and let MSI perform
# an equal-version major upgrade in one rollback-capable transaction.
# Generate the minimal override from the pinned JDK's own WiX template.
$jdk = $env:JAVA_HOME
if (-not $jdk) { throw "JAVA_HOME must point to the packaging JDK" }
$wix = Join-Path $desktop "build\wix311"
if (-not (Test-Path (Join-Path $wix "candle.exe"))) { throw "WiX was not prepared" }
$env:Path = "$wix;$env:Path"
$work = Join-Path ([IO.Path]::GetTempPath()) ("BlockAds-msi-" + [Guid]::NewGuid().ToString("N"))
$payload = Join-Path $core "cmd\blockadssetup\payload.msi"
try {
    $templateDir = Join-Path $work "jdk"
    $resource = Join-Path $work "resource"
    $msiOut = Join-Path $work "out"
    New-Item -ItemType Directory -Force $resource,$msiOut | Out-Null
    & (Join-Path $jdk "bin\jmod.exe") extract --dir $templateDir (Join-Path $jdk "jmods\jdk.jpackage.jmod")
    if ($LASTEXITCODE -ne 0) { throw "Could not read the JDK installer template" }
    $template = Get-Content -Raw -LiteralPath (Join-Path $templateDir "classes\jdk\jpackage\internal\resources\main.wxs")
    $replacements = [ordered]@{
        'Id="$(var.JpProductCode)"' = 'Id="*"'
        'IncludeMaximum="$(var.JpUpgradeVersionOnlyDetectUpgrade)"' = 'IncludeMaximum="yes"'
        'IncludeMinimum="$(var.JpUpgradeVersionOnlyDetectDowngrade)"' = 'IncludeMinimum="no"'
        '<RemoveExistingProducts Before="CostInitialize"/>' = '<RemoveExistingProducts After="InstallInitialize"/>'
    }
    foreach ($old in $replacements.Keys) {
        if (-not $template.Contains($old)) { throw "Unexpected JDK WiX template: $old" }
        $template = $template.Replace($old, $replacements[$old])
    }
    [IO.File]::WriteAllText((Join-Path $resource "main.wxs"), $template, [Text.UTF8Encoding]::new($false))
    & (Join-Path $jdk "bin\jpackage.exe") --type msi --name BlockAds --app-version $version --vendor BlockAds --description "BlockAds for Windows" --app-image $appDir --dest $msiOut --resource-dir $resource --win-per-user-install --win-menu --win-menu-group BlockAds --win-shortcut --win-dir-chooser --win-upgrade-uuid "6F7DEF8B-74D4-3B6D-A98A-187A0B911C40"
    if ($LASTEXITCODE -ne 0) { throw "Windows Installer build failed" }
    $installer = Join-Path $msiOut "BlockAds-$version.msi"
    if (-not (Test-Path -LiteralPath $installer)) { throw "MSI payload not produced" }
    $msiApi = New-Object -ComObject WindowsInstaller.Installer
    $db = $msiApi.OpenDatabase($installer, 0)
    $productView = $db.OpenView("SELECT Value FROM Property WHERE Property='ProductCode'")
    $productView.Execute()
    $productRow = $productView.Fetch()
    if ($null -eq $productRow) { throw "MSI product identity missing" }
    $payloadProductCode = $productRow.StringData(1)
    $productView.Close()
    if ($payloadProductCode -notmatch '^\{[0-9A-Fa-f-]{36}\}$') { throw "Invalid MSI product identity" }
    $upgradeView = $db.OpenView("SELECT Attributes FROM Upgrade WHERE ActionProperty='JP_UPGRADABLE_FOUND'")
    $upgradeView.Execute()
    $up = $upgradeView.Fetch()
    if ($null -eq $up -or ($up.IntegerData(1) -band 512) -eq 0 -or ($up.IntegerData(1) -band 2) -ne 0) { throw "MSI does not actually replace equal-version builds" }
    $upgradeView.Close()
    $downView = $db.OpenView("SELECT Attributes FROM Upgrade WHERE ActionProperty='JP_DOWNGRADABLE_FOUND'")
    $downView.Execute()
    $down = $downView.Fetch()
    if ($null -eq $down -or ($down.IntegerData(1) -band 256) -ne 0) { throw "MSI incorrectly detects equal-version builds as downgrades" }
    $downView.Close()
    $sequences = @{}
    foreach ($action in @("InstallInitialize", "RemoveExistingProducts", "InstallFinalize")) {
        $view = $db.OpenView("SELECT Sequence FROM InstallExecuteSequence WHERE Action='$action'")
        $view.Execute()
        $row = $view.Fetch()
        if ($null -eq $row) { throw "MSI is missing $action" }
        $sequences[$action] = $row.IntegerData(1)
        $view.Close()
    }
    if ($sequences.RemoveExistingProducts -le $sequences.InstallInitialize -or $sequences.RemoveExistingProducts -ge $sequences.InstallFinalize) { throw "MSI upgrade is not inside the rollback transaction" }
    [void][Runtime.InteropServices.Marshal]::FinalReleaseComObject($db)
    [void][Runtime.InteropServices.Marshal]::FinalReleaseComObject($msiApi)
    Copy-Item -LiteralPath $installer -Destination $payload -Force
    & $go -C $core build -tags installer_payload -trimpath -ldflags "-H=windowsgui -X main.version=$version -X main.payloadProductCode=$payloadProductCode" -o $setupOut .\cmd\blockadssetup
    if ($LASTEXITCODE -ne 0) { throw "Setup bootstrap build failed" }
} finally {
    Remove-Item -LiteralPath $payload -Force -ErrorAction SilentlyContinue
    Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue
}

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
