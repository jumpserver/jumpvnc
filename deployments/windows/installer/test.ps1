param([Parameter(Mandatory=$true)][string]$Installer)
$ErrorActionPreference = 'Stop'
$Installer = (Resolve-Path -LiteralPath $Installer).Path
function Install-JumpVNC([switch]$LegacyLoginTasks) {
  $options = @('/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART', '/RESTARTEXITCODE=3010', '/NoStartService=1')
  if ($LegacyLoginTasks) { $options += '/TASKS=windowslogin,windowslogin\managedaccount' }
  $process = Start-Process -FilePath $Installer -ArgumentList $options -Wait -PassThru
  if ($process.ExitCode -ne 0) { throw "Installer failed: $($process.ExitCode)" }
}
$root = Join-Path $env:ProgramFiles 'JumpVNC'
if ((Test-Path $root) -or (Get-LocalUser JumpVNCUser -ErrorAction SilentlyContinue)) { throw 'Run this test on a clean disposable Windows machine.' }
Install-JumpVNC -LegacyLoginTasks
$link = Join-Path ([Environment]::GetFolderPath('CommonPrograms')) 'JumpVNC\JumpVNC Server.lnk'
if (-not (Test-Path -LiteralPath $link)) { throw 'Missing Start menu shortcut.' }
$icon = (New-Object -ComObject WScript.Shell).CreateShortcut($link).IconLocation
$agent = Join-Path $root 'bin\jumpvnc-server.exe'
if ($icon -notmatch ('^"?' + [regex]::Escape($agent) + '"?,\s*0$')) { throw "Unexpected Start menu icon: $icon" }
$dll = Join-Path $root 'backends\windows\jumpvnc-credential-provider.dll'
if (Test-Path $dll) { throw 'A new installation included the old sign-in DLL.' }
$payload = @(
  'bin/jumpvnc-server.exe', 'backends/windows/svnc-desktop.exe',
  'LICENSE', 'THIRD_PARTY_NOTICES.md', 'sources/jumpvnc.tar.gz', 'sources/go-vendor/modules.txt',
  'sources/libvncserver.tar.gz', 'sources/jpeg.tar.gz', 'sources/zlib.tar.gz',
  'licenses/LibVNCServer-COPYING', 'licenses/libjpeg-turbo-LICENSE.md', 'licenses/zlib-LICENSE'
)
foreach ($file in $payload) {
  if (-not (Test-Path -LiteralPath (Join-Path $root $file) -PathType Leaf)) { throw "Missing installed file: $file" }
}
$loginID = '{D55005C6-847D-422B-95D8-C57A72D45D2B}'
$class = "HKLM:\SOFTWARE\Classes\CLSID\$loginID"
$provider = "HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Authentication\Credential Providers\$loginID"
if ((Test-Path -LiteralPath $class) -or (Test-Path -LiteralPath $provider) -or (Get-LocalUser JumpVNCUser -ErrorAction SilentlyContinue)) { throw 'A new installation enabled Windows sign-in.' }
$service = Get-CimInstance Win32_Service -Filter "Name='JumpVNC'"
$expectedCommand = '"{0}" -service -config "{1}"' -f (Join-Path $root 'bin\jumpvnc-server.exe'), (Join-Path $root 'service.yaml')
if (-not $service -or $service.DisplayName -cne 'JumpVNC' -or $service.PathName -ne $expectedCommand -or $service.StartMode -ne 'Auto' -or $service.State -ne 'Stopped') { throw 'Incorrect service registration.' }
if (-not (Get-NetFirewallRule -Name 'JumpVNC.Server').Enabled) { throw 'Missing firewall rule.' }
$files = @('service.yaml', 'ssh_host_ed25519_key', 'connection-password.txt')
$before = @{}
foreach ($file in $files) {
  $path = Join-Path $root $file
  $before[$file] = (Get-FileHash -LiteralPath $path).Hash
  $sddl = (Get-Acl -LiteralPath $path).Sddl
  if ($sddl -match ';;;BU\)') { throw "Users can access private configuration: $file" }
}
# Recreate the enrollment metadata that the old installer left behind.
$record = Join-Path $root 'managed-account.json'
$password = ConvertTo-SecureString ([Guid]::NewGuid().ToString() + 'aA!') -AsPlainText -Force
try { $managedUser = New-LocalUser -Name 'JumpVNCUser' -Password $password } finally { $password.Dispose() }
@{sid=$managedUser.SID.Value} | ConvertTo-Json | Set-Content -LiteralPath $record
$label = 'JumpVNC Windows Login'
New-Item -Path $class -Value $label | Out-Null
New-Item -Path "$class\InprocServer32" -Value $dll | Out-Null
New-Item -Path $provider -Value $label | Out-Null
[IO.File]::WriteAllText($dll, 'previously installed provider')
$lock = [IO.File]::Open($dll, 'Open', 'Read', 'Read')
try {
  Install-JumpVNC -LegacyLoginTasks
  Install-JumpVNC
  if ((Test-Path $class) -or (Test-Path $provider)) { throw 'Upgrade left the old provider registered.' }
  if ((Get-LocalUser -SID $managedUser.SID).Enabled -or (Test-Path $record)) { throw 'Upgrade left the managed account active.' }
  if ([IO.File]::ReadAllText($dll) -ne 'previously installed provider') { throw 'Upgrade replaced the locked provider.' }
} finally { $lock.Dispose() }
$upgraded = Get-CimInstance Win32_Service -Filter "Name='JumpVNC'"
if ($upgraded.PathName -ne $expectedCommand) { throw 'Reinstall changed the service executable.' }
foreach ($file in $files) {
  if ((Get-FileHash -LiteralPath (Join-Path $root $file)).Hash -ne $before[$file]) { throw "Upgrade replaced $file" }
}
$env:JUMPVNC_TEST_INSTALLED_PANEL = '1'
$env:JUMPVNC_PANEL_SCREENSHOT = Join-Path $PWD 'dist\jumpvnc-management.png'
Start-Service JumpVNC
$running = Get-CimInstance Win32_Service -Filter "Name='JumpVNC'"
go test ./cmd/server -run TestInstalledManagementWindow -count=1 -v
if ($LASTEXITCODE -ne 0) { throw 'Installed management window check failed.' }
$afterCopy = Get-CimInstance Win32_Service -Filter "Name='JumpVNC'"
if ($afterCopy.State -ne 'Running' -or $afterCopy.ProcessId -ne $running.ProcessId) { throw 'Copying credentials interrupted the service.' }
$uninstaller = Get-ChildItem -LiteralPath $root -Filter 'unins*.exe' | Select-Object -First 1
$process = Start-Process -FilePath $uninstaller.FullName -ArgumentList '/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART' -Wait -PassThru
if ($process.ExitCode -ne 0) { throw 'Uninstaller failed.' }
if ((Test-Path -LiteralPath $class) -or (Test-Path -LiteralPath $provider)) { throw 'Login component left registered after uninstall.' }
if (Get-Service JumpVNC -ErrorAction SilentlyContinue) { throw 'Uninstaller left the service registered.' }
if ((Get-LocalUser -SID $managedUser.SID).Enabled -or (Test-Path $record)) { throw 'Uninstall left managed access enabled.' }
if (Get-NetFirewallRule -Name 'JumpVNC.Server' -ErrorAction SilentlyContinue) { throw 'Uninstaller left the firewall rule.' }
foreach ($file in $files) {
  if ((Get-FileHash -LiteralPath (Join-Path $root $file)).Hash -ne $before[$file]) { throw "Uninstaller removed user configuration: $file" }
}
