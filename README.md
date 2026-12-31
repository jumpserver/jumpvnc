<div align="center">
  <p><a href="https://github.com/jumpserver/jumpvnc"><img src="docs/images/jumpvnc-logo.svg" alt="JumpVNC" width="248" /></a></p>

[![GPLv3](https://img.shields.io/github/license/jumpserver/jumpvnc)](LICENSE)
[![Release](https://img.shields.io/github/v/release/jumpserver/jumpvnc)](https://github.com/jumpserver/jumpvnc/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/jumpserver/jumpvnc/total?label=downloads)](https://github.com/jumpserver/jumpvnc/releases)

**[Download](#download)** · [Quick start](#quick-start)<br />
**English** · [简体中文](readmes/README.zh-hans.md) · [繁體中文](readmes/README.zh-hant.md)

</div>

<p>
<a href="docs/images/overview.mp4" title="Play the recording"><picture>
  <source media="(prefers-reduced-motion: reduce)" srcset="docs/images/remote-desktop.png" />
  <img src="docs/images/overview.webp" width="100%" alt="Viewer on macOS connected to Windows. Inspect quality and zoom controls, upload two CSV files, then filter and download both." />
</picture></a>
</p>

<div align="center">

[Play recording · 20s](docs/images/overview.mp4)  |  [Display settings](docs/viewer.md#画质与窗口) · [Upload files](docs/viewer.md#文件上传) · [Batch download](docs/viewer.md#批量下载)

</div>

**JumpVNC** is an open-source remote desktop tool from the [JumpServer](https://github.com/jumpserver/jumpserver) team. Use it on its own or with JumpServer. Desktop access and file transfers share one SSH connection on port `5922` by default. You can grant access to each separately.

## Download

Install **Viewer** on your computer and **Server** on the remote computer. If Server is already installed, you only need Viewer.

| OS | Local · Viewer | Remote · Server |
| --- | --- | --- |
| Windows | [x64 installer](https://github.com/jumpserver/jumpvnc/releases/latest/download/jumpvnc-viewer-windows-amd64-setup.exe) | [x64 installer](https://github.com/jumpserver/jumpvnc/releases/latest/download/jumpvnc-server-windows-amd64-setup.exe) |
| macOS | [Apple Silicon](https://github.com/jumpserver/jumpvnc/releases/latest/download/jumpvnc-viewer-macos-arm64.dmg) · [Intel](https://github.com/jumpserver/jumpvnc/releases/latest/download/jumpvnc-viewer-macos-x64.dmg) | — |
| Linux | [x64](https://github.com/jumpserver/jumpvnc/releases/latest/download/jumpvnc-viewer-linux-amd64.tar.gz) · [ARM64](https://github.com/jumpserver/jumpvnc/releases/latest/download/jumpvnc-viewer-linux-arm64.tar.gz) | [x64](https://github.com/jumpserver/jumpvnc/releases/latest/download/jumpvnc-server-linux-amd64.tar.gz) · [ARM64](https://github.com/jumpserver/jumpvnc/releases/latest/download/jumpvnc-server-linux-arm64.tar.gz) |

[All releases](https://github.com/jumpserver/jumpvnc/releases) · [SHA-256 checksums](https://github.com/jumpserver/jumpvnc/releases/latest/download/SHA256SUMS) · [Viewer guide](docs/viewer.md) · [Server setup and sharing](docs/server.md)

## Quick start

1. **Set up the remote computer.** On Windows, run the installer, open Server as administrator and copy the address and password from **设置 → JumpServer 接入**. Find the SSH host fingerprint under **设置 → 高级设置 → SSH 连接**. On Linux, open a terminal in the desktop session, extract the archive and run `bash install.sh` from the extracted directory. Copy the full line from `connection-password.txt` and [check the fingerprint](docs/server.md#linux-上查看).
2. **Connect from Viewer.** Click **Add connection** and choose **SVNC · JumpVNC server**. Enter the address and full connection password. The defaults are port `5922` and username `vncuser`. Choose **Save and connect**. On first use, verify the displayed fingerprint against the one on the remote computer before trusting it.
3. **Send a file.** Open **File transfer**, go to a writable directory and click **Upload** to select a local file. When the transfer finishes, open the same directory on the remote desktop to find the file.

[Connect through JumpServer](docs/server.md#接入-jumpserver) · [Use an existing VNC server](docs/viewer.md#普通-vnc-连接) · [Troubleshooting](docs/viewer.md#常见问题)

## Guides in Chinese

<table>
  <tr>
    <td width="50%" align="center" valign="top"><a href="docs/viewer.md"><img src="docs/images/connection-manager.png" alt="" width="100%" /><br /><b>Viewer guide</b></a></td>
    <td width="50%" align="center" valign="top"><a href="docs/server.md"><img src="docs/images/server.png" alt="" width="100%" /><br /><b>Server setup and sharing</b></a></td>
  </tr>
</table>

- **Desktop**　[Manage connections](docs/viewer.md#管理连接) · [Multiple displays](docs/viewer.md#多显示器与独立窗口) · [Share an RDP desktop](docs/server.md#共享-rdp-桌面)
- **Deployment**　[Linux setup](docs/linux-install.md) · [Headless desktop](deployments/linux/README.md) · [Watermarks](docs/watermark.md)
- **Development**　[Build and test](docs/development.md) · [Connection files](docs/connection-file.md) · [SVNC specification](docs/protocol.md) · [Report an issue](https://github.com/jumpserver/jumpvnc/issues)

JumpVNC is in early development. The SVNC specification is a v0.1 draft.

## License

© 2014–2026 FIT2CLOUD · [GNU GPLv3](LICENSE) · [Third-party notices](THIRD_PARTY_NOTICES.md)
