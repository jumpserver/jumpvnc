[← JumpVNC](../readmes/README.zh-hans.md) · [Windows](#windows) · [Linux](#linux) · [连接信息](#查看连接信息) · [JumpServer](#接入-jumpserver)

# 服务端指南

在要共享桌面的电脑上[下载 JumpVNC Server](../readmes/README.zh-hans.md#下载)。如果已经安装，直接[查看连接信息](#查看连接信息)。

标准安装只需向 Viewer 或 JumpServer 所在的可信网络开放 TCP `5922`。内部 VNC 端口 `5900` 仅在本机监听。

## Windows

1. 在 Windows 10 或更高版本的 x64 电脑上运行安装程序，按提示授权。
2. 从开始菜单打开 **JumpVNC Server**。如果「设置」页提示需要管理员权限，点击「以管理员身份打开设置」，按 Windows 提示授权。
3. 打开「设置 → 连接设置」，确认要共享的屏幕和桌面来源。默认共享本机主屏，也可以[共享 RDP 桌面](#共享-rdp-桌面)。

<p align="center"><img src="images/server.png" width="680" alt="Windows 服务端的连接设置，可选择共享屏幕、桌面来源和确认方式" /></p>

要共享多块屏幕，将「共享屏幕」改为「全部屏幕」，点击「保存并重启服务」。重启会断开当前连接。若服务已停止，点击「保存并启动服务」。

> **共享范围**　所有获准的连接都能看到全部共享屏幕，包括之后接入的显示器。Viewer 切换到单屏只改变本地显示范围。

默认文件目录为公用文档下的 `JumpVNC Files`。关闭管理窗口或退出托盘后，系统服务仍会运行。卸载时保留用户配置及文件。

## Linux

在已登录的 X11 或 Wayland 桌面中，以当前桌面用户打开终端。以下以 x64 为例，ARM64 请将两处 `amd64` 换成 `arm64`。

```bash
tar -xzf jumpvnc-server-linux-amd64.tar.gz
cd jumpvnc-server-linux-amd64
bash install.sh
```

安装脚本会按需请求 sudo 权限，并设置桌面登录时自动启动。GNOME 或 KDE 首次通过 Portal 共享时，请在远程电脑上确认授权。

- **稍后登录桌面**　改用 `bash install.sh --no-start`，下次登录图形桌面后服务会自动启动。
- **机器没有显示器**　可用 [Xvfb 创建独立桌面](../deployments/linux/README.md)。该手工部署示例使用 SSH 公钥和独立 VNC 密码，与下方标准安装的连接方式不同。

[Linux 系统要求、服务管理与升级](linux-install.md)

## 查看连接信息

标准安装使用 **SVNC** 协议，默认端口为 `5922`，SSH 用户名为 `vncuser`。如果有多个地址，选择 Viewer 或 JumpServer 能访问的那个。

### Windows 上查看

- 在「设置 → JumpServer 接入」分别复制服务器地址和连接密码。使用独立 Viewer 时也从这里获取密码。
- 在「设置 → 高级设置 → SSH 连接」查看主机密钥指纹。「复制连接信息」使用输入框中最新的地址和用户名，包括尚未保存的修改，不包含密码。

### Linux 上查看

在远程电脑上，以安装时的桌面用户执行以下命令。第一行显示连接参数和密码文件路径，第二行显示默认安装的 SSH 主机指纹。

```bash
bash /opt/jumpvnc/install.sh --info
ssh-keygen -E sha256 -lf "/var/lib/jumpvnc/$(id -un)/ssh_host_ed25519_key.pub"
```

打开输出路径中的 `connection-password.txt`，复制完整的一行密码，不要包含换行符。

在本机用 [Viewer 连接桌面](viewer.md)。首次连接时，逐字核对 Viewer 显示的 `SHA256:` 指纹与服务端指纹，一致后再确认信任。

## 共享 RDP 桌面

在 Windows 服务端打开「设置 → 连接设置 → 桌面来源」，选择「优先使用远程桌面（RDP）」。

**获准的用户可能看到管理员的 RDP 桌面。** 如需桌面用户逐次授权，将「确认方式」设为「始终确认」，再点击「保存并重启服务」。若服务已停止，点击「保存并启动服务」。

有多个活动会话时，服务选择 Windows 列出的最后一个活动 RDP 会话。没有活动会话时，回到本机桌面。如果启用了连接确认，切换桌面后需要重新连接。

## 接入 JumpServer

1. 在资产上启用 **SVNC**，填写 JumpServer 能访问的服务器地址和端口。
2. 添加「密码」类型的账号，用户名填 `vncuser`，密文填服务端生成的完整连接密码。
3. 将账号授权给指定用户。用户即可在资产列表中选择该账号连接桌面。

## 升级与改密

- **Windows**　右键点击 JumpVNC 托盘图标，选择「关于 → 检查更新」。下载新版安装程序并运行。要修改密码，在「设置 → 高级设置 → 连接密码」输入新密码，点击「保存并重启服务」。服务已停止时点击「保存并启动服务」。
- **Linux**　运行 `/opt/jumpvnc/bin/jumpvnc-server --check-update` 检查版本。使用原桌面用户安装新包，改密步骤见 [Linux 安装与管理](linux-install.md#升级与改密)。

升级会保留 SSH 主机密钥和已有的单密码。旧版标准公钥配置会先备份为 `service.yaml.before-password`（Windows）或 `config.yaml.before-password`（Linux），再迁移到单密码模式。若安装程序提示检查自定义配置，请先核对认证方式和桌面后端。

Windows 升级还会取消注册旧版 JumpVNC 凭据提供程序，停用由 JumpVNC 创建的专用本地账号，并保留其用户配置和文件。

迁移或改密后，[重新获取连接密码](#查看连接信息)。在 JumpServer 资产中更新 `vncuser` 的密码并核对账号授权。在独立 Viewer 中，通过「… → 编辑连接」更新已保存的密码。

[设置画面水印](watermark.md) · [Viewer 使用手册](viewer.md) · [返回首页](../readmes/README.zh-hans.md)
