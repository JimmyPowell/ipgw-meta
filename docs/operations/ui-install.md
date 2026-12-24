# 桌面客户端与 WebUI 安装指南

在 [GitHub Releases](https://github.com/UnbalancedCat/ipgw-meta/releases) 中选择目标 `ui-v*` 版本。个人电脑通常安装 `ipgw-gui`，服务器可选独立 `ipgw-web` 或 [Docker 部署](../dockerhub.md)。命令行客户端使用[独立安装包](offline-install.md)。

## 选包与校验

| 平台 | 桌面 GUI | 独立 WebUI |
|---|---|---|
| Windows x64 | `ipgw-gui-windows-amd64.zip` | `ipgw-web-windows-amd64.zip` |
| macOS Apple Silicon | `ipgw-gui-darwin-arm64.zip` | `ipgw-web-darwin-arm64.tar.gz` |
| Linux x64 | `ipgw-gui-linux-amd64.deb` 或 `ipgw-gui-linux-amd64.tar.gz` | `ipgw-web-linux-amd64.tar.gz` |
| Linux arm64 | 暂无 | `ipgw-web-linux-arm64.tar.gz` |

从同一版本下载 `SHA256SUMS` 和所需文件。在 PowerShell 中用 `Get-FileHash -Algorithm SHA256 文件名`，在 Linux 用 `sha256sum 文件名`，在 macOS 用 `shasum -a 256 文件名` 比对。手动安装时解压对应归档，Debian / Ubuntu 优先安装 .deb 包以自动处理依赖。Windows GUI 需要 WebView2。

发现校验不符或系统安全警告时，请停止运行，复核发布来源、文件名和校验值。保留防护设置，向维护者反馈版本、平台和脱敏后的告警信息。

在 Debian / Ubuntu 上，桌面安装脚本优先用 APT 安装 `.deb` 到 `/usr/bin/ipgw-gui`，同时处理 GTK4 和 WebKitGTK 依赖。包内提供 Ubuntu 24.04+ 的 WebKitGTK 沙箱配置。显式指定 `--bin-dir` 或没有 APT 时使用压缩包。Linux arm64 可运行 WebUI，桌面包目前仅提供 x64。

## 使用安装脚本

从同一发布页下载安装脚本并校验。以下示例适用于 `ui-v0.2.3-beta` 发布后，其他版本请替换标签。默认安装桌面 GUI。

**Windows PowerShell**

```powershell
.\install-ui.ps1 -Version ui-v0.2.3-beta
```

**Linux 或 macOS**

```sh
bash ./install-ui.sh --version ui-v0.2.3-beta
```

独立 WebUI 在命令末尾添加 `-Component web` 或 `--component web`。同时安装两者时将 `web` 换成 `all`。远程部署前请阅读 [WebUI 管理鉴权与 HTTPS 设置](../reference/webui.md)。

### Linux 与 macOS 升级时重启客户端

`install-ui.sh` 在新版安装成功后才退出旧版并打开新版。取消授权、下载或安装失败时，旧版继续运行。脚本只处理当前用户从本次安装位置启动的客户端，不影响其他目录中的副本。

| 升级前的状态 | 安装成功后 |
|---|---|
| 主窗口已打开 | 打开新版主窗口，不受「静默启动」设置影响 |
| 只在托盘运行 | Linux X11 上保持只在托盘运行，需要 `xprop`。Wayland、macOS 或无法判断时打开主窗口 |
| 未运行，包括首次安装 | 不启动客户端 |
| 客户端在桌面运行，脚本在 SSH 等其他会话中执行 | 保留旧版并提示手动重新打开 |
| 用 `sudo` 或 root 执行整个脚本 | 不停止也不启动客户端，仅提示 |

- `--launch` 在安装后打开客户端，即使原先未运行。
- `--no-launch` 不退出旧版，也不启动新版。需要手动退出并重新打开才能使用新版。

Linux 上会沿用旧进程的环境变量和启动参数，如 `--config`。macOS 不保留自定义启动参数。旧版在 10 秒内未退出时，脚本会提示手动处理，不会强制结束。重启期间，桌面客户端执行的自动重连会短暂中断。

## 卸载

退出应用，用原安装目录对应的脚本操作。下面示例卸载两种 UI 程序。只移除桌面端或独立 WebUI 时，把 `all` 改为 `gui` 或 `web`。

```powershell
.\install-ui.ps1 -Uninstall -Component all
```

```bash
bash ./install-ui.sh --uninstall --component all
```

Windows 也可从系统的「已安装的应用」卸载。上述命令保留共享账号配置和系统钥匙串。确认需要额外清除界面状态和日志时再加 `-PurgeUIData` 或 `--purge-ui-data`。若要删除账单历史，请先在「账单与历史」内逐个账号核对、导出或清理。容器的 `/data` 由部署者单独管理。

## 升级须知

- 从 `ui-v0.2.2-beta` 或更早版本手动升级到 `ui-v0.2.3-beta` 时，先停止旧实例并保留原来的配置和数据目录。核对自动重连规则、授权来源和历史记录后再恢复使用。升级后在「设置与安全 → 版本与安全更新」核对客户端版本和内置内核 `v1.9.6`，手机端在「系统 → 关于」查看。
- 手机访问 WebUI 时，点按或拖动底栏切换分组，在顶部选择页面。详见[手机导航](../reference/webui.md#手机导航)。桌面客户端仍使用侧边栏。
- 从 `ui-v0.2.2-beta` 起，「IPGW-Meta 官网」直接打开[新官网](https://ipgw-meta.unbalancedcat.cn/)。若浏览器未打开，可点击「复制网址」。`ui-v0.2.1-beta` 的旧入口会自动跳转，无需先升级才能查看安装指南。
- 界面改用十进制流量单位，1 GB 等于 1,000,000,000 字节。旧版显示约 17.23 GB 的用量现在约为 18.50 GB，原始字节数不变。
- 持久保存与自动同步按账号独立授权，默认关闭，已有选择保留。历史在运行 UI 服务的机器上以未加密的本地文件保存，同一实例的管理员可查看。共享 WebUI 开启前请确认访问范围，妥善保管导出的 ZIP。
- 调用 `POST /api/v1/keepalive/trigger` 的脚本需明确提供 `rule_id`。检查全部已启用规则时发送 `{"rule_id":""}`，单条传对应 ID，空请求或缺失字段返回 400。已授权的规则可能执行重连或换号。
- 更新多个客户端时，请避免旧版与新版同时运行同一出口的保活。旧版不参与跨进程互斥。详见[自动重连与暂停](../reference/webui.md#自动重连与暂停)。
