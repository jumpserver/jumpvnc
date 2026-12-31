[← JumpVNC](../../readmes/README.zh-hans.md) · [服务端指南](../../docs/server.md) · [准备环境](#准备环境) · [启动](#启动桌面) · [连接](#连接桌面)

# 无显示器 Debian 的 X11 测试桌面

该示例在独立普通用户 `svnc` 下，通过 Xvfb 创建 1600×900 的 X11 桌面，支持 Xfce 和 KDE Plasma 6。自建 LibVNCServer 后端共享此桌面，Go Agent 提供 SSH 和 SFTP。适用于无显示器测试机；不提供多个登录用户的动态桌面分配。

此手动部署示例使用 SSH 公钥和独立 VNC 密码。使用标准安装包和当前独立 Viewer 时，请按[Linux 单密码接入说明](../../docs/linux-install.md)操作。

## 准备环境

两种桌面共用 `dbus-x11 xinit xvfb xauth x11-utils xfonts-base`。Debian 13 的 Xfce 方案安装 `xfce4 xfce4-terminal`；可配合 `desktop-base greybird-gtk-theme elementary-xfce-icon-theme fonts-noto-cjk` 提供桌面主题、图标和中文字体。后端构建依赖及凭据准备见 [Linux 后端说明](../../desktop/linux/README.md)。

Plasma 6 可安装 `kde-plasma-desktop kwin-x11 konsole dolphin systemsettings plasma-systemmonitor breeze-gtk-theme libgl1-mesa-dri`，使用 `--no-install-recommends` 时需明确安装 `kwin-x11`。此部署使用 `startplasma-x11`，不启用 Wayland 会话。

## 目录布局

| 路径 | 用途 |
| --- | --- |
| `/opt/svnc/bin/jumpvnc-server` | Go Agent |
| `/opt/svnc/backends/linux/svnc-desktop` | 本机编译的 LibVNCServer 后端 |
| `/opt/svnc/state/config.yaml` | 私有配置 |
| `/opt/svnc/state/ssh_host_ed25519_key` | SSH 主机私钥，重启时保留 |
| `/opt/svnc/state/authorized_keys` | 客户端公钥 |
| `/opt/svnc/state/vnc-password.txt` | 独立 VNC 密码 |
| `/home/svnc` | 默认 SFTP 根目录（Agent 运行账户的 HOME） |
| `/run/svnc-x11/Xauthority` | 每次桌面启动时生成的 X11 cookie |
| `/etc/default/svnc-desktop` | 可选桌面选择：`SVNC_DESKTOP=xfce` 或 `SVNC_DESKTOP=plasma` |

使用 `configs/linux.example.yaml`，将 `ssh.listen` 改为 `127.0.0.1:5922`，保留 `sftp.root: "~"`（也可省略），后端可执行文件设为上表绝对路径。二进制由 root 管理；state 由 svnc 所有、目录权限 0700，凭据和配置权限 0600。配置及凭据放在 HOME 之外。svnc 无 sudo 授权。

## 启动桌面

将本目录中的 [`start-desktop.sh`](start-desktop.sh) 和 [`wait-desktop.sh`](wait-desktop.sh) 分别安装为 `/usr/local/libexec/svnc-start-desktop` 和 `/usr/local/libexec/svnc-wait-desktop`，由 root 所有、权限 0755；将两个 service 文件安装到 `/etc/systemd/system/`。准备好普通用户、二进制、配置、凭据后运行：

```sh
systemctl daemon-reload
systemctl enable --now svnc-desktop-session svnc-agent
systemctl status svnc-desktop-session svnc-agent
journalctl -u svnc-desktop-session -u svnc-agent -f
```

脚本默认启动 Xfce；将 `svnc-desktop.example` 安装为 `/etc/default/svnc-desktop` 并修改该变量后可切换。先停止 Agent 和桌面，再启动二者：

```sh
systemctl stop svnc-agent svnc-desktop-session
systemctl start svnc-desktop-session svnc-agent
```

Plasma 使用此服务的私有 D-Bus 会话；可通过 `runuser -u svnc -- kwriteconfig6 --file startkderc --group General --key systemdBoot false` 明确使用经典会话启动，保持桌面进程归该 systemd 服务管理。

## 连接桌面

Xvfb 只使用 Unix socket 和私有 Xauthority，VNC 只监听 `127.0.0.1:5900`。保留系统 SSH 作为跳板即可，无需在公网开放 5922/5900。使用支持公钥模式的客户端连接 Agent `127.0.0.1:5922`，配置系统 SSH 跳板、Agent 用户 `vncuser`、客户端私钥和可信主机公钥。桌面认证使用单独配置的 VNC 密码。

停止测试环境用 `systemctl stop svnc-agent svnc-desktop-session`；重新启动用 `systemctl start svnc-desktop-session svnc-agent`。重启桌面会终止该虚拟会话中的应用；仅重启 svnc-agent 会中断远程连接并保留桌面应用。

[返回首页](../../readmes/README.zh-hans.md)
