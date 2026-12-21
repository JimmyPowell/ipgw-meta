<p align="center">
  <img src="./assets/logo.png" width="300" alt="IPGW-Meta logo"/>
</p>

<h1 align="center">IPGW-Meta</h1>

<p align="center">东北大学非官方校园网客户端与 Go SDK，在电脑、手机浏览器或服务器上登录、管理设备、查看流量。</p>

<p align="center">
  <a href="https://github.com/UnbalancedCat/ipgw-meta/releases"><img src="https://img.shields.io/github/v/release/UnbalancedCat/ipgw-meta?filter=v*&label=CLI%20%2F%20SDK&color=2563eb" alt="CLI / SDK Release"/></a>
  <a href="https://github.com/UnbalancedCat/ipgw-meta/releases"><img src="https://img.shields.io/github/v/release/UnbalancedCat/ipgw-meta?include_prereleases&filter=ui-v*&label=GUI%20%2F%20WebUI&color=10b981" alt="GUI / WebUI Release"/></a>
  <a href="https://hub.docker.com/r/unbalancedcat/ipgw-meta"><img src="https://img.shields.io/docker/v/unbalancedcat/ipgw-meta?sort=semver&label=Docker&color=0ea5e9" alt="Docker Image"/></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-green" alt="License: MIT"/></a>
  <img src="https://img.shields.io/badge/Go-1.27%2B-00ADD8" alt="Go 1.27+"/>
</p>

<p align="center">
  <a href="https://ipgw-meta.unbalancedcat.cn/">官网与在线体验</a> ·
  <a href="#选择适合你的版本">选择版本</a> ·
  <a href="#快速安装">快速安装</a> ·
  <a href="#主要功能">主要功能</a> ·
  <a href="#cli-常用命令">命令行</a> ·
  <a href="docs/README.md">文档中心</a>
</p>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/screenshots/ui-v0.2.3-beta/overview-dark.png">
  <img src="docs/assets/screenshots/ui-v0.2.3-beta/overview.png" width="100%" alt="IPGW-Meta 桌面首页，查看校园网在线状态、流量、余额和两张网卡的自动重连规则">
</picture>

<p align="center"><sub>桌面客户端 · 所有截图均使用虚构的账号、网络和账单数据</sub></p>

## 选择适合你的版本

| 你想做什么 | 推荐使用 | 从这里开始 |
|---|---|---|
| 在电脑上登录校园网，用托盘查看状态 | 桌面客户端 `ipgw-gui` | [Windows、macOS、Linux 选包](docs/operations/ui-install.md) |
| 用手机或浏览器管理 NAS、软路由、服务器的校园网连接 | WebUI `ipgw-web` 或 Docker | [独立部署](docs/reference/webui.md) · [Docker Compose](docs/dockerhub.md) |
| 在终端、SSH 或脚本里登录和保活 | CLI `ipgw-meta` | [命令参考](docs/reference/cli.md) · [离线安装](docs/operations/offline-install.md) |
| 在自己的 Go 程序里查询状态或接入认证 | Go SDK | [接口与示例](docs/reference/go-sdk.md) |

