---
plan_id: IPGW-META-1X
revision: 2026-12-21
---

# IPGW-Meta 1.x 完整 Roadmap

[公开发布列表](https://github.com/UnbalancedCat/ipgw-meta/releases)区分 CLI / SDK 和 UI 两条版本线。下表记录各版本实现范围。实际下载以发布列表为准。

- **v1.9.6** 在前台保活、配置迁移与网关诊断的基础上完善[升级路径提示](../operations/offline-install.md#从-v01x-升级后仍显示旧版本)和[分发器帮助](../reference/cli.md#分发模式与帮助)。**ui-v0.2.3-beta** 内置同版内核，更新移动 WebUI 导航与独立 WebUI 打包检查。见[实施状态](status.md)。
- [内部验证版本](internal-versions.md) `0.1.17-beta` 至 `0.1.23-beta` 用于为回归结果定位代码。桌面侧栏、Windows 资源和更新说明见[收尾专项](../operations/cli-dev-testing.md#收尾专项)。
- **v1.10** 继续独立开发 TUI。本轮的命令行入口、脚本用法和交互边界见 [CLI 参考](../reference/cli.md)。

[Windows 第二阶段 `56ede555`](../operations/2026-12-17-windows-phase2-acceptance.md)已完成，BL-037 桌面 GUI 和独立 WebUI 复测通过。[Windows 本机最终验收 `f00a82ff`](../operations/2026-12-17-windows-final-acceptance.md)的 11 项中 10 项通过。BL-045～048 的原改动保留。W06 另记[图标移位 BL-050](backlog.md#bl-050-侧栏收起时图标移位)与[品牌区布局 BL-051](backlog.md#bl-051-侧栏品牌区布局与版本标签)，本轮已按对比稿修复，通过离线浏览器回归，原生与跨屏复测仍需分别记录。

[BL-022 双向跨权限锁复用](../operations/2026-12-18-windows-bl022-acceptance.md)和普通用户终验已通过。2026-12-18 [评审](backlog.md#bl-022-windows-首次启动的配置目录权限和三端并发写锁)解除单项发布阻断，普通用户符号链接保护断言仍为 `SKIP`，保留条件性补测。BL-049 已完成异机复测，源机历史拦截原因未确定。BL-044 的 B2 首例缺少响应阶段，BL-036 的偶发失败继续跟踪，BL-020、021 维持搁置。

本文汇总 `v1.0.0` 之后的 1.x 演进路线，结合 [功能与兼容迁移矩阵](migration-matrix.md) 及外部方案调研（[2026-11-30-ipgw-key-and-python-client-survey.md](../research/2026-11-30-ipgw-key-and-python-client-survey.md)）。

## 版本规划总览

| 版本 | 迁移项 / ADR | 核心能力 | 协议与安全边界 | 验收状态 |
|---|---|---|---|---|
| **v1.0.0** | M0–M3 | 核心 Go SDK、三入口（`ipgw` / `ipgw-meta` / `ipgw-legacy`）、HTTPS-only CAS password / QR、`profile` 与迁移、离线事务安装器 | `PROTO-LOGIN-001`、`PROTO-REDIRECT-001`、`SEC-SECRET-001` | 已发布 |
| **v1.1** | `MIG-SESSION-001`<br>`MIG-USAGE-001` | `:8800` 自助服务 `DashboardSession`；`ipgw-meta session {list, kick}`、`account [summary]`；`ipgw-legacy kick`、`info -a/-i/-d` | `PROTO-DASHBOARD-001`（HTTPS-only、`:8800` SSO `ticket` 截获、内存会话不落盘、强校验 `ExpectedUsername`） | 已合入 `main`（随 `v1.3.0` 交付）；有线 + `NEU` + `NEU-2.4G` 密码路径 `live_verified`，`:8800` QR 轮询 `live_unverified` |
| **v1.2** | `MIG-BILL-001` | `:8800` 分页只读历史：上网明细（`/log/detail`）、结算账单（`/log/check-out`）、缴费/充值记录（`/log/pay`，只读不含支付）；`ipgw-meta account {usage, bills, recharges}` 与 `ipgw-legacy info -l/-b/-r/-a` | DOM 严格校验页面 `<title>` 与列结构，数值遵循 `JSON-VALUE-001`（整型字节/秒、`Money` minor units、UTC RFC3339） | 已合入 `main`（随 `v1.3.0` 交付）；有线 + `NEU` + `NEU-2.4G` 密码路径 `live_verified` |
| **v1.3** | `ADR-0029`<br>深澜业务错误提示 | 1. 官方 **`ipgw-key`** 认证（`AuthMethodKey` / `login --method key`），面向无头服务器与无人值守场景<br>2. 深澜常见业务错误脱敏分类（`E2616` 欠费、`no_response_data_error`、设备上限 → 固定白名单 `help_id`） | 显式选择不隐式回退；Key 通过 `CredentialProvider` 托管，严禁 CLI 明文参数与 URL 泄露；严格保持 `PROTO-LOGIN-001` 与 `SEC-LOG-001`；Key 仅用于网关登录 | 已发布 `v1.3.0`；有线 + `NEU` + `NEU-2.4G` 均已完成现网复核 |
| **v1.4** | CLI 体验与排版升级 | 1. 无右框开放表格与 East Asian Width 对齐（中文列置尾防非等宽错位）+ TTY/`NO_COLOR` 语义配色<br>2. 全入口分组 `--help`/`-h` 与子命令帮助<br>3. `ipgw-meta` 常用短参数（`-V/-m/-s/-a/-y`）与 `profile default <name>`<br>4. `ipgw mode` / `ipgw mode set <meta\|legacy>` 持久化模式切换<br>5. 网络超时脱敏 TUN/VPN 排障提示与 TUN/自有路由器使用文档 | 严格保持 `--json` 契约零破坏、继续禁止 `meta` `-p` 密码参数、`ipgw` 分发器不触碰网络与凭据、不绕过系统 DNS/路由边界 | 已发布 `v1.4.0` |
| **v1.5** | `ADR-0030`<br>`MIG-UPDATE-001`<br>精简 `README.md` | 1. 安全自更新：`ipgw-meta update` / `ipgw-legacy update`（`--check` / `-y` / `--json`）<br>2. 精简快速上手版 `README.md`（安装 + 5 条核心命令 + `docs/` 文档导航） | HTTPS-only + 系统 PKI、内外层 `SHA256SUMS` 与 `bundle-manifest.json` 校验、官方安装器与裸目录双布局原子替换及失败回滚 | 已发布 `v1.5.0`–`v1.5.2` |
| **v1.6** | CLI 交互打磨与通俗 `README` | 1. `ipgw update` / `install.ps1` 实时下载进度条与速率<br>2. 慢网络操作 TTY 轻量进度行、无参智能引导、常见错误下一步提示与通俗化 `README.md` | 仅作用于人类模式 `stderr`/展示层，`--json` 零破坏 | 已发布 `v1.6.0` |
| **v1.7** | `ADR-0032`<br>智慧东大 QR + 短信登录抽象 | 1. `--qr-provider neu\|wechat`（智慧东大 App 扫码已设为 CLI 默认，支持 profile 配置）<br>2. 显式 `--qr-image` 私有临时 PNG（`0600`/ACL，退出自动删除）<br>3. SDK 级 `AuthMethodSMS` 与纯人工图形验证码回调（供 CLI 与 WebUI/GUI 复用） | 严禁自动识别/绕过图形验证码；手机号/验证码/QR payload 严禁落盘；严格遵循 `PROTO-LOGIN-001` | 已发布 `v1.7.0` / `v1.7.1`；智慧东大 App 扫码与网关短信登录均已完成校园网现网实测 |
| **v1.8** | CLI 能力补齐与核心层同步 | 1. CLI 新命令：`profile edit`（原地修改、显式清空与安全轮换）、`doctor [--probe]`（默认离线脱敏诊断）、`logout --all`（本机全网卡去重注销）、`logo`（三套彩虹字符画风格）<br>2. CLI 随机彩色字符画 Banner（仅 TTY 人类模式顶层 `help` / `doctor` / `update`，窄终端自适应降级）与 CLI 小修（`network scan` 单网卡超时隔离、`account summary` 短信预检、可取消终端输入）<br>3. SDK / `internal/app` / `internal/config` 底层加固：出口三态（`BindInherit` / `BindDefaultRoute` / `BindExplicitIP`）、换号三态、同进程按出口互斥锁、换号前依赖预检与凭据原子提交下沉<br>4. GUI 后端同步接入三态出口/换号、保活在途取消与持久化错误可见、Profile 原子提交，以及 Linux 桌面端 `BL-016` 托盘快控移入高级设置 | 严格保持 `--json` 单 envelope 零污染与脱敏白名单；`logout --all` 非交互/JSON 强制 `--yes`；`doctor` 默认零网络请求且不读明文凭据；`ipgw-legacy` 保持兼容 | 已发布 `v1.8.0` / `ui-v0.1.13-beta` |
| **v1.9** | 无状态前台保活、配置迁移与排障诊断增强（[ADR-0033](../architecture/decisions/ADR-0033-foreground-keepalive.md)） | 1. 面向 Linux 服务器 / SSH 无桌面场景的**无状态前台 `ipgw-meta keepalive run`**（单 Profile、单出口、可取消与指数退避、禁止自动换号，显式选择密码或 Gateway Key，仅支持 env/file），不读写 `ipgw-web` 状态文件；后台常驻交由 `systemd --user` / `tmux`（附只读 `systemd` unit 生成辅助，不做跨平台自 daemonize）<br>2. 无秘密 `profile export` / `profile import`（先预览冲突与凭据重绑，`--yes` 原子提交，不覆盖已有项）<br>3. 排障与网络诊断增强（`#75` / `#76`）：独立 Clash / Mihomo TUN 与 Fake-IP 中文排障 FAQ，CLI 超时先引导 `doctor --probe` 与 FAQ；增强 `doctor --probe` 通过 `httptrace` 区分 DNS、TCP、TLS、HTTP 与网关响应解析异常，疑似 Fake-IP 仅失败时提示（后续可选扩展网关 / CAS / `:8800` 深度只读检查） | 前台保活严禁静默换号（强制 `SwitchForceRefuse`）；不与 `ipgw-gui` / `ipgw-web` 争抢状态文件或制造双保活冲突；导出文件绝不包含任何明文密码/Key；`doctor` 保持默认零请求且 `--probe` 复用单次匿名只读请求，输出仅含脱敏分类，遵循系统路由绝不绕过 TUN 或修改代理配置 | v1.9.5，`synthetic_covered + live_unverified` |
| **v1.9.6** | 安装升级与分发器 | 旧入口优先时显示实际路径和预期入口，增加 `ipgw help mode` 并补齐两套顶层帮助 | 保留原配置和路径顺序，查看帮助不提交模式变更 | [联合验收](../operations/v1.9-cli-verification.md#release-196) |
| **v1.10** | 面向 Linux / SSH 的轻量交互控制台（规划中） | 面向无桌面 Linux 服务器与 SSH 用户的轻量终端 TUI（`ipgw-meta tui`）：顶部彩色 Logo + 实时状态概览、多账号切换、终端直接扫码登录、`:8800` 在线设备管理、多网卡扫描与脱敏诊断 | 独立子包（不污染单次 CLI 命令路径与 `--json`）；绝不绕过 HTTPS/TLS 或凭据边界；仅在人类 TTY 中启动 | 规划中 |

## UI 版本线（`ui-v*`）近期规划

| 规划阶段 | 关联 Issue | 核心能力 | 安全与数据边界 | 状态 |
|---|---|---|---|---|
| **`ui-v0.2.0-beta`** | `#79` | [本机授权和存储恢复](../architecture/decisions/ADR-0037-local-state-recovery.md)、业务原因与恢复指引、手动检查和重连、同一 UI 的重复出口保护。与 CLI / SDK v1.9.x 联合验证跨进程互斥 | 仅可重试的网络故障和超时定时重试，暂停时保留已取得的出口，冲突等待手动接替 | 已实现，现网覆盖见[能力矩阵](../compatibility/auth-capabilities.md) |
| **`ui-v0.2.0-beta`** | 后台凭据 | [本机用途与分项授权](../architecture/decisions/ADR-0036-ui-background-authorization.md)、Windows GUI 钥匙串同步、自动换号前核对与临时登录保存 | 独立 WebUI 可收紧桌面授权。凭据拒绝后逐项重试。实际唤醒和认证单列验收 | 已实现，现网覆盖见[能力矩阵](../compatibility/auth-capabilities.md) |
| **`ui-v0.2.0-beta`** | `#78` / `#77` | 全年日、周、月累计热力图（官方日值优先，保留明细与快照），逐笔结算与逐月缴费，设置页的套餐及网关流量对比工具，增量与完整拉取，本地筛选分页、导入导出 | [按账号保存](../reference/webui.md#套餐与账单)，保存与定时查询均需单独开启，被动观测复用状态，手动记录只读所选出口 | 已实现，现网覆盖见[能力矩阵](../compatibility/auth-capabilities.md) |
| **`ui-v0.2.3-beta`** | 移动 WebUI 与 BL-058 | 玻璃底栏、横向标题栏及安全区适配，检查独立 WebUI 四个平台的构建信息 | 认证与后台授权条件保持不变，浏览器模拟和真机分开验收 | [联合验收](../operations/v1.9-cli-verification.md#release-196) |
| **后续评估** | `#76` | 桌面端与 WebUI「网络网卡」页手动触发多目标只读网络深度诊断（标明探测来自客户端或 WebUI 服务所在环境） | 不主动绕过系统路由/TUN，不提交凭据，严格脱敏展示 | 评估中 |

## 官网与交互演示

[官网维护手册](../operations/website.md)记录开发、构建和发布检查。初版里程碑见[原始记录](https://github.com/UnbalancedCat/ipgw-meta/blob/9bde3e7c1f5ab8e95041ba536723164c81a4fdcf/docs/upgrade/roadmap.md)。

| 范围 | 内容 | 验证边界 |
|---|---|---|
| 网站与文档 | Astro、Starlight、Pagefind，按公开版本提供安装包、脚本和中文使用指南 | 本地构建和页面检查 |
| GUI / WebUI | 复用客户端组件，展示桌面、窄屏、账单与历史、托盘和自动重连 | 浏览器合成数据，版本见[UI 日志](../../site/src/content/docs/changelog/ui.md) |
| CLI / SDK | 命令行演示与主窗口共享虚构会话，提供 CLI 安装、保活与 Go SDK 文档入口 | 仅预设命令，版本见[CLI 日志](../../site/src/content/docs/changelog/cli.md) |
| 上线 | GitHub Actions 构建，Cloudflare Pages 分开部署预览站与正式站 | 分别验收项目地址、自定义域名与 HTTPS |

## 后续备选（未承诺排期）

- `#77` 的 SDK 和 UI 已支持同月快照比较。CLI 的独立 `account snapshot` 和 `account compare` 以及快照文件契约另行排期。
- Linux / Nix 声明式分发（`flake.nix`）及包管理器渠道（Homebrew / Scoop / Winget）。
- `:8800` 自助服务 QR 扫码轮询现网定位与补齐。
- `ipgw-legacy` 生命周期：整个 1.x 保持兼容，最早于 2.0 移除。
