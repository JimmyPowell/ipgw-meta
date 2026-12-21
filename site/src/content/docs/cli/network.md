---
title: 网络诊断
description: 区分配置、接口枚举、匿名探测和多出口查询。
---

## 枚举和扫描

```bash
ipgw-meta network list
ipgw-meta network scan
ipgw-meta network scan --scope bound --bind-ip 10.10.24.108
```

`list` 只列出本机已启用的非回环 IPv4，例如 WLAN 对应 `10.10.24.108`。`scan` 默认 `--scope all`，逐一查询出口状态，例如 WLAN 在线、有线离线。单个出口超时仍会继续，其错误留在该项。

只查一个地址时把示例换成实际地址并同时传 `--scope bound`、`--bind-ip`。没有匹配或匹配不唯一会在请求前停止。仅指定绑定 IP 仍可能扫描全部网卡。

## 离线检查和匿名探测

```bash
ipgw-meta doctor
ipgw-meta doctor --probe
```

前者检查配置、绑定、文件权限与凭据引用，不读取凭据值。后者多做一次网关状态查询。例如 `session=offline` 也能通过探测。只出现警告时退出码为 0，首个配置、网络、协议错误分别返回 2、3、6。接着按[代理与网关排障](/guides/proxy/)区分失败阶段。
