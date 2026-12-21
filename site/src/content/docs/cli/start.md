---
title: 快速上手与状态
description: 从本机检查到第一次查询网关。
---

## 核对环境

```bash
ipgw-meta doctor
ipgw-meta status
```

第一条在本地检查配置和网卡。`status` 查询当前出口，无需输入校园密码。多网卡可以加 `--bind-ip 10.10.24.108`，使用前请换为本机可用的 IPv4。指定 `--profile campus` 可选用该配置的绑定。

```text
Network: reachable
Session: offline
```

这表示能联系网关、当前出口离线。查询成功可返回 0，即使会话离线。`unknown` 表示还不能确定状态，先[检查网络](/cli/network/)。

## 建立第一个配置

```bash
ipgw-meta profile add campus --username 20260001 --credential-provider prompt
ipgw-meta login --profile campus --method qr
ipgw-meta status --profile campus
```

把示例学号替换为自己的账号。在可信终端完成扫码，复查 `online` 和目标账号。已有同名配置时先用 [profile show](/cli/profiles/#查看与选择) 核对。退出终端不会注销，结束会话请主动[注销](/cli/login/#注销本机出口)。
