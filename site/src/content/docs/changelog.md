---
title: 更新日志
description: 查看桌面客户端与 WebUI 的 ui-v 版本，以及命令行客户端与 Go SDK 的 v1 版本变更。
---

[桌面端和 WebUI](#桌面客户端与-webui) 使用 `ui-v*` 测试版，Docker 镜像跟随界面版本。[命令行和 Go SDK](#命令行-cli-与-go-sdk) 使用 `v1.x` 稳定版。日期按北京时间列出，[全部版本与下载](https://github.com/UnbalancedCat/ipgw-meta/releases)可在 GitHub 查看。

**官网更新**　手机菜单中的「更新日志」和「常见问题」已分行显示。升级后短命令仍指向旧程序时，可按[CLI 安装指南](/getting-started/cli/#升级后仍显示旧版本)检查路径。这两项网站更新无需下载新客户端。

## 桌面客户端与 WebUI

### ui-v0.2.2-beta

2026-12-20 · [发布说明与下载](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/ui-v0.2.2-beta) · [桌面安装](/getting-started/desktop-gui/) · [WebUI 与 Docker](/getting-started/web-docker/)

桌面端和 WebUI 的「IPGW-Meta 官网」入口及「复制网址」已改用 [ipgw-meta.unbalancedcat.cn](https://ipgw-meta.unbalancedcat.cn/)。旧版客户端和书签中的 `ipgw.unbalancedcat.cn` 会自动跳转到新地址。内置协议内核仍为 `v1.9.5`。

以下官网改进无需升级客户端。

- 页面还在加载时点击搜索，搜索框就绪后会自动打开，无需再点一次。
- 缩窄窗口后切回[命令行演示](/#demo)，标志会按当前宽度重新排版，已输入的命令和输出会保留。
- [下载与安装](/#install)的背景粒子可以从内容下方流过，手机窄屏也能保持平稳的节奏。

### ui-v0.2.1-beta

[发布说明与下载](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/ui-v0.2.1-beta) · [桌面安装](/getting-started/desktop-gui/) · [WebUI 与 Docker](/getting-started/web-docker/)

- 在「设置与安全」的「版本与安全更新」卡片中可直接打开 [IPGW-Meta 官网](/)。手机上请前往「系统 → 关于」。
- [账单日期选择器](/guides/devices-and-billing/)会根据窗口位置调整展开方向。小窗口中也能查看最后一周并使用「取消」「确定」。常用范围保留今天、近 7 天、近 30 天和全部。
- 手机「关于」页与侧栏统一显示开发版（DEV）和测试版（BETA）标识。
- 修复日志达到 500 条后自动滚动停止的问题。开启自动滚动后，新日志只带动日志列表滚动。

本版内置协议内核仍为 `v1.9.5`。从 `ui-v0.2.0-beta` 升级时，保留原配置和数据目录。

### ui-v0.2.0-beta

2026-12-18 · [发布说明与下载](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/ui-v0.2.0-beta) · [桌面安装](/getting-started/desktop-gui/) · [WebUI 与 Docker](/getting-started/web-docker/)

- 「套餐与账单」新增[全年流量热力图、结算趋势和月度缴费统计](/guides/devices-and-billing/)。流量改用十进制 GB，原始字节数不变。
- 可按账号选择历史保存范围、期限和自动同步，支持 ZIP 导入导出。首次使用默认关闭持久保存和自动同步。
- 区分 CAS 密码与 IPGW Key 的用途。[自动重连](/guides/network-and-reconnect/)暂停时可查看原因、重新授权或手动恢复。
- 修复 Windows 首次启动权限异常、旧账单导入失败、设备下线后首页状态滞后和侧栏收起时图标移位。

本版内置协议内核 `v1.9.5`。从旧版升级时，先退出旧实例并保留原数据目录。使用脚本触发自动重连的用户请核对[接口变化与升级须知](https://github.com/UnbalancedCat/ipgw-meta/blob/ui-v0.2.0-beta/docs/operations/ui-install.md#升级须知)。

### ui-v0.1.6-beta 至 ui-v0.1.16-beta

2026 年 12 月 · [ui-v0.1.16-beta 发布说明与下载](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/ui-v0.1.16-beta)

这一轮更新加入手机浏览器布局与横滑切页、桌面 Mini 模式、Linux 托盘快控选择和 Debian / Ubuntu 桌面安装包。账号与自动重连规则可直接编辑，注销时可指定本机出口。界面更新检查只跟随 UI 版本线。

### ui-v0.1.5-beta

2026-12-04 · [发布说明与下载](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/ui-v0.1.5-beta)

升级至 Go 1.27 和 Alpine 3.25，更新构建依赖，加固 Docker 镜像，并更新桌面端与 WebUI 截图。

### ui-v0.1.4-beta

2026-12-04 · [发布说明与下载](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/ui-v0.1.4-beta)

镜像支持用 `PUID` / `PGID` 指定运行身份，并在启动时修正数据目录权限后降权运行。同步 Docker Hub 发布说明，调整桌面端和 WebUI 的界面细节。

### ui-v0.1.0-beta.1 至 beta.3

2026-12-03

- [ui-v0.1.0-beta.3](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/ui-v0.1.0-beta.3) 加入应用内更新和跨平台卸载，完善界面文案与截图。
- [ui-v0.1.0-beta.2](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/ui-v0.1.0-beta.2) 增加轮转日志、目录与备份管理，以及独立的自动重连页。
- [ui-v0.1.0-beta.1](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/ui-v0.1.0-beta.1) 首发基于 Wails v3 的桌面客户端与纯 Go 无头 WebUI，同时提供 Docker Compose 部署。

## 命令行 CLI 与 Go SDK

### v1.9.5

2026-12-18 · [发布说明与下载](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/v1.9.5) · [命令行安装](/getting-started/cli/) · [Go SDK 参考](https://github.com/UnbalancedCat/ipgw-meta/blob/v1.9.5/docs/reference/go-sdk.md)

- [前台保活](/guides/network-and-reconnect/#在终端里保活)支持 IPGW Key 和 CAS 密码，Linux 可生成 systemd 用户服务模板。
- 支持[跨机导入导出账号配置](/getting-started/migration/)，凭据及引用留在原机。
- `doctor --probe` 可区分网关连接的失败阶段，认证失败时提供对应处理建议。
- 修复 Windows 首次启动与多个客户端同时保存配置时的权限错误。

### v1.8.0 至 v1.8.2

2026 年 12 月

- [v1.8.2](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/v1.8.2) 修复安装与自更新时三个命令入口和活动版本可能不一致的问题，保留共享安装目录中的其他程序。
- [v1.8.1](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/v1.8.1) 支持用安装脚本卸载 CLI，保留用户配置和系统凭据。
- [v1.8.0](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/v1.8.0) 加入 `profile edit`、`doctor`、`logout --all` 与 `logo`，改进网卡绑定和换号策略。

### v1.7.1

2026-12-04 · [发布说明与下载](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/v1.7.1)

升级至 Go 1.27，并更新安全相关依赖。

### v1.7.0

2026-12-03 · [发布说明与下载](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/v1.7.0)

CLI 扫码默认使用智慧东大 App，仍可选择微信或企业微信。新增 `--qr-image` 导出私有临时 PNG，流程结束后自动清理。新增支持人工图形验证码的短信登录。查看[扫码与短信交互设计（ADR-0032）](https://github.com/UnbalancedCat/ipgw-meta/blob/main/docs/architecture/decisions/ADR-0032-qr-providers-temp-image-and-sms-interaction.md)。

### v1.6.0

2026-12-02 · [发布说明与下载](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/v1.6.0)

自更新和 Windows 安装加入下载进度与速率显示。慢网络操作增加终端进度提示，并完善无参数引导与常见错误提示。

### v1.5.0 至 v1.5.2

2026-12-02

- [v1.5.2](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/v1.5.2) 补充在线安装的阶段提示和下载进度。
- [v1.5.1](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/v1.5.1) 修复在 PowerShell 通过管道运行安装脚本的兼容问题。
- [v1.5.0](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/v1.5.0) 引入 `update`，校验发布包后整体替换三个 CLI 入口，失败时回滚。查看[原子自更新设计（ADR-0030）](https://github.com/UnbalancedCat/ipgw-meta/blob/main/docs/architecture/decisions/ADR-0030-self-update-trust-and-atomic-apply.md)。

### v1.4.0

2026-12-02 · [发布说明与下载](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/v1.4.0)

终端改用无右边框的开放表格，补充分组帮助与常用短参数。加入 `ipgw mode` 模式管理，并在超时时提示排查 TUN 和 VPN。

### v1.3.0

2026-12-02 · [发布说明与下载](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/v1.3.0)

加入官方 `ipgw-key` 网关登录。随这版交付 `:8800` 自助服务支持，可查看与下线在线设备，并查询套餐、上网明细、结算账单和缴费记录。查看[官方网关 Key 认证设计（ADR-0029）](https://github.com/UnbalancedCat/ipgw-meta/blob/main/docs/architecture/decisions/ADR-0029-gateway-key-auth.md)。

### v1.0.0

2026-11-30 · [发布说明与下载](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/v1.0.0)

首发仅使用 HTTPS 处理认证的协议内核、Go SDK 及 `ipgw`、`ipgw-meta`、`ipgw-legacy` 三个入口。支持按账号保存配置、旧配置迁移、离线安装和 JSON 输出。查看 [1.x 路线图](https://github.com/UnbalancedCat/ipgw-meta/blob/main/docs/upgrade/roadmap.md)与 [实施状态](https://github.com/UnbalancedCat/ipgw-meta/blob/main/docs/upgrade/status.md)。
