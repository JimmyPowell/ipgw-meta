---
plan_id: IPGW-META-V1
revision: 2026-12-21
---

# JSON CLI 参考

## JSON-ENVELOPE-001：唯一顶层结构

JSON 模式 stdout 恰好输出一个对象并以一个换行结束：

```json
{
  "schema_version": 1,
  "command": "login",
  "ok": false,
  "error": {
    "code": "interaction_required",
    "message": "登录需要人工验证",
    "retryable": false,
    "details": {
      "interaction": {
        "challenge_kind": "sms_otp",
        "origin_method": "password",
        "capability_status": ["observed_anonymous", "detected_only"],
        "session_binding": "cas_session",
        "resume_mode": "official_portal",
        "tty_required": true,
        "help_id": "AUTH-SMS-001"
      }
    }
  }
}
```

成功时出现 `data`，失败时出现 `error`，两者必须且只能出现一个。`schema_version` 为整数 `1`；`command` 使用规范命令名，参数解析前错误使用 `cli`。

### 分发器帮助

在 `v1.9.6` 中，`ipgw help mode --json`、`ipgw mode --help --json` 和 `ipgw mode -h --json` 均返回以下对象。

```json
{"schema_version":1,"command":"mode.help","ok":true,"data":{"command":"mode"}}
```

