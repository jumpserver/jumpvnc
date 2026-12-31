[← JumpVNC](../readmes/README.zh-hans.md) · [服务端指南](server.md) · [配置示例](#配置示例) · [与 JumpServer 集成](#与-jumpserver-集成)

# 画面水印

在 Windows 服务端以管理员身份打开「设置 → 画面水印」，勾选「启用水印」。右侧在纯灰背景上实时预览直连水印，使用模拟连接信息。仅修改水印时，点击「保存水印」后，当前直连会话会自动刷新水印，连接编号和开始时间保持不变。直连水印默认关闭。

## 配置示例

也可直接在配置的 `vnc` 下修改以下内容。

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

## 与 JumpServer 集成

通过支持[水印扩展](protocol.md#36-服务端画面水印jumpvnc-可选扩展)的 NEC 连接时，水印的开关、内容和样式以 Core 为准。Core 关闭水印时，即便本机开启了水印，该连接也不会显示。NEC 启动时和每隔 30 秒读取一次配置，首次获取成功前暂用本机设置，此后读取失败保留上次有效配置。

服务端复用 SVNC 凭据，不单独验证 NEC。持有相同凭据并获准访问桌面的客户端也能修改或关闭自己会话的水印。请勿仅凭水印文字认定操作者身份。

升级时需一起更新 Agent 和内置桌面程序。之后修改水印开关、文字、颜色、字号、位置、不透明度或时间显示均无需重启服务。字号按远端桌面像素计算，文字过长时会缩小以适应画面。其他配置仍按原有方式生效。

[返回首页](../readmes/README.zh-hans.md)
