---
title: 多网卡与自动重连
description: 扫描有线和无线网卡，为各网卡设置独立的自动重连规则，并用脱敏日志排障。
---

电脑同时连接有线网络和 Wi-Fi 时，可以先确认哪张网卡连着校园网，再决定让哪些网卡自动重连。

## 枚举和扫描网卡

首次打开「网络网卡」会自动枚举和扫描。WebUI 显示的是运行服务那台机器的网卡。换网或连接状态变化后，可再次手动刷新。

| 操作 | 能看到什么 |
| --- | --- |
| **枚举网卡** | 列出本机已启用、拥有非回环 IPv4 的网卡和地址。 |
| **扫描全部网卡** | 从各个候选 IPv4 分别探测校园网网关，查看在线状态与在线账号。 |

![网络网卡页，有线网卡在线，Wi-Fi 网卡离线](/screenshots/network.png)

终端里可用 `list` 枚举，用 `scan` 探测。

```bash
ipgw-meta network list
ipgw-meta network scan
```

只想扫描一个地址时，同时指定 `--bind-ip` 和 `--scope bound`。下面的地址是示例，请换成枚举结果中该网卡的本机 IPv4。

```bash
ipgw-meta --bind-ip 10.10.24.18 network scan --scope bound
```

## 按网卡和账号配置自动重连

1. 在「账号配置」准备一份可读取统一身份认证（CAS）密码的配置，先手动登录，核对在线账号和出口。IPGW Key 无法用于桌面端或 WebUI 的自动重连。
2. 进入「自动重连」，点「刷新本地网卡」，再点「添加规则」。选择网卡、账号配置和探测间隔。默认间隔 60 秒，最短 15 秒。选「默认路由」时使用系统当前路由，即使账号配置中绑定过网卡也一样。
3. 核对自动换号选项，点「授权并添加」。每条规则可独立开关。有线和 Wi-Fi 可共用同一账号配置，也可分别使用不同配置。

![自动重连页，显示各出口的规则、暂停原因与恢复操作](/screenshots/reconnect.png)

<a href="/#demo" data-demo-scene="reconnect">体验自动重连</a>

:::caution
建议保留「检测到其他账号在线时自动注销并切换」的默认关闭设置。点「检查并重连」会按规则尝试登录，已授权自动换号时可能中断原有连接。在宿舍共享网络或远程管理服务器时尤其要留意。只想看状态可以用「扫描全部网卡」。
:::

## 规则暂停后怎么恢复？

- 网络超时会延后重试。网卡地址变化时，刷新网卡列表，编辑规则并更新绑定。
- 遇到欠费、设备数已满或人工验证时，先按暂停提示处理，再点「检查并重连」。授权失效时点「重新授权」。
- 出口被占用时先核对同机的桌面端、WebUI 和 CLI。部分已暂停规则仍占用出口，关掉重复规则或停止对应任务后再手动重试。升级时应先退出旧版，旧版无法参与新版的互斥检查。

## 在终端里保活

CLI `v1.9.5` 支持用 CAS 密码或 IPGW Key 在前台保活，只接受 `env` 或受限的 `file` 凭据来源。假设 `server` 是已配置 IPGW Key 的账号，运行以下命令。使用 CAS 密码时将 `key` 改成 `password`。

```bash
ipgw-meta keepalive run --profile server --method key
```

CLI 只在离线时登录，检测到其他账号在线会退出。按 Ctrl+C 停止保活会保留当前连接。Linux 上可用 `ipgw-meta keepalive systemd --profile server --method key` 生成用户服务模板，命令不会自行安装或启动服务。详见[无人值守手册](https://github.com/UnbalancedCat/ipgw-meta/blob/v1.9.5/docs/runbooks/headless-auth.md)。

## 查看和导出脱敏日志

「日志」页在内存中保留最近 500 条。按 Debug、Info、Warn 或 Error 级别、来源和关键词筛选，可以定位哪条网卡规则在超时或暂停。

需要保留更长的排障记录时，可手动开启磁盘记录。日志达到 5 MB 时轮转，最多保留 3 份轮转记录。问题复现后可以暂停记录，或点「导出」留存。反馈时提供版本、系统、错误码和脱敏日志即可。查看[日志安全规范](https://github.com/UnbalancedCat/ipgw-meta/blob/main/docs/architecture/security.md#sec-log-001最小可观测性)。

![日志页，可按级别筛选并暂停磁盘记录](/screenshots/logs.png)