查询当前模式用 `ipgw mode --json`，返回的 `command` 为 `mode`。只有 `ipgw mode set` 会保存选择并返回 `mode.set`。详见[分发模式与帮助](cli.md#分发模式与帮助)。

## JSON-ERROR-001：错误对象

`error` 固定包含：

- `code`：[`SDK-ERROR-001`](go-sdk.md) 的稳定字符串；
- `message`：可本地化，仅供人阅读；实现必须按稳定 error code／challenge kind 选择固定的脱敏模板，不得拼接上游错误、原始响应或任意详情；
- `retryable`：对同样输入立即重试是否有意义；
- `details`：按 code 限制的对象，没有详情时为 `{}`。

自动化不得依赖 `message`，只能依赖 code、已记录的 details 字段和退出码，并必须忽略未知字段。`interaction_required` 的 details 使用脱敏 `interaction` 对象；其恢复方式只由固定枚举 `resume_mode` 表达，不提供自由文本动作或投递提示。该对象不得包含 QR payload、手机号、验证码、Cookie、ticket、URL 或原始响应。

v1 的 interaction wire 字段固定为 `challenge_kind`、`origin_method`、`capability_status`、可选 `session_binding`、`resume_mode`、`tty_required` 与可选 `help_id`。`resume_mode` 只允许 `retry_in_tty`、`restart`、`official_portal`；`session_binding` 在会话绑定挑战中使用 `cas_session`。未知恢复方式不得作为自由文本透传。

v1.1 起：
- `session.list` 成功时返回 `data: {"sessions": [{"id","ip","started_at","location"}]}`；
- `account.summary` 成功时返回 `data: {"identity": {"username","name"}, "package": {"used_traffic_bytes","used_duration_seconds","package_cost","balance","overdue"}, "online_session_count", "observed_at"}`；
- `session.kick` 全部成功时返回 `data: {"items": [...], "succeeded": N, "failed": 0}`；存在部分或全部失败时返回 `ok: false`（`error.code` 为首个失败的稳定错误码），并在 `error.details.kick` 中附带脱敏后的逐项结果 `{"items": [{"session_id","outcome","error"?}], "succeeded", "failed"}`，嵌套项错误同样经过固定模板脱敏。
- `login --switch` 失败时，`protocol_changed` 可附 `error.details.protocol_part`。`gateway_logout` 表示注销响应解析失败，`cas_login` 表示 CAS 页面或密码响应解析失败，`gateway_activation` 表示网关激活响应解析失败，`gateway_status` 表示状态响应解析失败。未知阶段仍省略。错误响应不增加会话结果，实际在线状态要在同一出口单独查询。
- `error.details.protocol_part` 扩展白名单包含 `gateway_key`、`dashboard_sso`、`dashboard_home`、`dashboard_kick` 与 `dashboard_log`。每日流量报告沿用 `dashboard_log`。
- `authentication` 错误在识别到深澜业务失败或明确的 CAS 凭据拒绝时可在 `error.details.help_id` 返回固定白名单值（`SRUN-ARREARAGE-001`、`SRUN-RECONNECT-001`、`SRUN-DEVICE-LIMIT-001`、`CAS-CREDENTIALS-001`），绝不透传上游原始文本。

v1.2 起：
- `account.usage` 成功时返回 `data: {"page": N, "records": [{"started_at","ended_at","ip","traffic_bytes","duration_seconds"}]}`；
- `account.bills` 成功时返回 `data: {"page": N, "records": [{"id","cost","traffic_bytes","duration_seconds","date"}]}`；
- `account.recharges` 成功时返回 `data: {"page": N, "records": [{"id","amount","paid_at"}]}`。

v1.8 起：

- `profile.edit` 成功时返回与 `profile.add` / `profile.show` 一致的 `data: {"name","default","profile"}`，凭据仅以引用表示。轮换 keyring 凭据、切换至 keyring 或更换 keyring 引用都要求人类 TTY，在 JSON 模式返回 `config`（退出码 `2`）。切换至 `env` 或 `file` 时须指定 `--credential-ref`，切换至 `prompt` 时省略引用。[编辑 profile](cli.md#编辑-profile)
- `logout.all` 全部成功时返回 `data: {"items": [{"interface":{"name","index","ip"},"outcome","status"?,"error"?}], "succeeded": N, "failed": 0}`。存在部分或全部单项失败时返回 `ok: false`，`error.code` 取首个失败的稳定错误码，`error.details.logout_all` 包含脱敏逐项结果。参数检查失败、网卡枚举失败、没有可用 IPv4 或首项完成前取消时，直接返回错误并省略 `logout_all`。执行中取消时，`error.details.logout_all` 只包含已完成项。
- `doctor` 无 `fail` 项时返回 `ok: true` 与 `data: {"version","os","arch","config_path"?,"probed","checks":[{"id","status","summary"}]}`。存在任一 `fail` 项时返回 `ok: false`（`error.code` 为首个 `fail` 对应的稳定错误码），并在 `error.details.doctor` 附带完整脱敏诊断报告。
- `logo [-s|--style pixel|shade|ascii|all]` 成功时返回 `data: {"style":"all","available_styles":["pixel","shade","ascii"]}`，其中 `style` 为显式选择的值，省略参数时从 `available_styles` 随机选择。所有样式的 JSON 输出均只包含这些数据，终端宽度与彩虹横幅规则仅适用于 [人类输出](cli.md#彩虹横幅与-logo)。

### v1.9 CLI 增量

在 `v1.9.6` 中，`ipgw-meta --json doctor --probe` 用于单次匿名检查，`ipgw-meta --json profile import profiles.json` 只生成预览。脚本先判断退出码和 `ok`，再读取对应的可选字段。

| 情况 | 退出码 | 判断依据 |
|---|---|---|
| 保活出口被占用或无法取得锁 | 2 | `error.code=config`，`error.details.lock_reason` 分别为 `busy`、`unavailable`。普通配置错误可没有此字段 |
| 认证被拒绝 | 4 | `error.code=authentication`，如有 `error.details.help_id` 则按[业务帮助编号](go-sdk.md#v19-业务帮助编号)处理 |
| 网关其他账号在线且拒绝换号 | 5 | `error.code=session_conflict`，不要自动重试换号 |
| 用户取消前台保活 | 130 | `error.code=network` 且 `error.retryable=false`，不会因此注销 |

可选字段缺失时保留原错误分类，不解析人类提示。

既有 `schema_version: 1` 和错误码保持不变。

- `doctor` 仍返回 `checks`。仅失败的 `gateway` 项增加 `failure_stage`，值为 `dns`、`tcp`、`tls`、`http`、`gateway_parse` 或 `unknown`。TCP 失败且实际连接地址疑似 Fake-IP 时才有 `suspected_fake_ip: true`。跳过或复用的连接阶段不会单独报告成功。完整失败报告仍在 `error.details.doctor`。
- `profile.export` 返回 `data.exported` 数量。文件内容独立于 stdout。
- `profile.import` 返回 `items`、`ready`、`applied`、`added` 和 `skipped`。每项只有 `name`、`action`（`add`、`needs_credential`、`conflict`、`skip`）、可选 `provider` 和是否将成为默认项的 `default`。预览可以成功但 `ready=false`。提交时未解决冲突或映射会返回 `config`（2），已建立的预览附在 `error.details.import`。`applied=true` 表示已提交或全部跳过。若发布后持久化未确认，返回失败且 `applied=true`，请先复核目标配置。
- `keepalive.run` 运行期间 stdout 静默，脱敏进度或锁提示可以写入 stderr。脚本只解析 stdout 的单个最终结果。终止错误按既有错误码报告，用户取消为 `network`、`retryable=false`、退出码 130。本机保活锁冲突为 `config`（2），异账号在线为 `session_conflict`（5）。不输出事件流。
- `keepalive.systemd` 在 Linux 返回 `data.unit` 模板文本。未使用 `--json` 时 stdout 只含 unit 正文。

## JSON-VALUE-001：值编码

- 时间：UTC RFC3339 字符串。
- 时长：整数秒，字段以 `_seconds` 结尾。
- 流量：整数 bytes，字段以 `_bytes` 结尾。
- 金额：`{"currency":"CNY","minor_units":1234}`，不得使用浮点数。
- IP：规范字符串；缺失值为 JSON `null`，不得用空字符串冒充未知。
- 枚举使用本文与 SDK 参考定义的小写字符串。

## JSON-STATUS-001：状态示例

离线 status 是成功：

```json
{
  "schema_version": 1,
  "command": "status",
  "ok": true,
  "data": {
    "network": "reachable",
    "session": "offline",
    "username": null,
    "online_ip": null,
    "observed_at": "2026-08-27T00:00:00Z",
    "summary": null
  }
}
```

网络或 TLS 失败必须输出 `ok:false`/`code:"network"`，不能伪装成上述 offline 状态。

## JSON-COMPAT-001：演进规则

- v1 可向对象增加字段和增加非破坏性枚举；消费者必须忽略未知字段。
- 删除、改名、改变类型或改变既有字段语义需要提升 `schema_version`。
- 同一调用不得输出多个 envelope、进度行或 ANSI 控制码到 stdout。
- stderr 可输出脱敏诊断，但脚本不得依赖其内容。
- JSON envelope 的退出码映射必须与 [`CLI-EXIT-001`](cli.md) 一致。

## update 失败原因

执行更新失败时可增加 `error.details.update_reason`。`--check` 和下载失败省略此字段。响应不包含本机路径或安装器输出，具体目录只在人类模式的 stderr 中显示。

| `update_reason` | `error.code` / 退出码 | 含义 |
|---|---|---|
| `not_writable` | `config` / 2 | 当前用户无法写入安装位置。`error.details.update_target` 为 `install_root`（安装目录）、`bin_dir`（命令入口目录）或 `program_dir`（独立解压的程序目录） |
| `unsafe_layout` | `config` / 2 | 无法确认当前安装的目录归属 |
| `install_failed` | `internal` / 1 | 文件已通过校验，但在本机安装失败 |
| `verification_failed` | `protocol_changed` / 6 | 发布文件不完整或未通过校验 |

以上情况的 `retryable` 均为 `false`。`not_writable` 和 `install_failed` 也可能出现在安装阶段，不能据此认定原版本未改动，请核对三个入口的版本。下载失败仍为 `network`（3）且 `retryable=true`，用户取消为 130。

## 前台保活锁

`keepalive.run` 在 `config`（退出 2）下可增加 `error.details.lock_reason`，值为 `busy`（占用）或 `unavailable`（无法取得锁）。普通配置错误省略此字段。异账号仍为 `session_conflict`（退出 5），认证拒绝仍为 `authentication`（退出 4），可通过 `error.details.help_id` 进一步分类。
