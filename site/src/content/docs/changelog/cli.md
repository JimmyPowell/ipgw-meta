---
title: CLI 与 Go SDK 更新日志
description: 命令行工具与 Go SDK 的版本历史、升级说明和下载入口。
---

## 命令行 CLI 与 Go SDK

### v1.9.6

2026-12-21 · [发布说明与下载](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/v1.9.6) · [命令行安装](/getting-started/cli/) · [Go SDK 参考](/developer/sdk/)

- 安装脚本发现旧版 `ipgw` 在 `PATH` 中排在新版前面时，会显示两个入口的路径和[调整方法](/getting-started/cli/#升级后仍显示旧版本)，保留旧程序和配置。
- 在现代和兼容模式下，`ipgw help` 和 `ipgw --help` 都会列出[查看和切换默认模式的命令](/cli/legacy/)。
- 修复 `ipgw help mode` 被转发给子程序的问题。现在它和 `ipgw mode --help`、`ipgw mode -h` 一样，由分发器直接处理，支持 [JSON 输出](/developer/json/#分发器帮助)。

### v1.9.5

2026-12-18 · [发布说明与下载](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/v1.9.5) · [命令行安装](/getting-started/cli/) · [Go SDK 参考](/developer/sdk/)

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
