---
title: 错误码与退出码
description: 在命令行、Go SDK 和 HTTP 接口中正确处理失败。
---

## 按错误分类恢复

CLI 优先读取进程退出码与 `error.code`。Go 使用 `ipgw.CodeOf(err)` 或 `ipgw.IsCode`。HTTP 列是 SDK 错误常用映射，管理鉴权、文件和历史接口还需检查自己的状态与错误对象。

| 退出码 | 代码或原因 | HTTP 与操作建议 |
| --- | --- | --- |
| 0 | 查询或操作成功 | 仍需核对业务状态 |
| 1 | `internal` 或未分类 | 500，保留阶段信息，停止重复写入 |
| 2 | `config`、`invalid_argument`、`unsupported` 或用法错误 | 400，检查参数、配置和能力 |
| 3 | `network`、超时 | 502 或 504，确认网络后有限退避 |
| 4 | `authentication` | 401，区分管理授权和校园认证，先人工核对 |
| 5 | `session_conflict` | 409，先确认其他账号，不自动换号 |
| 6 | `protocol_changed` | 502，检查版本和失败阶段 |
| 7 | `interaction_required` | 428，交给用户在可信终端完成 |
| 130 | 用户取消 | 停止当前任务，保活退出不会注销 |

## 判断能否重试

若 `retryable` 不为真，不自动循环。读取失败可先做[网络诊断](/cli/network/)。写入超时先查询真实结果。批量操作可能部分成功，应先核对已完成项。保活返回 2 时，`lock_reason` 为 `busy` 表示出口已占用，`unavailable` 则需确认目录和文件锁能力。
