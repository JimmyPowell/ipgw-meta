---
plan_id: IPGW-META-V1
revision: 2026-12-11
---

# 功能与兼容迁移矩阵

兼容目标是用户工作流、配置迁移和命令意图，不包含旧输出字节、错误退出码或危险副作用。

## MIG-CMD-001：无参数旧版登录

- 旧能力：无参数调用会直接登录。
- v1 目标：`ipgw-legacy` 保留旧工作流；`ipgw-meta` 无参数仅显示只读状态或帮助。
- 入口与阶段：legacy/meta，M2。

## MIG-CMD-002：核心登录命令

- 旧能力：login、logout、status 和 info 分散实现。
- v1 目标：统一进入 Go SDK，由 meta 提供稳定命令，并保留 legacy 工作流映射。
- 入口与阶段：SDK + CLI，M1–M2。

## MIG-NET-001：接口绑定与网络扫描

- 旧能力：指定接口并显示接口信息。
- 扫描行为为本地枚举可用 IPv4，再逐出口只读探测网关状态。`all` 扫描全部可用接口，`bound` 只扫描指定本机 IPv4，结果逐接口记录状态或错误。
- 入口与阶段：SDK + CLI（M1–M2），1.x WebUI 和桌面端复用 `internal/app` 的 `ListInterfaces` 与 `Status`，各入口组装扫描范围与结果。v1.8 为共享应用层加入三态出口绑定。

## `neucn/ipgw` JSON 配置

