#Requires -RunAsAdministrator
param([Parameter(Mandatory=$true)][ValidateSet('Disable')][string]$Action)
$ErrorActionPreference = 'Stop'
$root = Join-Path ([Environment]::GetFolderPath('ProgramFiles')) 'JumpVNC'
$active = Join-Path $root 'managed-account.json'
$inactive = "$active.disabled"
$name = 'JumpVNCUser'
if ((Test-Path -LiteralPath $active) -and (Test-Path -LiteralPath $inactive)) { throw 'Ambiguous managed account state.' }
$record = if (Test-Path -LiteralPath $active) { $active } elseif (Test-Path -LiteralPath $inactive) { $inactive }
if (!$record) { return }
if ((Get-CimInstance Win32_ComputerSystem).DomainRole -ge 4) { throw 'A local account requires a member or standalone machine.' }
$user = Get-LocalUser -Name $name -ErrorAction SilentlyContinue
$state = Get-Content -LiteralPath $record -Raw | ConvertFrom-Json
if (!$state.sid) { throw 'Invalid managed account record.' }
# Only disable the local account this installation created. A replacement
# with the same name belongs to its owner.
if ($user -and $state.sid -eq $user.SID.Value -and $user.Enabled) {
  Disable-LocalUser -SID $user.SID
}
if ($record -eq $active) { [IO.File]::Move($active,$inactive) }
