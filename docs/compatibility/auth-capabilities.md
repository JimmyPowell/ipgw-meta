---
plan_id: IPGW-META-1X
revision: 2026-12-21
---

# 认证能力矩阵

## v1.9.6 与 ui-v0.2.3-beta 的证据范围

本轮未改变认证方式、登录成功判据或后台授权条件。发版前在 `a8c16c0` 离线复查了[换号失败分类](../upgrade/backlog.md#bl-044-换号失败的退出码分类)和[历史同步暂停与重试](../upgrade/backlog.md#bl-036-历史同步暂停与重试用例偶发失败)。本次正式包的校园网复核按[联合验收安排](../operations/v1.9-cli-verification.md#release-196)另行记录，未实测项为 `live_unverified`。

## v1.9.5 与 ui-v0.2.0-beta 的证据范围

| 范围 | 已有证据 | 仍需区分的部分 |
|---|---|---|
| 单次登录与自助服务 | 下方按版本和网络列出历史现网结果 | 旧版成功不证明同一路径在新提交已复测。遇到被动挑战仍需人工处理 |
| CLI 前台保活 | `password` / `key` 配合 `env` / 受限 `file`，网络退避、固定目标与禁止换号有自动化覆盖 | Linux SSH 真实断网恢复与跨客户端互斥为 `live_unverified` |
| UI 与 CLI 同机运行 | [第一阶段 Windows 验收](../operations/2026-12-17-windows-acceptance.md)与[第二阶段 Windows 验收](../operations/2026-12-17-windows-phase2-acceptance.md)记录了具体构建的双向互斥与恢复 | 不外推到其他系统、容器隔离或不同锁目录。首次换号失败的原始原因仍在跟踪 |
| GUI / WebUI 后台任务 | [代码候选回归](../upgrade/internal-versions.md)覆盖权限、暂停、互斥与重试 | 真实认证、完整历史同步周期与系统唤醒按实测提交单列。新提交未复测项为 `live_unverified` |

[IPGW Key](https://ipgw.neu.edu.cn/ipgw-key/) 仅用于支持它的网关认证。UI 自动重连和账单自动同步分别授权，均需统一身份认证密码。仅 Windows 桌面版支持使用系统钥匙串执行账单自动同步。

2026-12-02 发布门禁与现网状态对齐：自 2026-11-30 发布流程精简（提交 `79ac51a`）起，历史不可变 Candidate 晋升链与 BHK 辅助门禁文档已归档，现行 CI 与发版步骤以 [发布操作手册](../operations/release.md) 为准。Wi-Fi 能力继续按 SSID 分别记录，且**网关 Terminal QR** 与 **`:8800` 自助服务 QR** 分开记录：

- 已复核范围（2026-12-02，`windows/amd64`）：
  - `v1.3.0`（提交 `09f00d1`）：有线校园网、无线 `NEU`、无线 `NEU-2.4G` 均已完成 `password`、网关 `qr`（`wechat`）、`key`、`logout` 及 `:8800` 密码主路径复核（业务成功、最终在线与目标用户名精确匹配）。
  - `v1.7.0`（提交 `5b068e6`）：校园网实测完成智慧东大 App 扫码（`--method qr --qr-provider neu --qr-image`，含临时 PNG 自动删除）与官方手机短信登录（`--method sms`，含私有图形验证码自动删除）全链路闭环及 `PROTO-LOGIN-001` 精确身份校验（脱敏记录见 [实施状态](../upgrade/status.md)）。
- 未复核/暂缓范围：`NEU-Mobile` 暂缓；`:8800` 自助服务 QR / SMS 路径单列为 `live_unverified`；密码/扫码后的被动短信挑战与设备验证仍为 `detected_only`；异账号切换仍为 `live_unverified`。

## AUTH-STATUS-001：能力状态词汇

| 状态 | 含义 |
|---|---|
| `observed_anonymous` | 可在官方匿名页面或公开脚本观察到，不代表真实账号路径可用 |
| `synthetic_covered` | 合成 fixture 与状态机测试通过，不代表真实网络通过 |
| `live_unverified` | 已实现但尚未完成当前版本真实校园网验证 |
| `live_verified` | 当前候选版本已按证据规范完成真实网络验证 |
| `supported` | 自动化、真实验证、文档和发布门禁均满足 |
| `detected_only` | 只识别挑战并安全失败，不执行挑战 |
| `unknown` | 无足够证据判断 |

状态可组合，但不得从匿名观察或第三方实现直接提升为 `supported`。真实证据失效或协议改变时必须降级。

## 当前矩阵

### AUTH-PASSWORD-001：CAS 用户名密码

- 状态：`synthetic_covered + live_verified`（有线校园网、无线 `NEU`、无线 `NEU-2.4G` 均已实测通过；`NEU-Mobile` 暂缓）。
- v1/1.x 行为：动态发现 CAS 表单和同源公开脚本公钥；当前官方协议的 RSA-512 PKCS#1 v1.5 字段只作为系统 PKI HTTPS 内的兼容封装，并受 [`ADR-0014`](../architecture/decisions/ADR-0014-cas-rsa-compatibility-envelope.md) 的来源、大小和明文容量约束。密码 POST 按 [`ADR-0015`](../architecture/decisions/ADR-0015-cas-submit-closed-fields.md) 只提交六个明确字段，不透传页面其他控件。经 HTTPS activation 后精确验证最终身份。
- 发布门禁：按 [发布操作手册](../operations/release.md) 与 [现网验收清单](../operations/daytime-verification-checklist.md) 在拟发布提交上完成有线/Wi-Fi 关键路径复核并留存脱敏记录。

### AUTH-QR-001：Terminal QR（区分扫码渠道与网关 / `:8800` 自助服务）

- 扫码渠道（`--qr-provider`，v1.7 新增，见 [`ADR-0032`](../architecture/decisions/ADR-0032-qr-providers-temp-image-and-sms-interaction.md)）：
  - `wechat`（企业微信/微信，`/tpass/qyQrLogin` + `/tpass/checkQRCodeScan`）：网关登录 QR 状态为 `observed_anonymous + synthetic_covered + live_verified`（有线校园网、无线 `NEU`、无线 `NEU-2.4G` 均已实测通过）；`:8800` 自助服务 QR 为 `synthetic_covered + live_unverified`。
  - `neu`（智慧东大 App，`/tpass/qrLogin?action=create` + `/tpass/qrLogin?action=check`）：网关登录 QR 状态为 `observed_anonymous + synthetic_covered + live_verified`（2026-12-02 校园网实测闭环通过，已设为 CLI 默认扫码渠道）；`:8800` 自助服务 QR 为 `synthetic_covered + live_unverified`。
- v1/1.x 行为：仅通过显式 `--method qr` 启用；由 TTY 呈现、SDK 轮询，不自动回退到其他登录方式；可选 `--qr-image` 在私有临时目录导出 PNG 并在结束/取消后自动删除。
- 发布门禁：拟发布提交须通过网关 Terminal QR 关键路径复核；未实测通过的渠道或 `:8800` 自助服务 QR 在 Release Notes 中明确标为 `live_unverified`。

### AUTH-KEY-001：官方 Gateway Key（`ipgw-key`）

- 状态：`synthetic_covered + live_verified`（有线校园网、无线 `NEU`、无线 `NEU-2.4G` 均已实测通过，含离线登录与在线幂等预检；见 [`ADR-0029`](../architecture/decisions/ADR-0029-gateway-key-auth.md)）。
- 1.3 行为：仅通过显式 `--method key` 启用，不与 `password`/`qr` 隐式回退；通过 `CredentialProvider` 读取 Key（禁止 YAML 明文与 `--key` 参数），仅经系统 PKI HTTPS 调用 `https://ipgw.neu.edu.cn/ipgw-key/ippass?key=<KEY>`（拒绝重定向、URL 不进入错误与日志，现网 JSON 响应形态 `{"res":bool,"msg":string}`），并按 `PROTO-LOGIN-001` 复核最终在线状态与 `ExpectedUsername`。仅用于网关登录，不提供 `:8800` 自助服务会话。
- 发布门禁：拟发布提交在有线/Wi-Fi 环境完成离线到 `ExpectedUsername` 精确匹配的复核并留存脱敏记录。

### AUTH-SMS-001：官方手机短信登录（`--method sms`）与密码后短信挑战

- 官方主动短信登录（`--method sms`，v1.7 新增，见 [`ADR-0032`](../architecture/decisions/ADR-0032-qr-providers-temp-image-and-sms-interaction.md)）：
  - 网关短信登录状态：`observed_anonymous + synthetic_covered + live_verified`（2026-12-02 校园网实测全链路闭环通过，含图形验证码临时私有文件自动清理与 `PROTO-LOGIN-001` 精确身份校验）；`:8800` 自助服务短信登录为 `synthetic_covered + live_unverified`。
  - 行为：仅通过显式 `--method sms` 在人类 TTY / GUI 交互环境下启用；SDK 拉取同源 `/tpass/code` 图形验证码原始字节并交给调用方由用户本人查看输入（**严禁自动识别或绕过图形验证码**）；CLI 将图形验证码写入私有临时目录并在输入完成或取消后自动删除；手机号、图形验证码与 6 位短信验证码均归入 `SEC-SECRET-001`（仅内存消费，不落盘、不写入日志）。
- 密码/扫码登录后的被动短信挑战：状态仍为 `observed_anonymous + detected_only`，识别后返回 `interaction_required`（退出码 `7`）。
- 发布门禁：拟发布提交在校园网完成网关短信登录关键路径复核；`:8800` 短信登录若尚未实测，在 Release Notes 中标为 `live_unverified`。

### AUTH-DEVICE-001：设备验证与信任设备

- 状态：`observed_anonymous + detected_only`。
- v1 行为：识别挑战并提供官方门户指引，不代替用户完成验证。
- 发布门禁：不阻塞 v1。

### AUTH-UNKNOWN-001：未识别挑战

- 状态：`unknown`。
- v1 行为：fail closed，返回 `interaction_required` 或 `protocol_changed`，不得误报成功或密码错误。
- 发布门禁：必须证明无秘密泄漏。

### AUTH-CONFLICT-001：异账号冲突与显式切换

- 状态：`synthetic_covered + live_unverified`。
- v1 行为：目标账号与当前在线账号不同时，默认在读取凭据前返回 `session_conflict`；只有显式 switch 才能注销。注销响应和最终 offline 验证任一失败时必须停止，不得继续认证。
- 真实限制：当前只有一个授权校园账号，不借用第二账号、不在真实环境主动制造冲突或切换。
- 发布门禁：完整合成状态机、凭据延迟读取和 logout failure 测试必须通过；缺少第二账号的 live 验证不阻塞 v1，release notes 必须明确 `live_unverified`。

## AUTH-CHALLENGE-001：统一挑战结果

任意认证方法都可能得到以下结果：成功、`authentication`、`interaction_required`、`protocol_changed`。挑战不得被误报为密码错误或登录成功。

普通 CAS HTML 登录页必须先按 HTML DOM 识别，再在移除 dormant script/template/hidden controls 后检查活动挑战；页面内 JavaScript 的括号或对象字面量不构成 JSONP 响应证据。只有覆盖整个响应的严格 JSON/JSONP envelope 才能被接受为结构化挑战，具体边界见 [`ADR-0013`](../architecture/decisions/ADR-0013-cas-html-before-jsonp.md)。

`interaction_required` 的结构化 details 只允许包含：

- `challenge_kind`：`sms_otp`、`device_verification`、`account_setup`、`qr_approval`、`unknown`；
- `origin_method`；
- `capability_status`；
- 可选 `session_binding`；v1 的会话绑定值使用 `cas_session`；
- `resume_mode`：只允许 `retry_in_tty`、`restart`、`official_portal`；
- `tty_required` 与可选稳定 `help_id`。

恢复方式只能由固定 `resume_mode` 表达，不增加未列出的自由文本动作或投递字段。不得包含手机号、验证码、QR payload、Cookie、ticket、TGT、LT、原始页面或认证 URL。

错误 `message` 可本地化，但实现必须按稳定 error code／challenge kind 使用固定脱敏模板，不得拼接上游错误或任意详情；自动化不得依赖 message。

## AUTH-QR-002：Terminal QR 契约

- `ExpectedUsername` 必填，最终在线 username 必须精确匹配。
- QR payload 只在内存中传给 InteractionHandler，SDK 负责轮询、取消、过期和最终页面解析。
- SDK 不启动浏览器、不假定 GUI、不持久化二维码会话。
- TTY 人类模式将二维码和说明写入 `stderr`；stdout 保留业务数据。显式指定 `--qr-image` 时，CLI 额外在仅当前用户可读写的私有临时子目录（Unix `0700`/`0600`、Windows 受保护当前用户 DACL）写出一次性 PNG 并将路径输出至 `stderr`，在成功、失败、过期或取消时自动删除临时目录与图片。
- 非 TTY、JSON 模式或无法安全呈现时不显示、不轮询，立即返回 `interaction_required`，CLI 退出码为 7。
- QR redirect 后仍必须解析最终页面；出现 OTP 或设备验证时继续返回相应挑战，不得宣告成功。

## AUTH-SMS-002：密码/扫码后被动短信挑战（不可实测分支）

本节仅针对密码或扫码登录后由 CAS 被动触发的二次短信挑战（主动短信登录 `--method sms` 见 `AUTH-SMS-001`）。当前没有可可靠触发被动二次短信挑战的测试条件，因此该分支只实现识别、分类、脱敏错误和安全引导，合成测试不能被记录为真实支持。首次真实触发时只允许生成绑定候选、网络类型、来源认证方法、`interaction_required` 结果和固定能力状态的私有证据；不得增加投递目标、手机号、页面、URL、details 或自由文本。该运行保持 blocked，不能替代 password/QR 成功门禁。
