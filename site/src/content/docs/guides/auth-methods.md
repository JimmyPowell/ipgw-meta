---
title: 认证方式
description: 选择账号密码、智慧东大或微信扫码、短信验证码和官方 ipgw-key，按场景完成校园网登录。
---

接入校园网后，在「首页」的「临时登录」区域直接选择方式，或选择已保存的配置。先核对学号或工号，登录完成后客户端会核对最终在线账号。使用 WebUI 时，请通过 [HTTPS](/getting-started/web-docker/#为跨设备访问配置-https) 访问。

| 方式 | 适合什么场景 | CLI 登录参数 |
| --- | --- | --- |
| 统一身份认证（CAS）密码 | 网关登录、自动重连、设备管理与账单查询 | `-m password`，可省略 |
| 智慧东大 App 或微信 / 企业微信扫码 | 手边有手机，希望免输密码 | `-m qr` |
| 短信验证码 | 可以收学校的登录短信，并能亲自输入图形验证码 | `-m sms` |
| IPGW Key | 网关登录、CLI 前台保活 | `-m key` |

## 账号密码托管

1. 打开「账号配置 → 新增配置」，填写配置名和学号或工号，凭据用途选 CAS 密码。
2. 桌面端默认使用系统钥匙串。独立 WebUI 和 Docker 默认「每次输入」，也可引用环境变量或受限文件。受限文件保存在运行服务的机器上，内容未加密。
3. 在「首页」选中配置，点「托管登录」或「临时输入登录」。CLI 用户可先[建立配置](/getting-started/cli/#7-条常用命令)，再执行 `ipgw-meta login`。

保存配置后，仍需分别授权[自动重连](/guides/network-and-reconnect/)和[账单自动同步](/guides/devices-and-billing/#保存和自动同步)。若修改了凭据来源或用途，请按提示重新授权。[忘记统一身份认证密码](https://pass.neu.edu.cn/tpass/pwd)

## 智慧东大 App 或微信 / 企业微信扫码

在「首页」点「扫码登录」，选智慧东大 App 或微信 / 企业微信。用对应 App 扫码，在手机上确认本次登录，再回到客户端查看结果。

在交互终端中，先为学号建立配置。若只打算用扫码或短信，可使用下方的 `prompt` 方式，创建时只需提供学号。将示例 `20260001` 换成自己的学号。

```bash
ipgw-meta profile add campus --username 20260001 --credential-provider prompt --default
```

按扫码渠道选一条命令运行。

```bash
ipgw-meta login -m qr                       # 默认使用智慧东大 App
ipgw-meta login -m qr --qr-provider wechat  # 微信 / 企业微信
```

终端显示不完整时，可在可信的交互环境下追加 `--qr-image`。CLI 会把二维码暂存为仅当前用户可访问的 PNG，登录完成、失败或取消后自动删除。请在本机打开，避免转发二维码。查看[扫码与短信交互规范（ADR-0032）](https://github.com/UnbalancedCat/ipgw-meta/blob/main/docs/architecture/decisions/ADR-0032-qr-providers-temp-image-and-sms-interaction.md)。

## 短信验证码

在「首页」选「短信登录」，或在交互终端运行 `ipgw-meta login -m sms`。按提示填写手机号，亲自查看并输入图形验证码，收到短信后输入 6 位验证码。CLI 会提示从哪里打开临时验证码图片，图片会在流程完成或取消后清理。

:::note
扫码和短信都需要人工操作。脚本、管道或 `--json` 模式收到 `interaction_required`（退出码 `7`）时，请转到交互终端或学校官方门户。密码或扫码登录后若另外触发设备验证或短信挑战，也可到官方门户完成。
:::

## 官方 ipgw-key 免密登录

在[学校 IPGW Key 服务](https://ipgw.neu.edu.cn/ipgw-key/)取得自己的网关密钥，为它建立独立的配置，凭据用途选 IPGW Key。桌面端或 WebUI 在「首页」选中配置后点「IPGW Key 登录」。在 CLI 中用 `--profile` 指定该配置，下方以 `campus-key` 为例。

```bash
ipgw-meta --profile campus-key login -m key
```

Key 和密码一样需要安全托管。无头服务器可用 `env` 或 `0600` 文件提供 Key，GUI 可使用系统凭据库。Key 可用于网关登录和 [CLI 前台保活](/guides/network-and-reconnect/#在终端里保活)，无法用于界面的自动重连和账单自动同步。要查[在线设备或账单](/guides/devices-and-billing/)，请选择自助服务支持的认证方式。查看[`ipgw-key` 规范（ADR-0029）](https://github.com/UnbalancedCat/ipgw-meta/blob/main/docs/architecture/decisions/ADR-0029-gateway-key-auth.md)。

## 一次性临时登录

在「首页」的「临时登录」区点「扫码登录」「密码登录」「IPGW Key 登录」或「短信登录」。填写目标学号或工号，按需选择「出口网卡」，再点「继续登录」。

默认只使用一次。若主动选择登录验证成功后保存为配置，桌面端会使用系统钥匙串，独立 WebUI 会使用服务端受限文件。只有本次完成登录且最终在线账号匹配时才会保存，同名配置不会被覆盖。

各方式在校园网环境的验证情况见[认证能力矩阵](https://github.com/UnbalancedCat/ipgw-meta/blob/main/docs/compatibility/auth-capabilities.md)。
