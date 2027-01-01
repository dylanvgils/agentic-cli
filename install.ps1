param([switch]$Remove, [switch]$FromSource)

# --- Variables ---

$ErrorActionPreference = "Stop"
$InstallDir = Join-Path $env:LOCALAPPDATA "Programs\agentic"
$InstallPath = Join-Path $InstallDir "agentic.exe"
$OldPath = "$InstallPath.old"
$DataDir = if ($env:AGENTIC_HOME) { $env:AGENTIC_HOME } else { Join-Path $env:APPDATA "agentic" }
$CertIdentity = "https://github.com/dylanvgils/agentic-cli/.github/workflows/nightly-release.yml@refs/heads/main"
$CertIssuer = "https://token.actions.githubusercontent.com"
$FirstSignedVersion = "0.53.0"
$VerifyDocs = "https://github.com/dylanvgils/agentic-cli/blob/main/docs/installation.md#verifying-a-release"

# --- Functions ---

# Moves a running binary aside, as Windows can't overwrite or delete it.
function Install-Binary {
  param([string]$Source)

  $StagingPath = "$InstallPath.new"
  New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
  Copy-Item $Source $StagingPath -Force

  Remove-Item -Force $OldPath -ErrorAction SilentlyContinue
  if (Test-Path $InstallPath) {
    Move-Item $InstallPath $OldPath
  }

  Move-Item $StagingPath $InstallPath
  Remove-Item -Force $OldPath -ErrorAction SilentlyContinue
  Write-Host "Installed agentic to $InstallPath"
}

function Install-FromSource {
  if (-not (Get-Command docker -ErrorAction SilentlyContinue)) {
    Write-Error "Docker is not installed or not on PATH."
    exit 1
  }

  if ($Arch -eq "arm64") {
    Write-Error "Windows arm64 is not supported for source builds via Docker. Only amd64 is supported."
    exit 1
  }

  $ScriptDir = if ($PSScriptRoot) { $PSScriptRoot } else { Split-Path -Parent $MyInvocation.MyCommand.Path }
  $BinaryName = "agentic-windows-$Arch.exe"
  $BinarySrc = Join-Path $ScriptDir "dist\$BinaryName"

  Write-Host "Building agentic for windows/$Arch..."
  & docker buildx build `
    --file "$ScriptDir\build\Dockerfile" `
    --target export `
    --build-arg "INSTALL_METHOD=script-pwsh" `
    --output "$ScriptDir\dist\" `
    $ScriptDir
  if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

  if (-not (Test-Path $BinarySrc)) {
    Write-Error "Expected binary not found at $BinarySrc"
    exit 1
  }

  Install-Binary -Source $BinarySrc
}

function Install-FromRelease {
  if ($Arch -eq "arm64") {
    Write-Error "Windows arm64 is not supported. Use -FromSource to build from source via Docker."
    exit 1
  }

  Write-Host "Fetching latest release..."
  try {
    $Release = Invoke-RestMethod "https://api.github.com/repos/dylanvgils/agentic-cli/releases/latest"
    $Version = $Release.tag_name -replace '^v', ''
  } catch {
    Write-Error "Failed to fetch latest release: $_"
    exit 1
  }

  $Archive = "agentic-$Version-windows-amd64.zip"
  $Url = "https://github.com/dylanvgils/agentic-cli/releases/download/v$Version/$Archive"
  $ChecksumsUrl = "https://github.com/dylanvgils/agentic-cli/releases/download/v$Version/checksums.txt"

  $TmpDir = Join-Path ([System.IO.Path]::GetTempPath()) ([System.Guid]::NewGuid())
  New-Item -ItemType Directory -Force -Path $TmpDir | Out-Null
  try {
    Write-Host "Downloading agentic $Version for windows/amd64..."
    Invoke-WebRequest -Uri $Url -OutFile (Join-Path $TmpDir $Archive) -UseBasicParsing
    Invoke-WebRequest -Uri $ChecksumsUrl -OutFile (Join-Path $TmpDir "checksums.txt") -UseBasicParsing

    $Tip = Test-Signature -ChecksumsPath (Join-Path $TmpDir "checksums.txt") -ChecksumsUrl $ChecksumsUrl -Version $Version
    Test-Checksum -ChecksumsPath (Join-Path $TmpDir "checksums.txt") -ArchivePath (Join-Path $TmpDir $Archive)

    Expand-Archive -Path (Join-Path $TmpDir $Archive) -DestinationPath $TmpDir -Force

    Install-Binary -Source (Join-Path $TmpDir "agentic.exe")

    if ($Tip) {
      Write-Host $Tip
    }
  } finally {
    Remove-Item -Force -Recurse $TmpDir -ErrorAction SilentlyContinue
  }
}