本文和截图对应 **CLI / SDK v1.9.6** 和 **GUI / WebUI ui-v0.2.3-beta**。安装前请在[发布列表](https://github.com/UnbalancedCat/ipgw-meta/releases)核对已发布的版本与平台。桌面端和 WebUI 使用 `ui-v*` 标签，CLI 和 SDK 使用 `v*` 标签。

## 快速安装

按需选择一条命令。脚本会联网下载并校验安装包。也可以先[手动下载并核对 SHA-256](docs/operations/ui-install.md#选包与校验)。

### Windows

在 PowerShell 中运行。桌面客户端需要 WebView2。

```powershell
# 桌面客户端
irm https://raw.githubusercontent.com/UnbalancedCat/ipgw-meta/main/install-ui.ps1 | iex

# 独立 WebUI
& ([scriptblock]::Create((irm https://raw.githubusercontent.com/UnbalancedCat/ipgw-meta/main/install-ui.ps1))) -Component web

# 命令行客户端
irm https://github.com/UnbalancedCat/ipgw-meta/releases/latest/download/install.ps1 | iex
```

### Linux / macOS

```bash
# 桌面客户端
curl -fsSL https://raw.githubusercontent.com/UnbalancedCat/ipgw-meta/main/install-ui.sh | bash

# 独立 WebUI
curl -fsSL https://raw.githubusercontent.com/UnbalancedCat/ipgw-meta/main/install-ui.sh | bash -s -- --component web

# 命令行客户端，安装到当前用户目录
curl -fsSL https://github.com/UnbalancedCat/ipgw-meta/releases/latest/download/install.sh | bash -s -- --install-root "$HOME/.local/share/ipgw-meta" --bin-dir "$HOME/.local/bin"
```

若终端找不到 `ipgw-meta`，确认 `$HOME/.local/bin` 已加入 `PATH`。从旧版升级后，请重新打开终端，核对 `ipgw -V` 和 `ipgw-meta -V`。如果安装脚本提示旧版路径优先，或两条命令显示的版本不同，请先[检查终端找到的程序](docs/operations/offline-install.md#从-v01x-升级后仍显示旧版本)。卸载和旧版恢复见 [CLI 安装手册](docs/operations/offline-install.md) 与 [GUI / WebUI 安装手册](docs/operations/ui-install.md)。

### Docker Compose

在 Linux 主机上将 [docker-compose.yml](docker-compose.yml) 和 [.env.example](.env.example) 放到独立目录中。将后者另存为 `.env`，设置随机的 `IPGW_WEB_TOKEN`，再在该目录运行以下命令。

```bash
docker compose up -d
```

示例使用主机网络和 `19234` 端口，数据保存在 `./data`。限制端口访问范围，远程管理请使用 [HTTPS 反向代理](docs/dockerhub.md#反向代理与访问安全)。**WebUI 管理令牌**由部署者设置，请勿填写学校密码或 IPGW Key。

Compose 示例显式传入 `--keepalive`，独立运行 `ipgw-web` 默认不启用此参数。已有自动重连规则优先。详见 [Docker 部署与升级](docs/dockerhub.md)。

## 主要功能

- **登录与账号**　可扫码、使用短信验证码或保存多份账号配置。统一身份认证密码（CAS）可用于校园网登录和自助服务。[忘记密码](https://pass.neu.edu.cn/tpass/pwd) · [获取 IPGW Key](https://ipgw.neu.edu.cn/ipgw-key/)。IPGW Key 是网关专用密钥，可用于网关登录和 CLI 前台保活，不能查询账单、管理设备或用于 UI 自动重连。
- **自动重连与保活**　桌面端和 WebUI 可按网卡设置规则，暂停时查看原因并手动恢复。CLI 支持前台保活和 systemd 用户服务模板。同一用户的新版客户端在共享锁目录时互斥，避免重复重连。
- **设备与网络**　查看在线设备，确认后下线指定设备。按本机网卡查看不同出口的状态，用 `doctor --probe` 排查网关连接故障。
- **流量与账单**　用全年热力图查看每日用量、每周小计和月内累计，对照结算趋势与每月缴费。流量按十进制显示，1 GB 等于 1,000,000,000 字节，原始字节数不变。
- **手机浏览器**　在底栏点按或拖动到「状态」「配置」「系统」，松手切换分组。顶部标题可横向滚动，点按即可切换组内页面。

「设置与安全 → 账单与历史」可按账号选择持久保存和自动同步。两项分别授权，默认关闭。历史保存在运行服务的设备上，授权前请了解[保存范围与管理员可见性](docs/reference/webui.md#账单与历史)。

<details>
<summary>更多界面预览 · 热力图、结算、重连与手机端</summary>

| 全年流量 | 结算趋势 |
|---|---|
| ![全年流量热力图](docs/assets/screenshots/ui-v0.2.3-beta/heatmap.png) | ![每笔结算流量](docs/assets/screenshots/ui-v0.2.3-beta/bills.png) |
| **自动重连与恢复** | **账单与历史设置** |
| ![自动重连规则与暂停提示](docs/assets/screenshots/ui-v0.2.3-beta/reconnect.png) | ![按账号管理历史与同步](docs/assets/screenshots/ui-v0.2.3-beta/history-settings.png) |

<p align="center">
  <img src="docs/assets/screenshots/ui-v0.2.3-beta/mobile-overview.png" width="28%" alt="手机端首页与底部导航">
  <img src="docs/assets/screenshots/ui-v0.2.3-beta/mobile-billing.png" width="28%" alt="手机端结算账单与日期选择器">
  <img src="docs/assets/screenshots/ui-v0.2.3-beta/mobile-about.png" width="28%" alt="手机端关于页的官网入口、界面与内核版本">
</p>

[查看完整画廊，包括托盘、网络网卡、运行日志与设置](docs/reference/webui.md#界面一览)

</details>

## CLI 常用命令

[命令行手册](https://ipgw-meta.unbalancedcat.cn/cli/overview/) · [命令速查](https://ipgw-meta.unbalancedcat.cn/cli/commands/) · [开发者参考](https://ipgw-meta.unbalancedcat.cn/developer/overview/)

全新安装的 `ipgw` 默认调用 `ipgw-meta`，`ipgw-legacy` 用于兼容旧命令。运行 `ipgw mode` 查看当前模式和来源，用 `ipgw help mode` 或 `ipgw mode --help` 查看优先级。用 `ipgw mode set meta` 或 `ipgw mode set legacy` 保存默认入口。

将 `YOUR_USERNAME` 换为自己的学号或工号。下例按需执行，扫码登录前先添加账号配置。

```bash
ipgw-meta status
ipgw-meta doctor
ipgw-meta doctor --probe
ipgw-meta profile add campus --username YOUR_USERNAME --credential-provider prompt --default
ipgw-meta login --profile campus --method qr
ipgw-meta session list --profile campus
ipgw-meta account --profile campus
ipgw-meta --json status
```

换机时可导出配置，再在目标机器上预览。文件含账号信息，不含凭据或凭据引用。[确认导入时需重新绑定凭据](docs/operations/config-migration.md#profile-transfer)。

```bash
ipgw-meta profile export profiles.json --profile campus
ipgw-meta profile import profiles.json
```

前台保活需要单独准备环境变量或受限文件。假设已有名为 `server` 的配置，引用的是 IPGW Key，可运行以下命令。任务不会自动换号，按 Ctrl+C 停止后保持当前连接。

```bash
ipgw-meta keepalive run --profile server --method key
```

[无人值守配置与 systemd](docs/runbooks/headless-auth.md) · [JSON 与退出码](docs/reference/json-cli.md) · [TUN 排障](docs/runbooks/tun-troubleshooting.md)

## Go SDK

在 Go 模块中安装已发布的 SDK，使用 `ipgw.NewClient` 创建客户端，调用 `Status` 即可只读查询网关状态。

```bash
go get github.com/UnbalancedCat/ipgw-meta@latest
```

[Go SDK 参考](docs/reference/go-sdk.md) · [认证能力矩阵](docs/compatibility/auth-capabilities.md)

## 文档导航

[文档中心](docs/README.md) · [账号迁移](docs/operations/config-migration.md) · [安全边界](docs/architecture/security.md) · [开发路线图](docs/upgrade/roadmap.md) · [问题反馈](https://github.com/UnbalancedCat/ipgw-meta/issues)

## 致谢与声明

感谢 [`neucn/ipgw`](https://github.com/neucn/ipgw) 与 [`Neboer/ipgw-py-manager`](https://github.com/Neboer/ipgw-py-manager) 等社区项目提供的早期探索与实践参考。桌面端与面板交互参考了 [Clash Verge Rev](https://github.com/clash-verge-rev/clash-verge-rev) 与 [CC Switch](https://github.com/farion1231/cc-switch) 的设计思路。

本项目为非官方工具，仅用于个人终端接入与协议学习，不代表东北大学，也不应用于绕过学校网络或账号安全策略。

---

## 开源协议

本项目基于 [MIT License](LICENSE) 开源。
