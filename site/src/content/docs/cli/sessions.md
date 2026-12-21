---
title: 在线设备
description: 列出本人账号的在线设备，理解逐项下线结果。
---

## 查看会话

```bash
ipgw-meta session list --profile campus --method qr
```

用自助服务查询该账号名下的在线设备。默认用密码，也支持 `-m qr` 和 `-m sms`，扫码可指定 `--qr-provider` 与 `--qr-image`。Gateway Key 无法查询。示意结果为设备编号 12 在 `10.10.24.108`，编号 15 在 `10.10.24.109`。编号随会话变化。

## 下线选定设备

先确认设备归属和最新编号。`session kick` 接受一个或多个纯数字会话 ID，认证参数与列表相同。

```bash
ipgw-meta session kick --help
```

例如选中 12 和 15 时，结果可能为 12 成功、15 已失效。批量操作逐项处理，存在失败时返回首个失败的非零退出码。再次列出设备，只核对未完成项。

:::caution
`--all` 与编号互斥，会影响所有会话。非交互或 JSON 下需明确 `--yes`，交互终端拒绝确认返回 130。只需要断开本机时请看[注销](/cli/login/#注销本机出口)。
:::
