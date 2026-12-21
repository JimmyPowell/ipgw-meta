---
title: SSE 实时事件
description: 订阅本机事件、解释初始快照并在断线后恢复。
---

## 建立订阅

管理界面通过同源的 `GET /api/v1/events` 订阅，沿用[管理会话](/developer/http/#调用约定)。成功时响应 `text/event-stream`，失败先检查 HTTP 状态和访问权限。服务端先订阅再发送初始 `keepalive` 和 `qr_status`，桌面窗口还会得到 `preferences`。每 25 秒发送一条心跳注释。

## 数据格式

```text
event: status
data: {"type":"status","timestamp":"2026-12-01T00:00:00Z","data":{"network":"reachable","session":"offline","observed_at":"2026-12-01T00:00:00Z"}}

```

空行分隔事件。读取命名事件后解析 JSON，外层 `type` 表示类别，`timestamp` 是发送时间，`data` 的结构由类别决定。上例表示网关可达、会话离线。心跳无需解析。

## 事件速查

| 事件 | 范围 | data 与处理 |
| --- | --- | --- |
| `status` | 通用 | network、session，可含 probe_window。收到变化时按对应窗口和出口更新 |
| `keepalive` | 通用 | state、rules、online_count 等完整重连快照 |
| `activity` | 通用 | id、action、outcome、timestamp，近期操作也可读 activities |
| `log` | 通用 | id、level、source、message，按标识合并，避免持久化敏感信息 |
| `update_progress` | 通用 | state、target_version、progress_percent，本机更新任务进度 |
| `autostart` | 桌面 | available、enabled，更新开机启动开关 |
| `preferences` | 桌面 | 当前偏好，包含 window_mode、mini_always_on_top 等 |
| `qr_prompt` | 内部 | 临时交互载荷和 expires_at，仅用于当前扫码界面，用后丢弃 |
| `qr_status` | 内部 | state、provider、outcome，结束后清除临时图像 |
| `sms_captcha` | 内部 | image_data_url，仅当前人工验证界面临时展示 |
| `sms_status` | 内部 | state、outcome、error_code，按界面提示操作 |
| `dashboard_data` | 内部 | summary 或 sessions，可能只有部分结果 |
| `history_changed` | 内部 | profiles、storage、schedule、import 或 snapshots 等变化标记，重新读取相关内容 |
| `history_sync` | 内部 | account、id、state、page、count 等任务进度 |

## 断开与恢复

连接中断后不要假定缺失事件会自动重放。恢复时按需重新读取状态、任务和列表，忽略未知事件。若返回 401，停止重连并让管理员在界面完成授权。扫码和短信过程不保存、不转发、不写日志。
