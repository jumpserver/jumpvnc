<div align="center">
  <a href="https://github.com/jumpserver/jumpvnc"><img src="docs/images/jumpvnc-icon.png" alt="JumpVNC" width="128" /></a>

# JumpVNC

**SSH + VNC: remote desktop and file transfer over one secure connection.**

[![License](https://img.shields.io/github/license/jumpserver/jumpvnc?label=license)](LICENSE)
[![Release](https://img.shields.io/github/v/release/jumpserver/jumpvnc?label=release)](https://github.com/jumpserver/jumpvnc/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/jumpserver/jumpvnc/total?label=downloads)](https://github.com/jumpserver/jumpvnc/releases)

[English](README.md) · [中文(简体)](readmes/README.zh-hans.md) · [中文(繁體)](readmes/README.zh-hant.md)

</div>

## What is JumpVNC?

JumpVNC is a remote desktop tool developed by the JumpServer team. VNC provides desktop control, SSH provides authentication, encryption, and connection reuse, and SFTP provides file upload and download. One Viewer window covers the desktop, text clipboard synchronization, and file transfer.

Viewer apps support macOS, Windows, and Linux; server packages support Windows and Linux. JumpVNC is the product name and SVNC is the access protocol. JumpVNC can be used independently; deploying JumpServer is not required.

The Viewer interface supports English and Simplified Chinese. On first launch it follows the system language and falls back to Simplified Chinese for other languages; use **Settings** at the top right of the connection manager to change it. New desktop tabs use the selected language. The Windows server management window still uses Chinese labels, so this guide keeps those button names in Chinese with English translations.

JumpVNC is in early development. The [SVNC specification](docs/protocol.md) is a v0.1 draft and may change before v1.0.

## Screenshots

<p align="center">
  <img src="docs/images/connection-manager.png" alt="JumpVNC connection manager" width="49%" />
  <img src="docs/images/remote-desktop.png" alt="Windows desktop opened in JumpVNC" width="49%" />
</p>

## Features

| Feature | What you get |
| --- | --- |
| **Single port** | SSH carries both the VNC desktop and SFTP file transfer. Open only TCP `5922` by default. |
| **File transfer** | Browse remote directories in the desktop window, drag files in from your computer, and download selected files. No VNC file-transfer extension is required. |
| **SSH authentication** | Public key authentication, host verification, and encrypted transport. Desktop and file access are authorized separately. |
| **Shareable connections** | Export and import `.svnc` connection files. They never contain passwords, private keys, or host trust state. |
| **Video encoding** | H.264 video mode on Windows and Linux, with hardware encoding preferred and software fallback. Switch to Sharp mode for text-heavy work. |
| **Remote audio** | Windows servers stream system audio from the default playback device to the Viewer. |

Linux supports X11 only and rejects Wayland sessions. Windows shares the physical console desktop. Multiple connections share the same desktop. Neither backend supports selecting a monitor, and Windows does not support rotated displays. Linux audio is not supported yet.

## Use cases

- **Remote work and operations**: access a desktop from macOS, Windows, or Linux, run business software, troubleshoot issues, and move text and files between machines.
- **File transfer for VNC**: upload local files and download remote files from the desktop window instead of opening a separate file-transfer tool.
- **Simpler network access**: desktop and file transfer share one TCP port, which suits environments that want fewer firewall openings and SSH public key management.
- **Headless Linux desktops**: pair the Linux server with Xvfb to provide a graphical environment for development or management tools. See [headless deployment](deployments/linux/README.md).

## Platform support

| Role | Platform | Notes |
| --- | --- | --- |
| Viewer | macOS | Separate DMG installers for Apple Silicon and Intel. |
| Viewer | Windows | amd64. Requires Microsoft Edge WebView2 Runtime. |
| Viewer | Linux | amd64 / arm64. Requires GTK 3 and WebKitGTK. |
| Server | Windows | x64, Windows 10 or later. Shares the physical console desktop. |
| Server | Linux | amd64 / arm64. Requires systemd user services and an X11 session. |

## Quick start

Server packages include the binaries and deployment scripts; Go, Node.js, and compilers are not required. Installers generate the connection credentials automatically, and the authorized key can be replaced with an existing SSH public key after installation.

The Viewer is available in English and Simplified Chinese; the Windows server management window still uses Chinese labels, shown with English translations here.

### 1. Download

Download the package for your platform from [Releases](https://github.com/jumpserver/jumpvnc/releases/latest). The release’s `SHA256SUMS` file lists the SHA-256 checksum for each package.

| Component | Platform | Release asset |
| --- | --- | --- |
| Viewer | macOS (Apple Silicon) | `jumpvnc-viewer-macos-arm64.dmg` |
| Viewer | macOS (Intel) | `jumpvnc-viewer-macos-x64.dmg` |
| Viewer | Windows amd64 | `jumpvnc-viewer-windows-amd64-setup.exe` |
| Viewer | Linux amd64 / arm64 | `jumpvnc-viewer-linux-amd64.tar.gz` / `jumpvnc-viewer-linux-arm64.tar.gz` |
| Server | Linux amd64 / arm64 | `jumpvnc-server-linux-amd64.tar.gz` / `jumpvnc-server-linux-arm64.tar.gz` |
| Server | Windows amd64 | `jumpvnc-server-windows-amd64-setup.exe` |

### 2. Install the server

The server only needs TCP `5922` reachable from the Viewer by default. The internal VNC port `5900` stays on loopback.

#### Windows: run the installer

1. Run `jumpvnc-server-windows-amd64-setup.exe` and approve the elevation prompt. The installer prepares the Visual C++ runtime, initializes the configuration, registers the `JumpVNC` system service, and adds the firewall rule.
2. Open **JumpVNC Server** from the Start menu. Host keys, the connection key, and the VNC password are generated automatically. The default SSH user is `vncuser`, the SSH port is `5922`, and the file root is `JumpVNC Files` under Public Documents.
3. Open **设置 → JumpServer 接入** and create **two accounts on the same SVNC asset** in JumpServer.
   - **Tunnel account** — choose **SSH key**, enter the displayed SSH username (default `vncuser`), and use **复制 SSH 私钥**. Leave the default account unprivileged.
   - **Desktop account** — choose **Password**, use e.g. `vnc-desktop` for the name and username, and use **复制 VNC 密码**. Grant users this account and select it when connecting. If you changed the tunnel username, grant the tunnel account as well. Update the desktop account if the server's VNC password changes.
4. For a standalone Viewer, in **设置 → 高级设置 → SSH 连接**, click **复制连接信息** (Copy connection info) to get the address, port, user name, password, and host fingerprint. In **授权公钥**, click **复制连接私钥** (Copy connection key) to get the SSH private key used by the Viewer.

Double-click the tray icon to reopen the management window. You can change the SSH user name, listen address, authorized public keys, VNC password, file root, and read/write mode; changes apply when saved. You can also replace the authorized key with your own client key.

The `JumpVNC Server` service starts with Windows. Closing the management window, quitting the tray app, signing out, or switching users does not stop SSH or SFTP access. When the physical console session changes, the previous desktop connection ends and the server starts a capture process for the current console; reconnect in the Viewer to see the current sign-in screen or authorized desktop. Running the installer again upgrades in place and keeps the existing configuration and credentials. Uninstalling removes the service and firewall rule but keeps user configuration and files.

#### Windows console sign-in (optional)

To sign in to Windows from the Viewer, select **Enable Windows console sign-in from JumpVNC** during installation. This installs an optional Windows Credential Provider. The default connection shares the physical console; without the provider, you can still view the desktop and type credentials at the Windows sign-in screen. Both paths carry video, keyboard, and mouse over VNC and do not require RDP.

To enter a dedicated desktop automatically, select **Use a dedicated standard local account (JumpVNCUser) with a device-generated password** under the sign-in option. The installer creates the standard local user `JumpVNCUser` on each machine and stores a random password encrypted with Windows DPAPI on the server. In the Viewer, leave the Windows account blank and connect with the generated SSH private key and VNC password. Upgrades reuse the account and key. Clearing the option or uninstalling disables the account but keeps user files. An existing account with the same name is not taken over.

The Viewer waits until Windows confirms that the target account's console desktop is unlocked, then shows the picture and enables input. It can sign in when nobody is logged in and unlock the account's own desktop when that account is locked. If another account is using the physical console, the dedicated desktop follows the normal Windows user-switch flow. The example below authorizes switching to `wrd`; to authorize the dedicated desktop, use `JumpVNCUser` as the target. Run it from the current desktop user's PowerShell session:

```powershell
$target = (Get-LocalUser -Name 'wrd' -ErrorAction Stop).SID.Value
if (!(Test-Path 'HKCU:\Software\JumpVNC')) { New-Item 'HKCU:\Software\JumpVNC' | Out-Null }
New-ItemProperty 'HKCU:\Software\JumpVNC' -Name AllowConsoleSwitchToSID -Value $target -PropertyType String -Force | Out-Null
```

The server verifies the target account's Windows interactive credentials, then the current user's JumpVNC tray requests the Windows lock screen. When Windows shows the target user's sign-in tile, the Credential Provider submits that user's credentials while the original user's programs keep running. This feature requires the updated server, tray, and Credential Provider, and Windows fast user switching must be enabled.

If the Credential Provider log shows `pipe.opened.unlock` followed by `tile.console_mismatch`, Windows is asking to unlock the original account. At the Ctrl+Alt+Del security screen, the console user chooses **Switch user**, then connects to the target account from the Viewer. The original session and its programs remain. Automatic switching also stops when Windows requires additional verification or another Viewer occupies the connection. Revoke the authorization with:

```powershell
Remove-ItemProperty 'HKCU:\Software\JumpVNC' -Name AllowConsoleSwitchToSID
```

#### Linux: run the installer script

Download the tar.gz for your architecture, then extract and install it from a terminal in a signed-in X11 desktop session (amd64 shown):

```bash
tar -xzf jumpvnc-server-linux-amd64.tar.gz
cd jumpvnc-server-linux-amd64
bash install.sh
```

The script runs as the current desktop user, requests sudo when needed, installs the program, prepares runtime libraries, generates keys and a password, and configures desktop login autostart. It prints the connection details and the private key path at the end. Re-run the script from a newer package to upgrade; existing configuration and credentials are kept. To install before a graphical session is available, run `bash install.sh --no-start`; the server starts at the next X11 login.

Server packages are built on Debian 13 for amd64 and arm64. Other distributions need a compatible glibc, FFmpeg, and X11 runtime. See the [Linux installation guide](docs/linux-install.md) for service management and configuration, and [headless deployment](deployments/linux/README.md) for Xvfb desktops.

### 3. Connect and transfer files

1. Open the Viewer. On macOS, open the DMG for your chip and drag JumpVNC into Applications. On Windows, run the setup program. On Linux, extract `jumpvnc-viewer-linux-<arch>.tar.gz` and run `sh install.sh` as a regular user, or install the included `.deb` or `.rpm`, then open JumpVNC from the application menu. Windows requires Microsoft Edge WebView2 Runtime; Linux requires GTK 3 and WebKitGTK. See [Viewer installation](client/README.md#安装) for package details.
2. Select **SVNC** as the protocol and enter the server address and port (default `5922`). Under **Advanced settings**, set **SSH username**, which defaults to `vncuser`. To use a specific private key, copy the connection key from the Windows management window or use the file printed by the Linux installer, then click **Choose file**. Leave it empty to use your local SSH identity; encrypted keys must be added to an SSH agent first.
3. Verify the SSH host fingerprint on first connection and enter the **VNC password** when prompted. Get the password from **复制连接信息** (Copy connection info) in the Windows management window or from the restricted `vnc-password.txt` in the Linux server configuration directory.
4. To use Windows console sign-in, enter the **Windows account** (for example `.\Administrator`) and that local account's **Windows password** in the Viewer form. On macOS, you can save the password in the login keychain. Leave the Windows account blank for a normal connection when managed accounts are not enabled. The Viewer requests Windows sign-in only after SSH and VNC authentication succeed.
5. After the desktop opens, click **Files** to browse remote directories. Drag files from your computer into the panel to upload, or select a file and download it. File management requires SFTP to be enabled on the server.
6. Use **Settings** to switch between **Sharp** and **Video** modes. While the window is active, the text clipboard syncs in both directions automatically.

On a Windows physical desktop, right-click the JumpVNC tray icon and choose **远程连接** (Remote connections) to see source addresses and connection durations and to disconnect selected or all desktop sessions. The management window opens on **当前连接** (Current connections). Select **设置** (Settings) for service controls, credentials and file transfer.

See the [Viewer guide](client/README.md) for more operations. For existing VNC viewers, see [SSH tunnel compatibility](docs/protocol.md#71-ssh-本地转发).

### Remote audio (Windows)

In a connected Viewer, open **Sound** in the title bar and select **Play remote audio**; use the slider to set the local volume. Both the server and Viewer must support audio. The server captures the current Windows default playback device. Turning playback off, disconnecting, or locking the screen stops audio for that connection. New connections start muted; no microphone or extra port is required.

## Documentation

The in-repo guides below are currently written in Chinese.

| Guide | Contents |
| --- | --- |
| [Viewer guide](client/README.md) | Installation, connection manager, `.svnc` files, file transfer, quality modes, and metrics. |
| [Linux server guide](docs/linux-install.md) | Installation, connection details, service management, and configuration. |
| [Headless Linux deployment](deployments/linux/README.md) | Xvfb desktops with Xfce or KDE Plasma. |
| [Development guide](docs/development.md) | Build, test, and backend entry points. |
| [SVNC specification](docs/protocol.md) | SSH subsystem, desktop and file authorization, compatibility, and the v0.1 draft. |
| [Connection file format](docs/connection-file.md) | `.svnc` v1 JSON format, import and export rules. |

## Build from source

The server requires Go 1.26.9 or later. The Viewer uses a separate Go module and requires Go 1.27.3 or later, Node.js, and npm.

```bash
go build -o bin/jumpvnc-server ./cmd/server

cd client
npm --prefix frontend ci
go tool mygo build -skip-dmg
```

See the [development guide](docs/development.md) for platform backends, tests, and packaging.

## Contributing

Issues and pull requests are welcome. For code changes, include tests and update the relevant guide under `docs/`.

## License

Copyright (c) 2014-2026 FIT2CLOUD, All rights reserved.

Licensed under the GNU General Public License version 3 (GPLv3), consistent with the [JumpServer main repository](https://github.com/jumpserver/jumpserver). See [LICENSE](LICENSE) for the full license text.

Third-party components retain their own licenses; see [third-party notices](THIRD_PARTY_NOTICES.md).
