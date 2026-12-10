param([Parameter(Mandatory=$true)][string]$Installer)
$ErrorActionPreference = 'Stop'
$Installer = (Resolve-Path -LiteralPath $Installer).Path
function Install-JumpVNC([switch]$EnableWindowsLogin) {
  $options = @('/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART', '/NoStartService=1')
  if ($EnableWindowsLogin) { $options += '/TASKS=windowslogin,windowslogin\managedaccount' }
  $process = Start-Process -FilePath $Installer -ArgumentList $options -Wait -PassThru
  if ($process.ExitCode -ne 0) { throw "Installer failed: $($process.ExitCode)" }
}
Install-JumpVNC
$root = Join-Path $env:ProgramFiles 'JumpVNC'
$payload = @(
  'bin/jumpvnc-server.exe', 'backends/windows/svnc-desktop.exe', 'backends/windows/jumpvnc-credential-provider.dll',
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
if ((Test-Path -LiteralPath $class) -or (Test-Path -LiteralPath $provider) -or (Get-LocalUser JumpVNCUser -ErrorAction SilentlyContinue)) { throw 'Windows login must be opt-in.' }
$service = Get-CimInstance Win32_Service -Filter "Name='JumpVNC'"
$expectedCommand = '"{0}" -service -config "{1}"' -f (Join-Path $root 'bin\jumpvnc-server.exe'), (Join-Path $root 'service.yaml')
if (-not $service -or $service.DisplayName -cne 'JumpVNC' -or $service.PathName -ne $expectedCommand -or $service.StartMode -ne 'Auto' -or $service.State -ne 'Stopped') { throw 'Incorrect service registration.' }
if (-not (Get-NetFirewallRule -Name 'JumpVNC.Server').Enabled) { throw 'Missing firewall rule.' }
$files = @('service.yaml', 'ssh_host_ed25519_key', 'client_ed25519_key', 'authorized_keys', 'vnc-password.txt')
$before = @{}
foreach ($file in $files) {
  $path = Join-Path $root $file
  $before[$file] = (Get-FileHash -LiteralPath $path).Hash
  $sddl = (Get-Acl -LiteralPath $path).Sddl
  if ($sddl -match ';;;BU\)') { throw "Users can access private configuration: $file" }
}
Install-JumpVNC -EnableWindowsLogin
$record = Join-Path $root 'managed-account.json'
$managedUser = Get-LocalUser -Name 'JumpVNCUser'
$state = Get-Content $record -Raw | ConvertFrom-Json
if (!$managedUser.Enabled -or $state.sid -ne $managedUser.SID.Value -or !$state.encrypted) { throw 'Invalid managed account' }
if ((Get-LocalGroupMember -SID 'S-1-5-32-544').SID.Value -contains $state.sid) { throw 'Managed user is an administrator' }
$recordHash = (Get-FileHash $record).Hash
Install-JumpVNC -EnableWindowsLogin
if ((Get-FileHash $record).Hash -ne $recordHash) { throw 'Upgrade changed the managed credential' }
if (-not (Test-Path -LiteralPath $provider)) { throw 'Requested Windows login component is not registered.' }
$inproc = Get-Item -LiteralPath "$class\InprocServer32"
if ($inproc.GetValue('') -ne (Join-Path $root 'backends\windows\jumpvnc-credential-provider.dll') -or
    $inproc.GetValue('ThreadingModel') -ne 'Apartment') { throw 'Invalid in-process login server registration.' }
$upgraded = Get-CimInstance Win32_Service -Filter "Name='JumpVNC'"
if ($upgraded.PathName -ne $expectedCommand) { throw 'Reinstall changed the service executable.' }
foreach ($file in $files) {
  if ((Get-FileHash -LiteralPath (Join-Path $root $file)).Hash -ne $before[$file]) { throw "Upgrade replaced $file" }
}
$env:JUMPVNC_TEST_INSTALLED_PANEL = '1'
$env:JUMPVNC_PANEL_SCREENSHOT = Join-Path $PWD 'dist\jumpvnc-management.png'
# Exercise the copy button with a key that is authorized for SSH only.
$authorized = Join-Path $root 'authorized_keys'
$original = [IO.File]::ReadAllBytes($authorized)
try {
  $publicKey = Join-Path $root 'client_ed25519_key.pub'
  [IO.File]::WriteAllBytes($authorized, [IO.File]::ReadAllBytes($publicKey))
  Start-Service JumpVNC
  $running = Get-CimInstance Win32_Service -Filter "Name='JumpVNC'"
  go test ./cmd/server -run TestInstalledManagementWindow -count=1 -v
  if ($LASTEXITCODE -ne 0) { throw 'Installed management window check failed.' }
  if ((Get-FileHash $authorized).Hash -ne (Get-FileHash $publicKey).Hash) { throw 'Copying the key modified desktop authorization.' }
  $afterCopy = Get-CimInstance Win32_Service -Filter "Name='JumpVNC'"
  if ($afterCopy.State -ne 'Running' -or $afterCopy.ProcessId -ne $running.ProcessId) { throw 'Copying the key interrupted the service.' }
} finally {
  [IO.File]::WriteAllBytes($authorized, $original)
}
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
