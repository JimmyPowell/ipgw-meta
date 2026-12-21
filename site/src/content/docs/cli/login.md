---
title: 登录与注销
description: 选择登录方式、处理换号、注销指定出口。
---

## 登录当前出口

```bash
ipgw-meta login --profile campus --method qr --qr-provider neu
```

`-m` 或 `--method` 选择方法。默认 `password` 使用该配置托管的校园密码，`key` 需关联 Gateway Key。`qr` 选择扫码，`--qr-provider` 可用 `neu` 或 `wechat`，未指定时先看配置，再回退到智慧东大。`--qr-image` 额外生成临时私有图片。`sms` 需要在交互终端完成人工验证。详情见[认证方式](/guides/auth-methods/)。

示意结果为 `already_online`，表示该出口已是目标账号，无需再次登录。另一个账号在线时默认拒绝，返回 5。确认可以断开旧会话后才用 `-s` 或 `--switch`。换号失败时先复查当前状态。

## 注销本机出口

```bash
ipgw-meta logout --profile campus
```

当前目标已离线时返回 `already_offline`。`--all` 或 `-a` 会逐个注销本机可用 IPv4，与 `--bind-ip` 互斥。交互终端会请求确认，取消返回 130。脚本或 JSON 模式批量操作需明确传 `--yes`。任何一项失败都应核对逐项结果，退出码取首个失败。

:::caution
若想断开另一台设备，先[查看在线设备](/cli/sessions/)。注销本机多个出口与下线账号的全部设备影响范围不同。
:::
