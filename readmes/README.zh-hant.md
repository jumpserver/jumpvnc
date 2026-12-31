<div align="center">
  <p><a href="https://github.com/jumpserver/jumpvnc"><img src="../docs/images/jumpvnc-logo.svg" alt="JumpVNC" width="248" /></a></p>

[![GPLv3](https://img.shields.io/github/license/jumpserver/jumpvnc)](../LICENSE)
[![Release](https://img.shields.io/github/v/release/jumpserver/jumpvnc)](https://github.com/jumpserver/jumpvnc/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/jumpserver/jumpvnc/total?label=downloads)](https://github.com/jumpserver/jumpvnc/releases)

**[下載](#下載)** · [快速開始](#快速開始)  |  [English](../README.md) · [简体中文](README.zh-hans.md) · **繁體中文**

</div>

<p>
<a href="../docs/images/overview.mp4" title="點選播放完整錄影"><picture>
  <source media="(prefers-reduced-motion: reduce)" srcset="../docs/images/remote-desktop.png" />
  <img src="../docs/images/overview.webp" width="100%" alt="在 macOS 上使用 Viewer 連線至 Windows，查看畫質與縮放選項，上傳兩份 CSV 檔案，再篩選並批次下載。" />
</picture></a>
</p>

<div align="center">

[播放實錄 · 20 秒](../docs/images/overview.mp4)  |  [畫質與視窗](../docs/viewer.md#画质与窗口) · [檔案上傳](../docs/viewer.md#文件上传) · [批次下載](../docs/viewer.md#批量下载)

</div>

**JumpVNC** 是 [JumpServer](https://github.com/jumpserver/jumpserver) 團隊開發的開放原始碼遠端桌面工具，可獨立使用，也能整合 JumpServer。遠端桌面與檔案傳輸共用一條 SSH 連線，預設連接埠為 `5922`，兩者可分別授權。

## 下載

在本機安裝 **Viewer**，在遠端電腦安裝 **Server**。如果遠端電腦已安裝 Server，只需下載 Viewer。

| 系統 | 本機 · Viewer | 遠端電腦 · Server |
| --- | --- | --- |
| Windows | [x64 安裝程式](https://github.com/jumpserver/jumpvnc/releases/latest/download/jumpvnc-viewer-windows-amd64-setup.exe) | [x64 安裝程式](https://github.com/jumpserver/jumpvnc/releases/latest/download/jumpvnc-server-windows-amd64-setup.exe) |
| macOS | [Apple Silicon](https://github.com/jumpserver/jumpvnc/releases/latest/download/jumpvnc-viewer-macos-arm64.dmg) · [Intel](https://github.com/jumpserver/jumpvnc/releases/latest/download/jumpvnc-viewer-macos-x64.dmg) | — |
| Linux | [x64](https://github.com/jumpserver/jumpvnc/releases/latest/download/jumpvnc-viewer-linux-amd64.tar.gz) · [ARM64](https://github.com/jumpserver/jumpvnc/releases/latest/download/jumpvnc-viewer-linux-arm64.tar.gz) | [x64](https://github.com/jumpserver/jumpvnc/releases/latest/download/jumpvnc-server-linux-amd64.tar.gz) · [ARM64](https://github.com/jumpserver/jumpvnc/releases/latest/download/jumpvnc-server-linux-arm64.tar.gz) |

[所有版本](https://github.com/jumpserver/jumpvnc/releases) · [SHA-256 校驗值](https://github.com/jumpserver/jumpvnc/releases/latest/download/SHA256SUMS) · [Viewer 使用手冊](../docs/viewer.md) · [Server 安裝與共用](../docs/server.md)

## 快速開始

1. **設定遠端電腦。** [Windows](../docs/server.md#windows) 執行安裝程式後，以系統管理員身分開啟 Server。[Linux](../docs/server.md#linux) 在圖形桌面中解壓縮安裝套件，進入解壓縮目錄後執行 `bash install.sh`。記下[伺服器位址、完整連線密碼與 SSH 主機指紋](../docs/server.md#查看连接信息)。
2. **從本機連線。** 在 Viewer 點選「添加连接」，選擇 **SVNC · JumpVNC 服务器**，填入位址及完整連線密碼。標準安裝使用連接埠 `5922` 與使用者名稱 `vncuser`。點選「保存并连接」，首次連線時核對指紋，確認一致後再信任。
3. **傳送檔案。** 開啟「文件传输」，進入可寫入的目錄，點選「上传」並選擇本機檔案。傳輸完成後，在遠端桌面開啟同一目錄即可查看。

[透過 JumpServer 連線](../docs/server.md#接入-jumpserver) · [連線至現有 VNC 伺服器](../docs/viewer.md#普通-vnc-连接) · [疑難排解](../docs/viewer.md#常见问题)

## 使用指南（簡體中文）

<table>
  <tr>
    <td width="50%" align="center" valign="top"><a href="../docs/viewer.md"><img src="../docs/images/connection-manager.png" alt="" width="100%" /><br /><b>Viewer 使用手冊</b></a></td>
    <td width="50%" align="center" valign="top"><a href="../docs/server.md"><img src="../docs/images/server.png" alt="" width="100%" /><br /><b>Server 安裝與共用</b></a></td>
  </tr>
</table>

- **桌面**　[管理連線](../docs/viewer.md#管理连接) · [多螢幕與獨立視窗](../docs/viewer.md#多显示器与独立窗口) · [共用 RDP 桌面](../docs/server.md#共享-rdp-桌面)
- **部署**　[Linux 安裝與管理](../docs/linux-install.md) · [無螢幕部署](../deployments/linux/README.md) · [畫面浮水印](../docs/watermark.md)
- **開發**　[建置與測試](../docs/development.md) · [連線檔案格式](../docs/connection-file.md) · [SVNC 協定草案](../docs/protocol.md) · [回報問題](https://github.com/jumpserver/jumpvnc/issues)

JumpVNC 仍處於開發初期，SVNC 規格為 v0.1 草案。

## 授權條款

© 2014–2026 FIT2CLOUD · [GNU GPLv3](../LICENSE) · [第三方授權聲明](../THIRD_PARTY_NOTICES.md)
