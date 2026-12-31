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

The Viewer interface supports English and Simplified Chinese. On first launch it follows the system language and falls back to Simplified Chinese for other languages; use **Settings** at the top right of the connection manager to change it. New desktop sessions use the selected language. The Windows server management window still uses Chinese labels, so this guide keeps those button names in Chinese with English translations.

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
| **SSH authentication** | One connection password covers both services. SSH verifies the host and encrypts traffic. Desktop and file permissions are independent. |
| **Shareable connections** | Export and import `.svnc` connection files. They never contain passwords, private keys, or host trust state. |
| **Video encoding** | H.264 video mode on Windows and Linux, with hardware encoding preferred and software fallback. Switch to Sharp mode for text-heavy work. |
| **Remote audio** | Windows servers stream system audio from the default playback device to the Viewer. |

Windows shares the primary display of the physical console by default. It can also share all displays or follow an active RDP session. DXGI capture does not support rotated displays.

Linux X11 shares the entire root window. With RandR 1.5 or later, Viewer can show individual displays within it. Wayland shares a single authorized output using native protocols on Hyprland/wlroots or xdg-desktop-portal + PipeWire on GNOME/KDE Plasma 6. Linux audio is not supported yet.

## Use cases

- **Remote work and operations**: access a desktop from macOS, Windows, or Linux, run business software, troubleshoot issues, and move text and files between machines.
- **File transfer for VNC**: upload local files and download remote files from the desktop window instead of opening a separate file-transfer tool.
- Open **one TCP port** to approved clients for both desktop access and file transfer.
- **Headless Linux desktops**: pair the Linux server with Xvfb to provide a graphical environment for development or management tools. See [headless deployment](deployments/linux/README.md).

## Platform support

| Role | Platform | Notes |
| --- | --- | --- |
| Viewer | macOS | Separate DMG installers for Apple Silicon and Intel. |
| Viewer | Windows | amd64. Requires Microsoft Edge WebView2 Runtime. |
| Viewer | Linux | amd64 / arm64. Requires GTK 3 and WebKitGTK. |
| Server | Windows | x64, Windows 10 or later. Shares the console or an active RDP session. |
| Server | Linux | amd64 / arm64. Requires systemd user services and an X11 or Wayland session. |

## Quick start

Server packages include the binaries and deployment scripts. You do not need Go, Node.js or a compiler. A fresh install generates an SSH host key and one connection password. Both the standalone Viewer and JumpServer use the fixed SVNC username `vncuser` and the full connection password. No client key or separate VNC password is required.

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
2. Open **JumpVNC Server** from the Start menu. If **设置** (Settings) is missing, right-click the tray icon, choose **以管理员身份管理** (Manage as administrator) and approve the prompt.
3. Open **设置 → JumpServer 接入**. Use the copy icon beside the server address, protocol, port, username or connection password. If several addresses are available, select one first. The standalone Viewer uses the same password.
4. Find the host key fingerprint under **设置 → 高级设置 → SSH 连接** (Settings → Advanced settings → SSH connection). **复制连接信息** (Copy connection info) copies the connection details and fingerprint only. Copy the password separately.

The default file directory is `JumpVNC Files` under Public Documents.

The `JumpVNC` service starts with Windows. With the default access policy, closing the management window, quitting the tray app, signing out, or switching users does not stop SSH or SFTP access. Uninstalling removes the service and firewall rule but keeps user configuration and files.

#### Sharing multiple displays on Windows

The built-in server defaults to **仅主屏** (primary display only). To share all displays, open **设置 → 连接设置 → 共享屏幕** as an administrator and select **全部屏幕** (all displays). Click **保存并重启服务** to restart the running service and disconnect current sessions. If the service is stopped, click **保存并启动服务**.

**Every approved desktop connection receives all shared displays**, including any added later. Selecting one display in Viewer only changes the local view.

#### Sharing an RDP session

In the installed Server, open **设置 → 连接设置 → 桌面来源** and select **优先使用远程桌面（RDP）** to share an active Remote Desktop session. Click **保存并重启服务** or, if the service is stopped, **保存并启动服务**. The default is the physical console.

All approved connections share that desktop, even when the Windows user is an administrator. If several RDP sessions are active, the server selects the last one Windows lists. With no active RDP session, the server shares the console, which may be locked. The server does not sign in or disconnect the RDP user.

