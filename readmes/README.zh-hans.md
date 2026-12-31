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

Viewer 界面支持简体中文和 English，首次启动跟随系统语言，其他语言回退到简体中文；可在连接管理页右上角的「设置」中切换语言，之后打开的桌面沿用该选择。Windows 服务端管理窗口目前仍为中文界面，本文保留实际界面文字。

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
| **SSH 认证** | 用一个连接密码访问远程桌面和文件。SSH 校验主机身份并加密传输，桌面和文件权限分别配置。 |
| **连接文件** | 导出和导入 `.svnc` 连接文件，文件中不包含密码、私钥或主机信任状态。 |
| **视频编码** | Windows 和 Linux 支持 H.264，优先使用硬件编码，失败时回退软件编码；文字办公可切换清晰模式。 |
| **远端声音** | Windows 服务端可将默认播放设备的系统声音推送到 Viewer。 |

Windows 默认仅共享物理控制台的主显示器，也可共享全部显示器或优先共享活动 RDP 会话。DXGI 采集不支持旋转屏。

Linux X11 共享整个根窗口，支持 RandR 1.5 及以上版本时，Viewer 可以单独查看其中一块屏幕。Wayland 仅共享已授权的单个输出，Hyprland/wlroots 使用原生协议，GNOME/KDE Plasma 6 使用 xdg-desktop-portal + PipeWire。Linux 暂不支持音频。

## 应用场景

- **远程办公与运维**：从 macOS、Windows 或 Linux 访问远程桌面，操作业务软件、排查问题，并在本机与远程机器之间复制文本、上传和下载文件。
- **给 VNC 补上文件传输**：远程桌面操作时，直接将本机文件上传到远端，或将远端文件下载到本机，无需再单独打开文件传输工具。
- 桌面和文件传输**共用一个端口**，方便按访问来源配置防火墙。
- **无显示器的 Linux 桌面**：配合 Xvfb 提供远程图形环境，运行开发工具或图形化管理程序。见 [无显示器部署说明](../deployments/linux/README.md)。

## 平台支持

| 角色 | 平台 | 说明 |
| --- | --- | --- |
| 客户端 | macOS | 提供 Apple Silicon 和 Intel 两种架构的 DMG 安装包。 |
| 客户端 | Windows | amd64，需要 Microsoft Edge WebView2 Runtime。 |
| 客户端 | Linux | amd64 / arm64，需要 GTK 3 和 WebKitGTK。 |
| 服务端 | Windows | x64，Windows 10 或更高版本，可共享控制台或活动 RDP 会话。 |
| 服务端 | Linux | amd64 / arm64，需要 systemd 用户服务和 X11 或 Wayland 会话。 |

## 快速开始

下载包已包含服务端程序、桌面后端及部署脚本，无需安装 Go、Node.js 或编译工具。首次安装会生成 SSH 主机密钥和一个连接密码。标准 SVNC 安装使用固定用户名 `vncuser`，独立 Viewer 和 JumpServer 都使用这个完整的连接密码，无需客户端私钥或单独的 VNC 密码。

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
2. 从开始菜单打开 **JumpVNC Server**。如果没有「设置」，右键点击托盘图标，选择「以管理员身份管理」并确认授权。
3. 在「设置 → JumpServer 接入」点击每行右侧的复制图标，分别复制服务器地址、协议、端口、用户名或连接密码。有多个地址时，先选择需要的地址。独立连接时也从这里复制密码。
4. 在「设置 → 高级设置 → SSH 连接」查看主机密钥指纹。「复制连接信息」只复制连接参数和指纹，密码需单独复制。

默认文件目录为公用文档下的 `JumpVNC Files`。

`JumpVNC` 服务随系统启动。关闭管理窗口、退出托盘、注销或切换用户后，服务继续接受 SSH 和 SFTP 连接。卸载会移除服务和防火墙规则，保留用户配置及文件。

#### Windows 多屏共享

内置桌面服务默认选择「仅主屏」。如需共享多屏，以管理员身份打开 **设置 → 连接设置 → 共享屏幕**，选择 **全部屏幕**，点击「保存并重启服务」。重启会断开当前连接。如果服务已停止，点击「保存并启动服务」。

**所有获准的桌面连接都能看到全部共享屏幕**，包括之后接入的显示器。在 Viewer 中选择单屏只改变本地显示范围。

#### 共享 RDP 桌面

Windows 安装版默认共享物理控制台。以管理员身份打开 **设置 → 连接设置 → 桌面来源**，选择 **优先使用远程桌面（RDP）**，点击「保存并重启服务」。如果服务已停止，点击「保存并启动服务」。所有获准的连接都可访问该桌面，包括管理员的 RDP 桌面。需要由桌面用户逐次授权时，请将「确认方式」设为「始终确认」。

