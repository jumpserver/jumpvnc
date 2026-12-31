<div align="center">
  <p><a href="https://github.com/jumpserver/jumpvnc"><img src="../docs/images/jumpvnc-logo.svg" alt="JumpVNC" width="248" /></a></p>

[![GPLv3](https://img.shields.io/github/license/jumpserver/jumpvnc)](../LICENSE)
[![Release](https://img.shields.io/github/v/release/jumpserver/jumpvnc)](https://github.com/jumpserver/jumpvnc/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/jumpserver/jumpvnc/total?label=downloads)](https://github.com/jumpserver/jumpvnc/releases)

**[下载](#下载)** · [快速开始](#快速开始)  |  [English](../README.md) · **简体中文** · [繁體中文](README.zh-hant.md)

</div>

<p>
<a href="../docs/images/overview.mp4" title="点击播放完整实录"><picture>
  <source media="(prefers-reduced-motion: reduce)" srcset="../docs/images/remote-desktop.png" />
  <img src="../docs/images/overview.webp" width="100%" alt="在 macOS 上用 Viewer 连接 Windows，查看画质和缩放选项，上传两份 CSV 文件，再筛选并批量下载。" />
</picture></a>
</p>

<div align="center">

[播放实录 · 20 秒](../docs/images/overview.mp4)  |  [画质与窗口](../docs/viewer.md#画质与窗口) · [文件上传](../docs/viewer.md#文件上传) · [批量下载](../docs/viewer.md#批量下载)

</div>

**JumpVNC** 是 [JumpServer](https://github.com/jumpserver/jumpserver) 团队开发的开源远程桌面工具，可独立使用，也可接入 JumpServer。远程桌面和文件传输共用一条 SSH 连接，默认端口为 `5922`，两者可分别授权。

## 下载

在本机安装 **Viewer**，在要访问的电脑上安装 **Server**。如果远程电脑已安装 Server，只需下载 Viewer。

| 系统 | 本机 · Viewer | 远程电脑 · Server |
| --- | --- | --- |
| Windows | [x64 安装包](https://github.com/jumpserver/jumpvnc/releases/latest/download/jumpvnc-viewer-windows-amd64-setup.exe) | [x64 安装包](https://github.com/jumpserver/jumpvnc/releases/latest/download/jumpvnc-server-windows-amd64-setup.exe) |
| macOS | [Apple Silicon](https://github.com/jumpserver/jumpvnc/releases/latest/download/jumpvnc-viewer-macos-arm64.dmg) · [Intel](https://github.com/jumpserver/jumpvnc/releases/latest/download/jumpvnc-viewer-macos-x64.dmg) | — |
| Linux | [x64](https://github.com/jumpserver/jumpvnc/releases/latest/download/jumpvnc-viewer-linux-amd64.tar.gz) · [ARM64](https://github.com/jumpserver/jumpvnc/releases/latest/download/jumpvnc-viewer-linux-arm64.tar.gz) | [x64](https://github.com/jumpserver/jumpvnc/releases/latest/download/jumpvnc-server-linux-amd64.tar.gz) · [ARM64](https://github.com/jumpserver/jumpvnc/releases/latest/download/jumpvnc-server-linux-arm64.tar.gz) |

[所有版本](https://github.com/jumpserver/jumpvnc/releases) · [SHA-256 校验值](https://github.com/jumpserver/jumpvnc/releases/latest/download/SHA256SUMS) · [Viewer 使用手册](../docs/viewer.md) · [Server 安装与共享](../docs/server.md)

## 快速开始

1. **准备远程电脑。** [Windows](../docs/server.md#windows) 运行安装程序后，以管理员身份打开 Server。[Linux](../docs/server.md#linux) 在图形桌面中解压安装包，进入解压目录执行 `bash install.sh`。记下[服务器地址、完整连接密码和 SSH 主机指纹](../docs/server.md#查看连接信息)。
2. **从本机连接。** 在 Viewer 点击「添加连接」，选择 **SVNC · JumpVNC 服务器**，填写地址和完整连接密码。标准安装使用端口 `5922` 和用户名 `vncuser`。点击「保存并连接」，首次连接时核对指纹，一致后再信任。
3. **传一个文件。** 打开「文件传输」，进入可写目录，点击「上传」并选择本机文件。传输完成后，在远程桌面打开同一目录即可查看。

[通过 JumpServer 连接](../docs/server.md#接入-jumpserver) · [连接已有 VNC 服务器](../docs/viewer.md#普通-vnc-连接) · [连接问题排查](../docs/viewer.md#常见问题)

## 使用指南

<table>
  <tr>
    <td width="50%" align="center" valign="top"><a href="../docs/viewer.md"><img src="../docs/images/connection-manager.png" alt="" width="100%" /><br /><b>Viewer 使用手册</b></a></td>
    <td width="50%" align="center" valign="top"><a href="../docs/server.md"><img src="../docs/images/server.png" alt="" width="100%" /><br /><b>Server 安装与共享</b></a></td>
  </tr>
</table>

- **桌面**　[管理连接](../docs/viewer.md#管理连接) · [多屏与独立窗口](../docs/viewer.md#多显示器与独立窗口) · [共享 RDP 桌面](../docs/server.md#共享-rdp-桌面)
- **部署**　[Linux 安装与管理](../docs/linux-install.md) · [无显示器部署](../deployments/linux/README.md) · [画面水印](../docs/watermark.md)
- **开发**　[构建与测试](../docs/development.md) · [连接文件格式](../docs/connection-file.md) · [SVNC 协议草案](../docs/protocol.md) · [反馈问题](https://github.com/jumpserver/jumpvnc/issues)

JumpVNC 仍处于早期开发阶段，SVNC 规范为 v0.1 草案。

## 许可证

© 2014–2026 FIT2CLOUD · [GNU GPLv3](../LICENSE) · [第三方许可说明](../THIRD_PARTY_NOTICES.md)