# Optional signature check: only with cosign installed. Returns a tip to print, or $null.
function Test-Signature {
  param([string]$ChecksumsPath, [string]$ChecksumsUrl, [string]$Version)

  if (-not (Get-Command cosign -ErrorAction SilentlyContinue)) {
    return "Tip: install cosign to also verify the release signature, see $VerifyDocs"
  }

  $BundlePath = "$ChecksumsPath.sigstore.json"
  if (-not (Get-SignatureBundle -Url "$ChecksumsUrl.sigstore.json" -Path $BundlePath -Version $Version)) {
    return "Tip: release $Version is unsigned, verified by checksum only."
  }

  Write-Host "Verifying signature..."
  & cosign verify-blob `
    --bundle $BundlePath `
    --certificate-identity $CertIdentity `
    --certificate-oidc-issuer $CertIssuer `
    $ChecksumsPath | Out-Host
  if ($LASTEXITCODE -ne 0) {
    Write-Error "Signature verification failed for checksums.txt"
    exit 1
  }
  return $null
}

# Downloads the bundle; a missing one is accepted only before signing started.
function Get-SignatureBundle {
  param([string]$Url, [string]$Path, [string]$Version)

  try {
    Invoke-WebRequest -Uri $Url -OutFile $Path -UseBasicParsing
    return $true
  } catch {
    if ([int]$_.Exception.Response.StatusCode -ne 404) {
      Write-Error "Failed to download the signature bundle: $_"
      exit 1
    }
    if ([version]($Version -replace '-.*$', '') -ge [version]$FirstSignedVersion) {
      Write-Error "Release $Version has no signature bundle (checksums.txt.sigstore.json); refusing to install."
      exit 1
    }
    return $false
  }
}

function Test-Checksum {
  param([string]$ChecksumsPath, [string]$ArchivePath)

  Write-Host "Verifying checksum..."
  $Archive = Split-Path -Leaf $ArchivePath
  $ChecksumLine = Get-Content $ChecksumsPath | Where-Object { $_ -match " $([regex]::Escape($Archive))$" }
  if (-not $ChecksumLine) {
    Write-Error "Checksum not found for $Archive"
    exit 1
  }
  $Expected = ($ChecksumLine -split '\s+')[0]
  $Actual = (Get-FileHash $ArchivePath -Algorithm SHA256).Hash.ToLower()
  if ($Actual -ne $Expected) {
    Write-Error "Checksum mismatch for $Archive"
    exit 1
  }
}

# Asks first; a non-interactive session can't be asked, so it keeps the data.
function Remove-DataDir {
  try {
    $confirm = Read-Host "Remove data directory ${DataDir}? [y/N]"
  } catch {
    Write-Host "Kept ${DataDir}: no terminal to ask on. Delete it yourself to remove agentic's data."
    return
  }

  if ($confirm -match '^[Yy]$') {
    Remove-Item -Force -Recurse $DataDir
    Write-Host "Removed $DataDir"
  }
}

function Uninstall {
  if (Test-Path $InstallPath) {
    Remove-Item -Force $InstallPath
    Write-Host "Removed $InstallPath"
  }
  Remove-Item -Force $OldPath -ErrorAction SilentlyContinue

  if ((Test-Path $InstallDir) -and -not (Get-ChildItem $InstallDir)) {
    Remove-Item -Force -Recurse $InstallDir
  }

  if (Test-Path $DataDir) {
    Remove-DataDir
  }

  $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
  if ($userPath -like "*$InstallDir*") {
    $newPath = ($userPath -split ";" | Where-Object { $_ -ne $InstallDir }) -join ";"
    [Environment]::SetEnvironmentVariable("Path", $newPath, "User")
    Write-Host "Removed $InstallDir from user PATH"
  }
}

# --- Main ---

function Main {
  $script:Arch = if ($env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "amd64" }

  if ($Remove) {
    Uninstall
    exit 0
  }

  if ($FromSource) {
    Install-FromSource
  } else {
    Install-FromRelease
  }

  $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
  if ($userPath -notlike "*$InstallDir*") {
    [Environment]::SetEnvironmentVariable("Path", "$userPath;$InstallDir", "User")
    Write-Host "Added $InstallDir to user PATH"
    Write-Host "Note: restart your terminal for the PATH change to take effect"
  }
}

Main
