---
title: 流量与账单
description: 查询本人套餐、使用记录、月账单和缴费记录。
---

## 套餐概览

```bash
ipgw-meta account summary --profile campus --method qr
```

`account` 等同于 `account summary`。结果可包含余额与已用流量，例如余额 12.00 元、已用 3 GB。空缺表示当前数据不可用。使用密码、扫码或短信认证，扫码支持 `--qr-provider` 和 `--qr-image`。Gateway Key 无法建立自助服务会话。

## 分页查询

以下命令分别读取用量、账单和缴费记录。按需运行单条，显式指定 `--profile` 可避免使用默认账号。

```bash
ipgw-meta account usage --page 1
ipgw-meta account bills --page 2
ipgw-meta account recharges --page 1
```

| 命令 | 结果示意 | 解读 |
| --- | --- | --- |
| `usage` | 某次连接 600 秒 | 查看分次使用情况 |
| `bills` | 某月结算 10 元 | 按账期核对费用 |
| `recharges` | 某日入账 20 元 | 仅查询，无支付功能 |

`--page` 从 1 开始，默认第一页。空页时先核对页码，避免把空结果当作零费用。认证失败先确认方法，需要人工操作请回到交互终端。长期对照请看[账单与历史](/guides/web-service/#账单与历史)。