此项由 [`MIG-CONFIG-001`](../operations/config-migration.md#mig-config-001目标布局)权威声明。v1 通过 `profile migrate` 执行预览、备份、冲突处理和幂等迁移，阶段为 M2。

## MIG-CONFIG-002：当前 Meta YAML 配置

- 旧风险：当前 Meta YAML 可能包含旧字段或不安全的凭据表示。
- v1 目标：通过 `profile migrate` 迁移；损坏配置必须停止，不得静默丢弃或覆盖。
- 入口与阶段：profile migrate，M2。

## MIG-CRED-001：旧凭据存储与参数密码

- 旧风险：Base64 配置和命令行参数可能泄露密码。
- v1 / 1.x 目标：现代入口使用 keyring、env、权限受限文件或 TTY prompt；YAML 只保存 provider 引用，禁止明文存储密码与 Gateway Key。
- Legacy 1.x 兼容：`ipgw-legacy` 在 1.x 周期内继续接受 `-p` 参数以兼容既有脚本，但会在 `stderr` 明确提示 shell 历史泄露风险，建议迁移到 `env` / `file` / `keyring` provider 或 `ipgw-meta`（详见 [CLI 参考](../reference/cli.md)）。
- 入口与阶段：app/provider/legacy，M2。

## MIG-MODE-001：三入口模式切换

- 旧能力：单一二进制具有固定默认行为。
- v1 目标：legacy、meta 与 dispatcher 原子发布；现有安装不得静默切换模式。
- 入口与阶段：install bundle，M2–M3。

## MIG-SESSION-001：在线会话管理

- 旧能力：设备列表、精确下线和批量下线。
- 迁移目标：先建立 SDK domain model，再进入 meta CLI，最后补充 legacy 映射。
- 入口与阶段：session，v1.1 已实现（`DashboardSession`、`ipgw-meta session {list, kick}`、`ipgw-legacy kick` / `info -d`）。

## MIG-USAGE-001：套餐与当前用量

- 旧能力：查询套餐和当前用量。
- 迁移目标：先进入 SDK domain model，再进入 meta CLI，最后补充 legacy 映射。
- 入口与阶段：account，v1.1 已实现（`AccountSummary`、`ipgw-meta account [summary]`、`ipgw-legacy info -i/-a`）。

## MIG-BILL-001：历史用量、账单与缴费记录

- 旧能力：历史用量、账单和只读缴费/充值记录查询（不含在线支付交易）。
- 迁移目标：按 SDK、meta、legacy 顺序迁移，且不得将 Dashboard HTML 或 API 细节暴露为公共 SDK 类型。
- 入口与阶段：account，v1.2 已实现（`ListUsageHistory`/`ListBills`/`ListRecharges`、`ipgw-meta account {usage, bills, recharges}`、`ipgw-legacy info -l/-b/-r/-a`）。

## v1.3：Gateway Key

- 通过 `login --method key` 显式选择官方 Gateway Key。由 credential provider 读取密钥，按 `PROTO-LOGIN-001` 验证最终身份。Gateway Key 仅用于网关登录。见 [ADR-0029](../architecture/decisions/ADR-0029-gateway-key-auth.md)。

## MIG-UPDATE-001：安全自更新

- 旧风险：旧版自更新缺少完整性校验、大小限制和原子回滚。
- 1.x 目标：v1.5 起依据 [`ADR-0030`](../architecture/decisions/ADR-0030-self-update-trust-and-atomic-apply.md) 恢复 `ipgw-meta update` / `ipgw-legacy update`（HTTPS-only、内外层 SHA-256 + `bundle-manifest.json` 校验、官方安装器与裸目录双布局原子替换及失败回滚）。
- 入口与阶段：meta / legacy，v1.5 已实现。

## v1.7：扫码与主动短信登录

- `login --method qr` 支持 `--qr-provider neu|wechat`，CLI 默认 `neu`（智慧东大 App）。`--qr-image` 在私有临时目录生成 PNG，退出时自动清理。
- `login --method sms` 由用户在交互模式中完成图形验证码和短信验证码。网关扫码与主动短信均已现网验证。`:8800` 自助服务 QR/SMS 仍为 `live_unverified`，密码或扫码后触发的被动短信挑战仍为 `detected_only`。见 [认证能力矩阵](../compatibility/auth-capabilities.md)。

## v1.8：CLI 命令与共享应用层

- `profile edit` 原地修改配置，支持显式清空绑定以及安全轮换托管凭据。`doctor [--probe]` 默认离线诊断，显式 `--probe` 才探测网关。
- `logout --all` 按本机可用 IPv4 去重并聚合注销结果，JSON/非交互调用须提供 `--yes`。`logo` 提供三种字符画风格与纯文本降级。见 [CLI 参考](../reference/cli.md)。
- CLI、WebUI 和桌面端共用应用层的出口绑定、换号与逐出口注销操作。各入口按各自的错误处理规则聚合本机批量注销结果。Profile 凭据与配置提交共用事务逻辑，自动重连规则可明确选择默认路由和禁止换号。见 [WebUI 与桌面端参考](../reference/webui.md)。

## v1.9 前台保活、跨机迁移与分阶段诊断

- `keepalive run` 和 Linux 用户服务模板见 [ADR-0033](../architecture/decisions/ADR-0033-foreground-keepalive.md)。同机 UI 后端随独立版本线接入出口锁。
- `profile export/import` 使用[独立交换文件](../operations/config-migration.md#profile-transfer)，原有 `profile migrate` 仍用于历史配置。
- `doctor --probe` 复用单次状态请求，配合 [TUN 排障 FAQ](../runbooks/tun-troubleshooting.md)。未探测 CAS 和自助服务。

## 明确不迁移

- HTTP 凭据/ticket 传输、TLS 跳过、自动不安全降级。
- 把公网连通性当作登录成功、注销失败后继续切换账号。
- 打印错误仍返回退出码 `0`。
- 在日志、JSON、配置或 fixture 中存储凭据与认证材料。
- CLI 稳定发布包保持独立。桌面 GUI 与无头 WebUI 通过 `ui-v*` 独立发布，见 [ADR-0031](../architecture/decisions/ADR-0031-webui-desktop-and-keepalive.md)。
- CLI 守护进程、多语言 RPC、通用协议插件和 command credential provider。
