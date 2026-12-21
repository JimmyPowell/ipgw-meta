---
title: 入口与旧版兼容
description: 识别分发模式，逐步迁移旧命令。
---

## 查看和修改默认模式

```bash
ipgw mode show
ipgw --mode meta status
ipgw mode set meta
```

第一条查看模式和来源，例如当前 `legacy` 来自 `launcher.yaml`。第二条只对本次生效，第三条持久切换，影响以后通过 `ipgw` 运行的脚本。`ipgw mode` 等同于 `mode show`。`mode set` 也接受 `legacy`，两种操作都支持 `--json`。

优先级依次为 `--mode`、`IPGW_MODE`、`launcher.yaml`、安装默认值。新安装默认 meta，升级保留已有选择。需要稳定行为时直接使用目标二进制。

## 旧脚本对照

| 旧入口 | 含义与迁移 |
| --- | --- |
| `ipgw-legacy` 无参数 | 会尝试登录。改用 `ipgw-meta login` 明确执行 |
| `info` | 只查当前状态，可换成 `status` |
| `info -a` | 汇总套餐、设备和第一页明细，按需拆为 `account` 与 `session list` |
| `info -i`、`-d` | 分别查询套餐和设备 |
| `info -l N`、`-b N`、`-r N` | 查询第 N 页用量、账单、缴费记录 |
| `kick` | 核对本人设备后改用 [session kick](/cli/sessions/) |
| `update --check` | 与现代入口共用更新机制 |

先在独立终端核对输出，再替换脚本。避免把凭据写入进程参数。旧配置请参考[迁移指南](/getting-started/migration/)。
