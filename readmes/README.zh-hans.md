<div align="center">
  <a href="https://github.com/jumpserver/jumpvnc"><img src="../docs/images/jumpvnc-icon.png" alt="JumpVNC" width="128" /></a>

# JumpVNC

**SSH + VNC，让远程桌面与文件上传下载共用一个安全连接。**

[![License](https://img.shields.io/github/license/jumpserver/jumpvnc?label=license)](../LICENSE)
[![Release](https://img.shields.io/github/v/release/jumpserver/jumpvnc?label=release)](https://github.com/jumpserver/jumpvnc/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/jumpserver/jumpvnc/total?label=downloads)](https://github.com/jumpserver/jumpvnc/releases)

[English](../README.md) · [中文(简体)](README.zh-hans.md) · [中文(繁體)](README.zh-hant.md)

</div>

## 什么是 JumpVNC？

JumpVNC 是 JumpServer 团队开发的远程桌面工具。VNC 提供桌面操作，SSH 提供身份认证、加密与连接复用，SFTP 提供文件上传下载。在同一个 Viewer 窗口中即可操作远程桌面、同步文本和传输文件。

提供 macOS、Windows、Linux 客户端，以及 Windows、Linux 服务端。JumpVNC 是产品名，SVNC 是接入协议名，可独立使用，无需部署 JumpServer。

Viewer 界面支持简体中文和 English，首次启动跟随系统语言，其他语言回退到简体中文；可在连接管理页右上角的「设置」中切换语言，之后打开的桌面标签页沿用该选择。Windows 服务端管理窗口目前仍为中文界面，本文保留实际界面文字。

JumpVNC 仍在早期开发阶段，[SVNC 规范](../docs/protocol.md) 为 v0.1 草案，v1.0 之前可能调整。

## 界面截图

<p align="center">
  <img src="../docs/images/connection-manager.png" alt="JumpVNC 连接管理" width="49%" />
  <img src="../docs/images/remote-desktop.png" alt="通过 JumpVNC 访问 Windows 桌面" width="49%" />
</p>

## 功能特点

| 特点 | 使用体验 |
| --- | --- |
| **单端口** | SSH 承载 VNC 桌面与 SFTP 文件传输，默认只需开放 TCP `5922`。 |
| **文件传输** | 在桌面窗口中浏览远程目录，从本机拖放上传，或选择文件下载，无需依赖 VNC 文件传输扩展。 |
| **SSH 认证** | 公钥认证、主机校验与传输加密，桌面和文件权限分别配置。 |
| **连接文件** | 导出和导入 `.svnc` 连接文件，文件中不包含密码、私钥或主机信任状态。 |
| **视频编码** | Windows 和 Linux 支持 H.264，优先使用硬件编码，失败时回退软件编码；文字办公可切换清晰模式。 |
| **远端声音** | Windows 服务端可将默认播放设备的系统声音推送到 Viewer。 |

Linux 当前仅支持 X11，Wayland 会话会被拒绝。Windows 共享物理控制台桌面。多个连接访问同一个桌面。两个平台均不支持选择显示器，Windows 还不支持旋转屏；Linux 暂不支持音频。

## 应用场景

- **远程办公与运维**：从 macOS、Windows 或 Linux 访问远程桌面，操作业务软件、排查问题，并在本机与远程机器之间复制文本、上传和下载文件。
- **给 VNC 补上文件传输**：远程桌面操作时，直接将本机文件上传到远端，或将远端文件下载到本机，无需再单独打开文件传输工具。
- **简化网络接入**：桌面和文件共用一个 TCP 端口，适合希望减少防火墙开放端口、使用 SSH 公钥管理访问的环境。
- **无显示器的 Linux 桌面**：配合 Xvfb 提供远程图形环境，运行开发工具或图形化管理程序。见 [无显示器部署说明](../deployments/linux/README.md)。

## 平台支持

| 角色 | 平台 | 说明 |
| --- | --- | --- |
| 客户端 | macOS | 提供 Apple Silicon 和 Intel 两种架构的 DMG 安装包。 |
| 客户端 | Windows | amd64，需要 Microsoft Edge WebView2 Runtime。 |
| 客户端 | Linux | amd64 / arm64，需要 GTK 3 和 WebKitGTK。 |
| 服务端 | Windows | x64，Windows 10 或更高版本，共享物理控制台桌面。 |
| 服务端 | Linux | amd64 / arm64，需要 systemd 用户服务和 X11 会话。 |

## 快速开始

下载包已包含服务端程序、桌面后端及部署脚本，无需安装 Go、Node.js 或编译工具。安装程序会自动生成连接凭据，也可在安装后改用已有 SSH 公钥。

### 1. 下载

打开 [GitHub Releases](https://github.com/jumpserver/jumpvnc/releases/latest)，下载对应平台的安装包。各安装包的 SHA-256 校验值列在同一份 `SHA256SUMS` 中。

| 用途 | 平台 | 下载产物 |
| --- | --- | --- |
| 客户端 | macOS（Apple Silicon） | `jumpvnc-viewer-macos-arm64.dmg` |
| 客户端 | macOS（Intel） | `jumpvnc-viewer-macos-x64.dmg` |
| 客户端 | Windows（amd64） | `jumpvnc-viewer-windows-amd64-setup.exe` |
| 客户端 | Linux（amd64 / arm64） | `jumpvnc-viewer-linux-amd64.tar.gz` / `jumpvnc-viewer-linux-arm64.tar.gz` |
| 服务端 | Linux（amd64 / arm64） | `jumpvnc-server-linux-amd64.tar.gz` / `jumpvnc-server-linux-arm64.tar.gz` |
| 服务端 | Windows（amd64） | `jumpvnc-server-windows-amd64-setup.exe` |

### 2. 安装服务端

服务端默认只需向客户端开放 TCP `5922`，内部 VNC 端口 `5900` 保持回环监听。

#### Windows：双击安装

1. 双击 `jumpvnc-server-windows-amd64-setup.exe`，按提示授权安装。安装程序会准备 Visual C++ 运行库、初始化配置、注册 `JumpVNC` 系统服务，并添加防火墙规则。
2. 安装完成后从开始菜单打开 **JumpVNC Server** 管理窗口。主机密钥、连接密钥和 VNC 密码均已自动生成，默认 SSH 用户名为 `vncuser`，SSH 端口为 `5922`。文件目录默认为公用文档下的 `JumpVNC Files`。
3. 打开「设置 → JumpServer 接入」，在 JumpServer 的**同一个 SVNC 资产上创建两个账号**。
   - **隧道账号**选「SSH 密钥」，填写页面显示的 SSH 用户名（默认 `vncuser`），点击「复制 SSH 私钥」填写私钥。默认隧道账号保留为非特权账号。
   - **桌面账号**选「密码」，名称和用户名可填 `vnc-desktop`，点击「复制 VNC 密码」填写密码。将桌面账号授权给用户，连接时选择该账号。若改过 SSH 用户名，还需授权隧道账号。更改服务端 VNC 密码后，同步更新桌面账号的密码。
4. 在「设置 → 高级设置 → SSH 连接」点击“复制连接信息”获取地址、端口、用户名、密码和主机指纹；在「授权公钥」点击“复制连接私钥”获取客户端使用的 SSH 私钥。

双击托盘图标可随时打开管理窗口，修改用户名、监听地址、授权公钥、VNC 密码、文件目录及读写权限，保存后自动应用。也可替换授权公钥，改用已有的客户端密钥。

`JumpVNC Server` 服务随系统启动。关闭管理窗口、退出托盘、注销或切换用户后，服务继续接受 SSH 和 SFTP 连接。切换物理控制台时，旧桌面连接结束，服务会为当前控制台启动新的抓屏进程；在 Viewer 中重新连接即可访问当前登录界面或已获授权的桌面。再次运行安装程序可升级，保留已有配置与凭据。卸载会移除服务和防火墙规则，保留用户配置及文件。

#### Windows 控制台登录（可选）

如需从 Viewer 登录 Windows，在安装时勾选 **Enable Windows console sign-in from JumpVNC**，启用可选的 Windows 凭据提供程序（Credential Provider）。默认连接共享物理控制台，未启用此组件也能查看桌面并在 Windows 登录界面手动输入凭据。两种方式的画面和键鼠都通过 VNC 传输，无需开启 RDP。

如需自动进入专用桌面，管理员可在 Windows console sign-in 选项下勾选 **Use a dedicated standard local account (JumpVNCUser) with a device-generated password**。每台机器创建普通本地用户 `JumpVNCUser`，随机密码通过 Windows DPAPI 加密，只保存在服务端。Viewer 留空 Windows 账号，使用该安装生成的 SSH 连接私钥和 VNC 密码连接。升级会复用原账号和密钥；取消勾选或卸载会禁用专用账号，保留用户文件。同名的既有账号不会被接管。

Viewer 会等到 Windows 确认目标账号的控制台桌面已解锁，再显示画面并启用操作。无人登录时可登录目标账号，该账号已锁屏时可解锁自己的桌面。如果其他账号正在使用物理控制台，专用桌面也遵循 Windows 用户切换流程。下面以切换到 `wrd` 为例；要授权切换到专用桌面，将目标账号填为 `JumpVNCUser`。由当前桌面用户在自己的 PowerShell 中执行，授权仅对该目标账号的 SID 生效。

```powershell
$target = (Get-LocalUser -Name 'wrd' -ErrorAction Stop).SID.Value
if (!(Test-Path 'HKCU:\Software\JumpVNC')) { New-Item 'HKCU:\Software\JumpVNC' | Out-Null }
New-ItemProperty 'HKCU:\Software\JumpVNC' -Name AllowConsoleSwitchToSID -Value $target -PropertyType String -Force | Out-Null
```

服务端先验证目标账号的 Windows 交互登录凭据，当前用户的 JumpVNC 托盘随后请求 Windows 锁屏。Windows 提供目标用户的登录磁贴时，凭据提供程序提交该用户的凭据，原用户的程序继续运行。此功能要求更新服务、托盘和凭据提供程序，并允许 Windows 快速用户切换。

如果凭据提供程序日志依次出现 `pipe.opened.unlock` 和 `tile.console_mismatch`，Windows 正在要求解锁原账号。此时由控制台用户在 Ctrl+Alt+Del 安全界面选择 **切换用户**，再从 Viewer 连接目标账号。原会话和其中的程序会保留。Windows 要求额外验证或有其他 Viewer 占用连接时，自动切换也会停止。撤销授权可执行：

```powershell
Remove-ItemProperty 'HKCU:\Software\JumpVNC' -Name AllowConsoleSwitchToSID
```

#### Linux：运行安装脚本

下载对应架构的 tar.gz，在已登录的 X11 桌面终端解压并安装（以下以 amd64 为例）：

```bash
tar -xzf jumpvnc-server-linux-amd64.tar.gz
cd jumpvnc-server-linux-amd64
bash install.sh
```

脚本以当前桌面用户运行，按需请求 sudo 权限，安装程序、准备运行库、生成密钥和密码，并配置桌面登录自启。安装结束会显示连接信息和私钥文件位置；升级时重新运行新包中的脚本，原配置与凭据会保留。暂时没有已登录的图形会话时，可运行 `bash install.sh --no-start`，安装后等待下次 X11 桌面登录自动启动。

当前下载包基于 Debian 13 构建，支持 amd64 / arm64。其他发行版需要提供兼容的 glibc、FFmpeg 及 X11 运行库。服务管理与配置见 [Linux 安装说明](../docs/linux-install.md)，无显示器部署见 [Xvfb 说明](../deployments/linux/README.md)。

### 3. 连接桌面与传输文件

1. macOS 打开对应芯片的 DMG，将 JumpVNC 拖入「应用程序」；Windows 运行 Viewer 安装程序；Linux 解压后以普通用户运行包内的 `sh install.sh`，或使用包内的 `.deb` / `.rpm` 安装，再从应用菜单打开 JumpVNC。Windows 需要 Microsoft Edge WebView2 Runtime；Linux 需要 GTK 3 和 WebKitGTK，详见 [客户端安装说明](../client/README.md#安装)。
2. 协议选择 **SVNC**，填写服务器地址和端口（默认 `5922`）。「高级设置」中的 **SSH 用户名**（默认 `vncuser`）用于连接 JumpVNC 服务。若需指定私钥，可从 Windows 管理窗口复制连接私钥并保存为本机文件，或使用 Linux 安装输出指示的文件，然后点击「选择文件」。留空时使用本机 SSH 身份，加密私钥需先加入 SSH agent。
3. 首次连接时核对服务端的 SSH 主机指纹，并按提示输入 **VNC 密码**。Windows 服务端可通过「复制连接信息」获取 VNC 密码。Linux 服务端的桌面密码保存在配置目录的 `vnc-password.txt`。
4. 使用 Windows 登录组件时，在 Viewer 主表单填写 **Windows 账号**（例如 `.\Administrator`）和该本机账号的 **Windows 密码**，macOS 可选择在本机钥匙串中记住密码。未启用专用账号时，留空 Windows 账号即可普通连接。Viewer 完成 SSH 和 VNC 认证后，才能请求 Windows 登录。
5. 进入桌面后，点击“文件管理”浏览远程目录，从本机文件管理器拖入文件上传，或选中文件下载到本机。文件管理需服务端已启用 SFTP。
6. 按需在“设置”中切换清晰或视频模式。当前窗口激活时，文本剪贴板自动双向同步。

在 Windows 物理桌面右键 JumpVNC 托盘图标，选择 **远程连接**，可查看来源地址、连接时长并断开所选或全部桌面连接。打开管理窗口会直接进入「当前连接」。服务操作、凭据和文件传输配置在「设置」页。

更多操作见 [Viewer 使用说明](../client/README.md)。已有 VNC Viewer 的 SSH 隧道接入方式见 [兼容接入](../docs/protocol.md#71-ssh-本地转发)。

### 远端声音（Windows）

在已连接的 Viewer 顶部打开“声音”，勾选“播放远端声音”，可用滑块调节本机播放音量。需要服务端和 Viewer 都支持声音。服务端采集当前 Windows 默认播放设备的系统声音；关闭播放、断开连接或锁屏会停止该连接的音频。首次连接默认静音，无需开启麦克风或额外端口。

## 文档

| 文档 | 内容 |
| --- | --- |
| [Viewer 使用说明](../client/README.md) | 安装、连接管理、`.svnc` 文件、文件传输、画质与性能指标。 |
| [Linux 安装说明](../docs/linux-install.md) | 安装、连接信息、服务管理与配置。 |
| [无显示器部署](../deployments/linux/README.md) | 使用 Xvfb 和 Xfce / KDE Plasma 提供桌面。 |
| [开发指南](../docs/development.md) | 源码构建、测试与后端入口。 |
| [SVNC 规范](../docs/protocol.md) | SSH 子系统、桌面与文件授权、兼容方式及 v0.1 草案。 |
| [连接文件格式](../docs/connection-file.md) | `.svnc` v1 JSON 格式、导入与导出规则。 |

## 从源码构建

服务端需要 Go 1.26.9 或更新版本。客户端使用独立的 Go 模块，需要 Go 1.27.3 或更新版本、Node.js 和 npm。

```bash
go build -o bin/jumpvnc-server ./cmd/server

cd client
npm --prefix frontend ci
go tool mygo build -skip-dmg
```

平台后端、测试与打包方式见 [开发指南](../docs/development.md)。

## 参与贡献

欢迎提交 Issue 和 Pull Request。代码变更请补充测试，并同步更新 `docs/` 下的相关文档。

## 许可证

Copyright (c) 2014-2026 FIT2CLOUD, All rights reserved.

本项目基于 GNU General Public License version 3（GPLv3）许可，与 [JumpServer 主仓库](https://github.com/jumpserver/jumpserver) 一致。完整许可文本请参阅 [LICENSE](../LICENSE)。

第三方组件保留其各自许可，见 [第三方许可说明](../THIRD_PARTY_NOTICES.md)。
