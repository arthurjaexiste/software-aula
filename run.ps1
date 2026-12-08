$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

try {
    [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
} catch {}

$Repo = 'arthurjaexiste/software-aula'
$Headers = @{ 'User-Agent' = 'AULA-WIN-Launcher' }
$AppDir = Join-Path $env:LOCALAPPDATA 'AULA-WIN'
$ExePath = Join-Path $AppDir 'aulawin.exe'
$VerFile = Join-Path $AppDir 'version.txt'

New-Item -ItemType Directory -Force -Path $AppDir | Out-Null

$Arch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'amd64' }

Write-Host "Verificando ultima versao do AULA WIN..." -ForegroundColor DarkGray

$Release = $null
try {
    $Release = Invoke-RestMethod -Uri "https://api.github.com/repos/$Repo/releases/latest" -Headers $Headers
} catch {
    $AllReleases = Invoke-RestMethod -Uri "https://api.github.com/repos/$Repo/releases" -Headers $Headers
    if ($AllReleases -and $AllReleases.Count -gt 0) {
        $Release = $AllReleases[0]
    }
}

if (-not $Release) {
    throw "Nenhuma release publicada encontrada em https://github.com/$Repo/releases"
}

$Tag = $Release.tag_name
$InstalledVer = if (Test-Path $VerFile) { (Get-Content $VerFile -Raw).Trim() } else { '' }

if (-not (Test-Path $ExePath) -or $InstalledVer -ne $Tag) {
    $AssetName = if ($Arch -eq 'amd64') {
        "aulawin-$Tag-windows-amd64.exe"
    } else {
        "aulawin-$Tag-windows-arm64.zip"
    }

    $Asset = $Release.assets | Where-Object { $_.name -eq $AssetName } | Select-Object -First 1
    if (-not $Asset) {
        $Asset = $Release.assets | Where-Object { $_.name -like "*windows-$Arch.zip" } | Select-Object -First 1
    }
    if (-not $Asset) {
        throw "Arquivo de instalacao para windows/$Arch nao encontrado na release $Tag."
    }

    $TmpFile = Join-Path $AppDir ("download-" + $Asset.name)
    Write-Host "Baixando AULA WIN $Tag ($Arch)..." -ForegroundColor Cyan
    Invoke-WebRequest -Uri $Asset.browser_download_url -OutFile $TmpFile -Headers $Headers -UseBasicParsing

    $SumAsset = $Release.assets | Where-Object { $_.name -eq 'SHA256SUMS.txt' } | Select-Object -First 1
    if ($SumAsset) {
        $SumsText = (Invoke-WebRequest -Uri $SumAsset.browser_download_url -Headers $Headers -UseBasicParsing).Content
        $Expected = $null
        foreach ($line in ($SumsText -split "`r?`n")) {
            if ($line -match "^\s*([0-9a-fA-F]{64})\s+\*?$([regex]::Escape($Asset.name))\s*$") {
                $Expected = $Matches[1].ToLower()
                break
            }
        }
        if ($Expected) {
            $Actual = (Get-FileHash -Path $TmpFile -Algorithm SHA256).Hash.ToLower()
            if ($Actual -ne $Expected) {
                Remove-Item -Force $TmpFile -ErrorAction SilentlyContinue
                throw "Falha na verificacao SHA256 de $($Asset.name)."
            }
        }
    }

    Get-Process -Name 'aulawin' -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue

    if ($Asset.name.EndsWith('.zip')) {
        $ExtractDir = Join-Path $AppDir 'tmp-extract'
        Remove-Item -Recurse -Force $ExtractDir -ErrorAction SilentlyContinue
        Expand-Archive -Path $TmpFile -DestinationPath $ExtractDir -Force
        Move-Item -Force (Join-Path $ExtractDir 'aulawin.exe') $ExePath
        Remove-Item -Recurse -Force $ExtractDir -ErrorAction SilentlyContinue
        Remove-Item -Force $TmpFile -ErrorAction SilentlyContinue
    } else {
        Move-Item -Force $TmpFile $ExePath
    }

    Set-Content -Path $VerFile -Value $Tag -Encoding ascii
    Write-Host "AULA WIN $Tag instalado em $AppDir" -ForegroundColor Green
}

Write-Host "Abrindo AULA WIN $Tag... (pressione Ctrl+C ou feche esta janela para encerrar)" -ForegroundColor Yellow
& $ExePath
