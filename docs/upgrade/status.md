# 实施状态

[发布列表](https://github.com/UnbalancedCat/ipgw-meta/releases)列出可下载的版本。下表中的现网结果只适用于对应的构建和验证环境，后续版本按[验收安排](../operations/v1.9-cli-verification.md#release-196)另行核对。

| 里程碑 | 状态 | 说明 |
|---|---|---|
| M0 文档与紧急安全 | complete（历史外置缓存除外） | 历史秘密已重写清理，main/tag 保护与 gitleaks 门禁生效 |
| M1 协议正确性与 SDK | complete | HTTPS-only、ticket 截获、动态 CAS/RSA/QR 接续、typed errors、最终身份校验 |
| M2 三入口、配置与自动化 | complete | `ipgw`/`ipgw-meta`/`ipgw-legacy`、JSON/退出码、profile/迁移、离线事务安装器 |
| M3 v1.0.0 稳定发布 | complete | `v1.0.0` 已发布，标准 CI（`ci.yml` + `native-install.yml`）与 `v*` tag 自动发布（`release.yml`）生效 |
| v1.1 在线会话与套餐概览 | `live_verified`（有线 + `NEU` + `NEU-2.4G` 密码路径） | `MIG-SESSION-001` + `MIG-USAGE-001` 已合入 `main`；有线、`NEU`、`NEU-2.4G` 的 `:8800` 密码路径均已通过（`account` / `session list` / `session kick` / `ipgw-legacy info -i/-d`）；`:8800` 自助服务 QR 轮询单列为 `synthetic_covered + live_unverified`（待定位） |
| v1.2 历史明细、账单与缴费记录 | `live_verified`（有线 + `NEU` + `NEU-2.4G` 密码路径） | `MIG-BILL-001` 已合入 `main`；有线、`NEU`、`NEU-2.4G` 均已通过（`account usage` / `bills` / `recharges` / `ipgw-legacy info -a`） |
| v1.3 官方 `ipgw-key` 与深澜错误脱敏提示 | `live_verified`（有线 + `NEU` + `NEU-2.4G`） | `ADR-0029`（`--method key`）已合入 `main`，有线、`NEU`、`NEU-2.4G` 均已跑通（含 `password`/网关 `qr`/`key`/`logout` 闭环及在线幂等预检）；深澜业务错误固定 `help_id` 脱敏提示已落地；Key 仅用于网关登录 |
| v1.4 CLI 体验与排版升级 | complete | 无右框开放表格、East Asian Width 对齐、TTY/`NO_COLOR` 语义配色、全入口分组帮助、短参数、`profile default`、`ipgw mode` 与 TUN 排障提示（已发布 `v1.4.0`） |
| v1.5–v1.6 安全自更新与交互打磨 | complete | `ADR-0030` 原子自更新（`ipgw update`）、安装器与自更新实时进度条/速率、慢操作 TTY 进度行、无参智能引导与通俗 `README`（已发布 `v1.5.0`–`v1.6.0`） |
| v1.7 智慧东大 QR、临时 PNG 与官方短信登录 | `live_verified`（网关 `qr/neu` + `sms`） | `ADR-0032` 已发布 `v1.7.0`：`--qr-provider neu\|wechat`（CLI 默认 `neu`）、`--qr-image` 自动清理私有 PNG、`--method sms` 纯人工图形验证码短信登录均已完成校园网现网闭环验证；`:8800` QR/SMS 保持 `live_unverified` |
| v1.7.1 安全依赖与构建环境更新 | 已发布 [`v1.7.1`](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/v1.7.1) | 升级 Go 1.27、依赖及 CI 构建环境 |
| v1.8.0 CLI 与共享应用层 | 已发布 [`v1.8.0`](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/v1.8.0) | `profile edit`、`doctor [--probe]`、`logout --all`、`logo`，以及出口绑定、换号策略与凭据提交加固 |
| v1.8.2 CLI 安装与更新 | 已发布 [`v1.8.2`](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/v1.8.2) | 识别并升级受管 CLI 安装、修复 Windows 旧入口不一致、保留共享目录，并按 CLI 标签生成源码构建版本 |
| v1.9.5 CLI / SDK | 已发布 | 业务拒绝帮助编号、单次网关诊断、无凭据 Profile 迁移、前台保活和出口互斥。Windows 双向互斥已有指定构建的记录，Linux SSH 仍为 `live_unverified` |
| ui-v0.2.0-beta 桌面 GUI 与无头 WebUI | 公开测试版范围 | 内置 `v1.9.5`，包括重连与恢复、网关凭据引导、全年热力图、缴费和结算图、流量对比、可选本机历史及自动同步。具体覆盖见[内部验证记录](internal-versions.md)。应用更新检查仅查询 UI 发布线 |
| ui-v0.2.1-beta 与 ui-v0.2.2-beta | 已发布 | 日历修复与官网入口随 `ui-v0.2.1-beta` 提供。`ui-v0.2.2-beta` 改用[新官网](https://ipgw-meta.unbalancedcat.cn/)，内核沿用 `v1.9.5`。见[更新日志](../../site/src/content/docs/changelog/ui.md) |
| v1.9.6 CLI / SDK | 已发布 [`v1.9.6`](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/v1.9.6) | 安装器提示优先命中的旧入口及新入口路径。两种模式的帮助均列出分发器命令，支持 [`ipgw help mode`](../reference/cli.md#分发模式与帮助)。公共 SDK 接口不变 |
| ui-v0.2.3-beta | 已发布 [`ui-v0.2.3-beta` 公开测试版](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/ui-v0.2.3-beta) | 内置 `v1.9.6`。移动 WebUI 支持[玻璃底栏拖动切换、标题滚动及安全区适配](../reference/webui.md#手机导航)。独立 WebUI 打包时逐个检查[构建信息](../operations/release.md#独立-webui-构建信息) |

2026-12-21，两枚签名标签均指向 [`ec1eebd`](https://github.com/UnbalancedCat/ipgw-meta/commit/ec1eebdc4a4333076a35c553a90fccbac1254af0)。[CLI](https://github.com/UnbalancedCat/ipgw-meta/actions/runs/50819866442) 的六个归档和 [UI](https://github.com/UnbalancedCat/ipgw-meta/actions/runs/50820727342) 的八个程序包均通过校验。四个平台的独立 WebUI 均为 `vcs.modified=false`。GHCR 与 Docker Hub 的 [`0.2.3-beta` 镜像](https://github.com/UnbalancedCat/ipgw-meta/actions/runs/50820727505)在 Linux amd64 和 arm64 上均已核对分层摘要和内置版本。

移动导航最初随[官网 26w52a 演示](../../site/src/content/docs/changelog/site.md#26w52a)提供。演示使用虚构数据。此次联合发版的校园网现网另行补验，[BL-036 与 BL-044](backlog.md#待办总览)的离线复查未复现原故障，两项继续跟踪。

完整路线图见 [1.x Roadmap](roadmap.md)，能力矩阵见 [认证能力矩阵](../compatibility/auth-capabilities.md)，历史复核步骤见 [`v1.3.0` 现网验收清单](../operations/daytime-verification-checklist.md)。

## 2026-12-02 脱敏现网复核摘要（`v1.3.0` 与 `v1.7.0`）

> `09f00d1` 对应 `v1.3.0` 的密码、企业微信扫码、Gateway Key、注销及 `:8800` 密码路径复核。`v1.3.0` 标签另含文档对齐和 `:8800` QR 合成测试（`27d2787`）。`5b068e6` 对应 `v1.7.0` 的智慧东大 App 扫码和主动短信登录复核。表中仅记录脱敏结果。

| 提交 | 日期 (UTC) | 平台 | 网络 / SSID | 认证方法 / 功能 | 脱敏结果 | 身份精确匹配 |
|---|---|---|---|---|---|---|
| `09f00d1` | `2026-12-02` | `windows/amd64` | 有线 | `password` / 网关 `qr` / `key` / `logout` | `pass` | `true` |
| `09f00d1` | `2026-12-02` | `windows/amd64` | 有线 | `:8800` 密码路径（`account` / `session list` / `usage` / `bills` / `recharges`） | `pass` | `true` |
| `09f00d1` | `2026-12-02` | `windows/amd64` | Wi-Fi `NEU` | `password` / 网关 `qr` / `key` / `logout` / `:8800` 密码路径 | `pass` | `true` |
| `09f00d1` | `2026-12-02` | `windows/amd64` | Wi-Fi `NEU-2.4G` | `password` / 网关 `qr` / `key` / `logout` / `:8800` 密码路径 | `pass` | `true` |
| `5b068e6` | `2026-12-02` | `windows/amd64` | 校园网 | 网关 `qr`（`--qr-provider neu --qr-image` 含临时 PNG 自动删除） | `pass` | `true` |
| `5b068e6` | `2026-12-02` | `windows/amd64` | 校园网 | 网关 `sms`（`--method sms` 含私有图形验证码自动删除） | `pass` | `true` |

- 已知未复核/暂缓项：`:8800` 自助服务 QR / SMS 路径（`live_unverified`）、`NEU-Mobile`（暂缓）、密码/扫码后被动短信挑战与设备验证（`detected_only`）、异账号切换（`live_unverified`）。

## 2026-11-30 发布流程精简

- 保留全部产品安全与协议边界（HTTPS-only、无不安全降级、最终身份校验、keyring/安全配置、离线事务安装、全历史 gitleaks 扫描）。
- 移除过重的不可变 Candidate 零重建晋升链、`labpath` 路径形式化证明、`livegate`/`auxgate`/`doccheck` 及一次性排障脚手架（历史记录保留在 Git 历史与归档分支 `archive/adr-0029-path-relevance`）。
- 切换为常规 CI（`ci.yml` + `native-install.yml`）与 `v*` tag 触发的标准发布工作流（`release.yml`）。
