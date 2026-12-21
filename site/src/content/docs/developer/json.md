---
title: CLI JSON
description: 解析单条结构化输出，区分查询成功、在线状态和人工验证。
---

## 请求与输出

```bash
ipgw-meta --json status
```

`--output json` 与 `--json` 等效。标准输出写一个对象并以换行结束。把诊断提示留在标准错误，不要混入解析器。保活进程只在结束时输出结果。

## 成功示例

```json
{
  "schema_version": 1,
  "command": "status",
  "ok": true,
  "data": {
    "network": "reachable",
    "session": "online",
    "username": "20260001",
    "online_ip": "10.10.24.108",
    "observed_at": "2026-12-01T00:00:00Z"
  }
}
```

先检查 `schema_version`，再看 `ok`。`command` 使用规范命令名，参数解析前出错可能是 `cli`。离线时 `ok` 仍可为真，不能假设 `username`、`online_ip` 或 `summary` 存在。流量按字节、时长按秒、金额按 `currency` 和 `minor_units` 读取，未知值保留为空。

## 失败示例

```json
{"schema_version":1,"command":"login","ok":false,"error":{"code":"interaction_required","message":"需要人工确认","retryable":false}}
```

`data` 和 `error` 只出现一个。按 `error.code` 分支，`message` 仅用于展示。`details` 可补充 `protocol_part`、`help_id` 或 `lock_reason`，允许将来增加字段。上例退出码 7，停止重试并通知用户。

## 分发器帮助

```bash
ipgw help mode --json
```

`ipgw mode --help --json` 和 `ipgw mode -h --json` 返回相同的结果。成功时 `command` 是 `mode.help`，`data.command` 是 `mode`。要读取当前模式，用 `ipgw mode --json`，它的 `command` 是 `mode`。只有 `ipgw mode set` 会保存默认选择，成功时返回 `mode.set`。详见[入口与旧版兼容](/cli/legacy/)。

## 在脚本中判断

```bash
result=$(ipgw-meta --json status)
rc=$?
if [ "$rc" -eq 0 ]; then
  printf '%s\n' "$result" | jq -e '.schema_version == 1 and .ok and .data.session == "online"'
else
  printf '查询失败，退出码 %s\n' "$rc" >&2
  exit "$rc"
fi
```

示例依赖 `jq`，只输出布尔判断。需要确认特定账号时还要在进程内比较用户名。参考[退出码及恢复方式](/developer/errors/)。