多个 RDP 会话同时在线时，服务选择 Windows 列出的最后一个活动 RDP 会话。没有活动 RDP 会话时，服务共享物理控制台，可能显示锁屏。JumpVNC 不会代替用户登录或断开其 RDP 连接。

选择「优先使用远程桌面（RDP）」和「无需确认」后，已连接的 SVNC 会自动切换到当前桌面。切换时画面可能短暂变黑，旧桌面待处理的键鼠输入和剪贴板内容会被丢弃。启用任一连接确认模式后，切换桌面需要重新连接，以便在新桌面上重新判断是否允许访问。分辨率改变时，不支持动态调整画面尺寸的客户端仍需重连。

#### Windows 登录

升级安装时会取消注册旧版 JumpVNC 凭据提供程序，并停用由 JumpVNC 创建的专用本地账号，保留其用户配置和文件。

#### Linux：运行安装脚本

下载对应架构的 tar.gz，在已登录的 X11 或 Wayland 桌面终端解压并安装（以下以 amd64 为例）：

```bash
tar -xzf jumpvnc-server-linux-amd64.tar.gz
cd jumpvnc-server-linux-amd64
bash install.sh
```

脚本按需请求 sudo 权限、安装运行库并配置桌面登录自启。安装结束时会列出地址、端口、用户名和连接密码文件路径。以安装时的桌面用户打开该路径下的 `connection-password.txt`，复制完整的一行密码。执行 `bash /opt/jumpvnc/install.sh --info` 可再次查看连接参数和文件路径。

