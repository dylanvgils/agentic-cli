# Runs one step of the Windows job in reusable-install.yml: test-install.ps1 <step>
param([string]$Step)

# --- Variables ---

$ErrorActionPreference = "Stop"
$InstallDir = Join-Path $env:LOCALAPPDATA "Programs\agentic"
$InstallPath = Join-Path $InstallDir "agentic.exe"
$DataDir = Join-Path $env:APPDATA "agentic"
$OldBinary = Join-Path $env:RUNNER_TEMP "agentic-old.exe"
# Older than the latest release, so an install or upgrade changes the version
$OldVersion = "v0.1.0"
$VersionVar = "github.com/dylanvgils/agentic-cli/internal/infra/buildinfo.Version"

# --- Functions ---

# Sends the token, as anonymous API calls hit the rate limit on shared runner IPs.
function Invoke-InstallScript {
  $PSDefaultParameterValues["Invoke-RestMethod:Headers"] = @{ Authorization = "Bearer $env:GITHUB_TOKEN" }
  .\install.ps1
}

function Assert-ExitCode {
  param([string]$Command)

  if ($LASTEXITCODE -ne 0) {
    throw "$Command failed with exit code $LASTEXITCODE"
  }
}

function Assert-VersionChanged {
  $Version = & $InstallPath version | Out-String
  Assert-ExitCode -Command "agentic version"
  Write-Host $Version

  if ($Version.Contains($OldVersion)) {
    throw "the old version is still installed"
  }
}

function Copy-OldBinary {
  Copy-Item $OldBinary $InstallPath -Force
}

# Returns the process, which waits for a secret on an open stdin.
function Start-OldBinary {
  $Start = New-Object `
    -TypeName System.Diagnostics.ProcessStartInfo `
    -ArgumentList $InstallPath, "secret set install-test"
  $Start.UseShellExecute = $false
  $Start.RedirectStandardInput = $true

  $Process = [System.Diagnostics.Process]::Start($Start)
  Start-Sleep -Seconds 5
  return $Process
}

function Stop-OldBinary {
  param([System.Diagnostics.Process]$Process)

  if ($Process.HasExited) {
    throw "the running agentic stopped before the install was done"
  }

  $Process.Kill()
  $Process.WaitForExit()
}

function Build-Old {
  go build -ldflags "-X $VersionVar=$OldVersion" -o $OldBinary ./cmd/cli
  Assert-ExitCode -Command "go build"
}

function Test-Install {
  Invoke-InstallScript
  Assert-VersionChanged
}

function Test-InstallWhileRunning {
  Copy-OldBinary
  $Process = Start-OldBinary
  Invoke-InstallScript
  Stop-OldBinary -Process $Process
  Assert-VersionChanged
}

function Test-Upgrade {
  Copy-OldBinary

  & $InstallPath upgrade
  Assert-ExitCode -Command "agentic upgrade"
  Assert-VersionChanged
}

function Test-Remove {
  New-Item -ItemType Directory -Force -Path $DataDir | Out-Null

  $Out = powershell `
    -NonInteractive `
    -ExecutionPolicy Bypass `
    -File .\install.ps1 `
    -Remove | Out-String
  Assert-ExitCode -Command "install.ps1 -Remove"
  Write-Host $Out

  if (-not $Out.Contains("Kept $DataDir")) {
    throw "the data directory isn't reported as kept"
  }
  if (-not (Test-Path $DataDir)) {
    throw "the data directory is gone"
  }
  if (Test-Path $InstallDir) {
    throw "the install directory is still there"
  }
}

# --- Main ---

switch ($Step) {
  "build-old" { Build-Old }
  "install" { Test-Install }
  "install-while-running" { Test-InstallWhileRunning }
  "upgrade" { Test-Upgrade }
  "remove" { Test-Remove }
  default { throw "unknown step: $Step" }
}