With RDP sharing and **无需确认** enabled, existing SVNC connections follow the active desktop. The picture may briefly go black during a switch. The server discards pending input and clipboard data from the old desktop. If either confirmation mode is enabled, reconnect so the new desktop can apply its own policy. Clients that cannot resize the framebuffer must reconnect if the resolution changes.

#### Windows connection confirmation

In the installed Server, open **设置 → 连接设置 → 确认方式**. New installs and upgrades keep **无需确认** (no prompt) unless configured otherwise. **始终确认** requires approval on the unlocked shared desktop. **仅有人使用时确认** prompts on an unlocked shared desktop and admits authenticated connections directly at the lock or sign-in screen. An unknown desktop state denies access in either confirmation mode.

Keep the JumpVNC tray running for prompts. The local user can reject, allow viewing only, or allow control within existing permissions. Unanswered requests expire after 15, 30 (default), or 60 seconds. Reconnecting requires a new decision. Update the Viewer and the relevant JumpServer proxies before enabling this feature. Older clients cannot open a protected desktop or start an independent SFTP session.

#### Windows sign-in

Upgrading unregisters the old JumpVNC Credential Provider and disables the dedicated local account created by JumpVNC. Its profile and files are kept.

#### Linux: run the installer script

Download the tar.gz for your architecture, then extract and install it from a terminal in a signed-in X11 or Wayland desktop session (amd64 shown):

```bash
tar -xzf jumpvnc-server-linux-amd64.tar.gz
cd jumpvnc-server-linux-amd64
bash install.sh
```

The script requests sudo when needed, installs runtime libraries and configures autostart at desktop login. It lists the server addresses, port, username and path to the connection password file. As the desktop user who ran the installer, open `connection-password.txt` at the printed path and copy the entire line. Run `bash /opt/jumpvnc/install.sh --info` to see the connection details and file path again.

If no graphical session is available, run `bash install.sh --no-start`. The service starts at the next desktop login. Before connecting, run the following command on the server as the desktop user to see the SSH host fingerprint.

```bash
ssh-keygen -E sha256 -lf "/var/lib/jumpvnc/$(id -un)/ssh_host_ed25519_key.pub"
```

Server packages are built on Debian 13 for amd64 and arm64. Other distributions need a compatible glibc, FFmpeg, and X11 runtime including libXrandr (`libxrandr2` on Debian). See the [Linux installation guide](docs/linux-install.md) for service management and configuration, and [headless deployment](deployments/linux/README.md) for Xvfb desktops.

### 3. Connect and transfer files