首次连接前，在被控机上[查看 SSH 主机指纹](../docs/linux-install.md#查看连接信息)。暂时没有图形会话时，可运行 `bash install.sh --no-start`，服务将在下次桌面登录时启动。

当前下载包基于 Debian 13 构建，支持 amd64 / arm64。其他发行版需要提供兼容的 glibc、FFmpeg 及 X11 运行库，包括 libXrandr（Debian 包名为 `libxrandr2`）。服务管理与配置见 [Linux 安装说明](../docs/linux-install.md)，无显示器部署见 [Xvfb 说明](../deployments/linux/README.md)。

### 3. 连接桌面与传输文件

macOS 打开对应芯片的 DMG，将 JumpVNC 拖入「应用程序」；Windows 运行 Viewer 安装程序；Linux 解压后以普通用户运行包内的 `sh install.sh`，或使用包内的 `.deb` / `.rpm` 安装，再从应用菜单打开 JumpVNC。Windows 需要 Microsoft Edge WebView2 Runtime；Linux 需要 GTK 3 和 WebKitGTK，详见 [客户端安装说明](../client/README.md#安装)。

#### 独立 Viewer

1. 添加连接，协议选 **SVNC · JumpVNC 服务器**，填写服务器地址和端口（默认 `5922`），也可直接在「服务器地址」粘贴 `主机名:端口`。「SSH 用户名」保持 `vncuser`。连接名称留空时使用服务器地址。
2. 点击「保存并连接」，按提示输入完整连接密码。Windows 和 macOS 用户也可以在添加时输入密码，勾选「保存连接密码」。
3. 首次连接时，将 Viewer 显示的 SSH 主机指纹与被控机上的指纹核对，一致后再确认信任。

#### 通过 JumpServer

1. 在资产上启用 **SVNC**，使用 JumpServer 能访问的服务器地址和实际端口（默认 `5922`）。
2. 添加一个「密码」类型的账号，用户名填 `vncuser`，密文填完整连接密码。将这个账号授权给用户，用户从资产列表选择该账号连接。

#### 进入桌面后

- 连接到已锁定的 Windows 桌面时，请在远程登录界面手动输入 Windows 账号凭据。
- 服务端上报多屏布局时，打开 Viewer 的「工具 → 显示器」，选择「全部显示器」或其中一块屏幕。点击显示器右侧的图标，可在同一连接中用独立窗口打开该屏。
- 进入桌面后，点击标题栏的“文件传输”浏览远程目录，从本机文件管理器拖入文件上传，或选中文件下载到本机。文件管理需服务端已启用 SFTP。
- 在 Viewer 的“设置”中切换清晰或视频模式，或开关“自动同步文本剪贴板”。“工具 → 剪贴板”显示服务端上报的权限。关闭自动同步后仍可按权限手动收发。
- Windows 服务端的“设置 → 剪贴板”默认允许双向传输。若只允许向远端粘贴命令，取消勾选“允许复制”，保留“允许粘贴”。保存后会重启运行中的服务，当前连接会断开。
- 也可在服务端配置的 `vnc` 下设置 `disable_clipboard_to_local: true` 禁止复制，或设置 `disable_clipboard_to_remote: true` 禁止粘贴。修改配置文件后需重启服务，不影响 SFTP 文件权限。

在 Windows 物理桌面右键点击 JumpVNC 托盘图标，选择 **远程连接**，可查看来源地址、连接时长并断开所选或全部桌面连接。安装为系统服务后，只有以管理员身份打开的窗口才显示「设置」。

更多操作见 [Viewer 使用说明](../client/README.md)。使用公钥和独立 VNC 密码的旧版部署见 [兼容接入](../docs/protocol.md#71-ssh-本地转发)。

### 画面水印

在 Windows 服务端以管理员身份打开「设置 → 画面水印」，勾选「启用水印」。右侧在纯灰背景上实时预览直连水印，使用模拟连接信息。仅修改水印时，点击「保存水印」即可刷新当前直连会话的水印，连接编号和开始时间保持不变。直连水印默认关闭。也可直接在配置的 `vnc` 下修改以下内容。

```yaml
  watermark:
    enabled: true
    text: ""          # 可选的独立文字，留空省略
    hide_hostname: false
    hide_client_ip: false
    hide_code: false
    hide_time: false  # 连接开始时间
    show_server_ip: false
    show_current_time: false
    show_user: false
    show_permission: false
    color: "#FFFFFF"  # 字体颜色，使用带引号的 #RRGGBB
    font_size: 0      # 0 自动适配，固定字号为 1 到 100 像素
    opacity: 12       # 不透明度，1 到 100
    position: tile    # tile、top-left、top-right、bottom-left、bottom-right
```

内置桌面后端在编码前将水印写入发给每位用户的画面，本地显示器不受影响。Viewer 无需升级。直连默认第一行显示主机名称和客户端 IP，第二行显示连接开始时间和随机连接编号。开启审计后可用编号在 `vnc.watermark` 日志中查找对应连接。

八项内容均可独立勾选。启用时至少选一项或填写自定义文字。客户端 IP 和服务端 IP 取自实际 TCP 连接，经过代理或地址转换时可能显示中转地址。登录用户指被控桌面的账号，无法获取时显示「用户未知」。操作权限显示「仅查看」或「远程控制」。两种时间均使用服务端本地时间，当前时间每分钟更新。Linux 使用英文内置标签。

通过支持[水印扩展](../docs/protocol.md#36-服务端画面水印jumpvnc-可选扩展)的 NEC 连接时，水印的开关、内容和样式以 Core 为准。Core 关闭水印时，即便本机开启了水印，该连接也不会显示。NEC 启动时和每隔 30 秒读取一次配置，首次获取成功前暂用本机设置，此后读取失败保留上次有效配置。

服务端复用 SVNC 凭据，不单独验证 NEC。持有相同凭据并获准访问桌面的客户端也能修改或关闭自己会话的水印。请勿仅凭水印文字认定操作者身份。

升级时需一起更新 Agent 和内置桌面程序。之后修改水印开关、文字、颜色、字号、位置、不透明度或时间显示均无需重启服务。字号按远端桌面像素计算，文字过长时会缩小以适应画面。其他配置仍按原有方式生效。

### 升级与改密

JumpVNC Server 不会自动安装更新，服务进程也不会主动联网检查更新。

- **Windows**：右键点击 JumpVNC 托盘图标，选择 **关于 → 检查更新**。正式版托盘程序默认每天检查一次，每位用户都可在「关于」中关闭「自动检查更新」。
- **Linux**：运行 `/opt/jumpvnc/bin/jumpvnc-server --check-update` 手动检查。

Windows 重新运行安装程序，Linux 用原桌面用户运行新包中的 `bash install.sh`。升级会保留原有主机密钥。

- 如果已使用单密码，升级后继续使用原密码。
- 从旧版标准公钥配置升级时，安装程序先备份原配置（Windows 为 `service.yaml.before-password`，Linux 为 `config.yaml.before-password`），再切换到单密码模式。按上文重新获取连接密码。
- 若安装程序提示需检查自定义配置，先核对认证方式和桌面后端。

Windows 在「设置 → 高级设置 → 连接密码」输入新密码，点击「保存并应用」。Linux 按[升级与改密](../docs/linux-install.md#升级与改密)操作。

迁移或改密后，在 JumpServer 资产中为 `vncuser` 配置新密码，确认用户已获该密码账号的授权。独立 Viewer 在「… → 编辑连接」中更新已保存的密码，未保存密码时下次连接输入新密码即可。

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
