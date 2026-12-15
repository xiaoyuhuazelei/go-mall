[CmdletBinding()]
param(
  [Parameter(Position = 0)]
  [ValidateSet('dev', 'build', 'typecheck', 'preview', 'install')]
  [string]$Task = 'dev',

  [Parameter(ValueFromRemainingArguments = $true)]
  [string[]]$Rest
)

$ErrorActionPreference = 'Stop'

# 本地管理后台包装器：只在当前 PowerShell 进程把 nvm 中的 Node 22.10.0 放到 PATH 前面。
# 内部固定调用 npm.cmd，避免 npm.ps1 被执行策略拦截；不改 nvm 全局版本。
$nodeVersion = if ($env:MALL_ADMIN_NODE_VERSION) { $env:MALL_ADMIN_NODE_VERSION } else { '22.10.0' }
$nvmRoot = if ($env:NVM_HOME) { $env:NVM_HOME } else { Join-Path $env:APPDATA 'nvm' }
$nodeDir = Join-Path $nvmRoot "v$nodeVersion"
$nodeExe = Join-Path $nodeDir 'node.exe'
$npmCmd = Join-Path $nodeDir 'npm.cmd'

if (-not (Test-Path -LiteralPath $nodeExe)) {
  Write-Error "Node $nodeVersion was not found at $nodeDir. Run 'nvm install $nodeVersion' or set MALL_ADMIN_NODE_VERSION."
  exit 1
}

if (-not (Test-Path -LiteralPath $npmCmd)) {
  Write-Error "npm.cmd was not found under $nodeDir."
  exit 1
}

$env:NVM_HOME = $nvmRoot
$env:NODE_HOME = $nodeDir

# Put this version before the nvm symlink / previous Node entries on PATH.
$env:Path = "$nodeDir;$env:Path"

Set-Location -LiteralPath $PSScriptRoot

Write-Host "Admin Node: $(& $nodeExe -v) ($nodeDir)" -ForegroundColor Cyan
Write-Host "Admin npm:  $(& $npmCmd -v)" -ForegroundColor Cyan

if (-not (Test-Path -LiteralPath (Join-Path $PSScriptRoot 'node_modules'))) {
  Write-Host 'node_modules not found, running npm install...' -ForegroundColor Yellow
  & $npmCmd install --no-audit --no-fund
  if ($LASTEXITCODE -ne 0) {
    exit $LASTEXITCODE
  }
}

if ($Task -eq 'install') {
  & $npmCmd install --no-audit --no-fund
} elseif ($Rest) {
  & $npmCmd run $Task @Rest
} else {
  & $npmCmd run $Task
}

exit $LASTEXITCODE