On macOS, open the DMG for your chip and drag JumpVNC into Applications. On Windows, run the setup program. On Linux, extract `jumpvnc-viewer-linux-<arch>.tar.gz` and run `sh install.sh` as a regular user, or install the included `.deb` or `.rpm`, then open JumpVNC from the application menu. Windows requires Microsoft Edge WebView2 Runtime; Linux requires GTK 3 and WebKitGTK. See [Viewer installation](client/README.md#安装) for package details.

#### Standalone Viewer

1. Add a connection, select **SVNC · JumpVNC server** and enter the server address and port (default `5922`). You can paste `host:port` into **Server address**. Leave **SSH username** set to `vncuser`. The connection name defaults to the server address.
2. Click **Save and connect** and enter the full connection password when prompted. On Windows and macOS, you can also enter the password when adding the connection and select **Save connection password**.
3. On first connection, compare the SSH host fingerprint shown in the Viewer with the one on the server. Trust the host only if they match.

#### Through JumpServer

1. Enable **SVNC** on the asset. Use the server address reachable from JumpServer and the configured port (default `5922`).
2. Add one **Password** account with username `vncuser` and the full connection password. Grant users access to that account. They can then select it when connecting from the asset list.

#### After connecting

- On a locked Windows desktop, enter your Windows credentials on the remote sign-in screen.
- When the server reports multiple displays, open **Tools → Displays** and select **All displays** or a single display. Click the icon to the right of a display to open it in a separate window on the same connection.
- After the desktop opens, click **File transfer** in the title bar to browse remote directories. Drag files from your computer into the panel to upload, or select a file and download it. File management requires SFTP to be enabled on the server.
- In Viewer **Settings**, switch between **Sharp** and **Video** modes or turn automatic text clipboard sync on or off. **Tools → Clipboard** shows the permissions reported by the server. With sync off, you can still send or copy text manually in permitted directions.
- In the Windows Server panel, open **Settings → Clipboard**. Both directions are allowed by default. To let users paste commands into the server without copying text back to the Viewer, clear **Allow copy** and keep **Allow paste** selected. Saving restarts the running service and disconnects current sessions.
- In the server configuration under `vnc`, set `disable_clipboard_to_local: true` to block copying or `disable_clipboard_to_remote: true` to block pasting. Restart the service after editing the file. SFTP file permissions are independent.

On the Windows console, right-click the JumpVNC tray icon and choose **远程连接** (Remote connections) to see source addresses and connection durations and to disconnect selected or all desktop sessions. For an installed service, only the elevated management window shows **设置** (Settings).

See the [Viewer guide](client/README.md) for more operations. For legacy deployments using a public key and a separate VNC password, see [SSH tunnel compatibility](docs/protocol.md#71-ssh-本地转发).

### Desktop watermarks

The built-in desktop backend can embed a watermark in each viewer's outgoing pixels. It leaves the physical screen unchanged and requires no Viewer update. Enable **设置 → 画面水印** on Windows or set `vnc.watermark.enabled: true`. The live preview on the right shows unsaved changes against a solid gray background using simulated connection details. Saving refreshes active direct connections without reconnecting. Upgrade the Agent and its built-in desktop backend together. Direct connections have watermarking off by default.

By default, the tiled watermark shows the hostname and client IP above the connection start time and random code at 12% opacity. Set `hide_hostname`, `hide_client_ip`, `hide_time` or `hide_code` under `vnc.watermark` to hide individual fields. Use `show_server_ip`, `show_current_time` (updated every minute), `show_user` (captured desktop account) and `show_permission` to add details. Supply optional `text` on its own line. Keep at least one field or nonblank text when enabled. IPs reflect the TCP endpoints and can include a proxy address. With auditing enabled, look up the code in `vnc.watermark` events.

For direct connections, set `vnc.watermark.color` to a quoted RGB value such as `"#FFFFFF"` (default white). Set `vnc.watermark.font_size` to 0 for automatic sizing (default) or 1–100 for a size in remote desktop pixels. Long labels may shrink to fit.

A [compatible NEC](docs/protocol.md#36-服务端画面水印jumpvnc-可选扩展) uses the Core session template and style. This overrides the local settings for that desktop, even when Core turns the watermark off. NEC checks Core at startup and every 30 seconds. Until the first valid response, the desktop uses local settings. Later failures preserve the last valid policy.

The SSH credentials authorize this override. Any client with the same credentials and desktop access can also replace or disable its own watermark. Do not rely on the displayed text alone to identify the operator.

### Upgrades and password changes

JumpVNC Server never installs updates automatically. The service itself does not contact GitHub to check for updates.

- **Windows** — Right-click the JumpVNC tray icon and choose **关于 → 检查更新** (About → Check for updates). On stable releases, the tray checks once a day by default. Each user can turn off **自动检查更新** (Check automatically) in **关于** (About).
- **Linux** — Run `/opt/jumpvnc/bin/jumpvnc-server --check-update` to check manually.

Run the new Windows installer or run `bash install.sh` from the new Linux package as the original desktop user. The installer keeps the existing host key.

- Single-password installations keep the current password.
- For a standard legacy key-based installation, setup backs up the configuration to `service.yaml.before-password` on Windows or `config.yaml.before-password` on Linux and switches to a single password. Retrieve the connection password as described above.
- If setup flags a custom configuration, review its authentication settings and desktop backend before proceeding.

On Windows, open **设置 → 高级设置 → 连接密码** (Settings → Advanced settings → Connection password), enter a new password and click **保存并应用** (Save and apply). On Linux, edit the file listed by `--info`, keep its permissions at `0600` and run `systemctl --user restart jumpvnc.service`. Use at least 8 characters, up to 1024 UTF-8 bytes, with no control characters.

After migration or a password change, set the new password for `vncuser` on the JumpServer asset and verify that users have access to this password account. In the standalone Viewer, choose **… → Edit connection** to update a saved password or enter the new password the next time you connect.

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
