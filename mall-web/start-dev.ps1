# 本地商城开发/构建包装器：只在当前 PowerShell 进程把 nvm 中的 Node 22.10.0 放到 PATH 前面。
# 不会修改 nvm 全局选中的版本，也不会影响其它终端；内部固定调用 npm.cmd，避免 npm.ps1 被执行策略拦截。
[CmdletBinding()]
param(
  [Parameter(Position = 0)]
  [ValidateSet('dev', 'build', 'typecheck', 'preview', 'install')]
  [string]$Task = 'dev',

  [Parameter(ValueFromRemainingArguments = $true)]
  [string[]]$Rest
)

$ErrorActionPreference = 'Stop'

# Only this process uses Node 22.10.0. The global nvm-windows selection is untouched.
$nodeVersion = if ($env:MALL_WEB_NODE_VERSION) { $env:MALL_WEB_NODE_VERSION } else { '22.10.0' }
$nvmRoot = if ($env:NVM_HOME) { $env:NVM_HOME } else { Join-Path $env:APPDATA 'nvm' }
$nodeDir = Join-Path $nvmRoot "v$nodeVersion"
$nodeExe = Join-Path $nodeDir 'node.exe'
$npmCmd = Join-Path $nodeDir 'npm.cmd'

if (-not (Test-Path -LiteralPath $nodeExe)) {
  Write-Error "Node $nodeVersion was not found at $nodeDir. Run 'nvm install $nodeVersion' or set MALL_WEB_NODE_VERSION."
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

Write-Host "Mall web Node: $(& $nodeExe -v) ($nodeDir)" -ForegroundColor Cyan
Write-Host "Mall web npm:  $(& $npmCmd -v)" -ForegroundColor Cyan

$autoInstalled = $false
if (-not (Test-Path -LiteralPath (Join-Path $PSScriptRoot 'node_modules'))) {
  Write-Host 'node_modules not found, installing dependencies...' -ForegroundColor Yellow
  if (Test-Path -LiteralPath (Join-Path $PSScriptRoot 'package-lock.json')) {
    & $npmCmd ci --no-audit --no-fund
  } else {
    & $npmCmd install --no-audit --no-fund
  }
  if ($LASTEXITCODE -ne 0) {
    exit $LASTEXITCODE
  }
  $autoInstalled = $true
}

if ($Task -eq 'install') {
  if ($autoInstalled) {
    Write-Host 'Dependencies were installed above.' -ForegroundColor Yellow
  } else {
    & $npmCmd install --no-audit --no-fund
  }
} elseif ($Rest) {
  & $npmCmd run $Task @Rest
} else {
  & $npmCmd run $Task
}

exit $LASTEXITCODE
