---
title: WebUI 服务与数据
description: 配置监听、反向代理、Docker 持久化与历史记录。
---

## 启动参数

首次部署请先按 [WebUI 与 Docker](/getting-started/web-docker/)准备目录。默认仅本机访问，先核对监听位置，再决定是否开放到其他设备。

| 参数 | 环境变量 | 用途 |
| --- | --- | --- |
| `--listen` | `IPGW_WEB_LISTEN` | 默认 `127.0.0.1:19234`，非回环监听要求管理员令牌 |
| `--web-config` | `IPGW_WEB_CONFIG` | 指定服务端非秘密配置 `ipgw-web.yaml` |
| `--token-file` | `IPGW_WEB_TOKEN` | 参数读取受限文件，环境变量提供令牌本身，勿写入普通配置 |
| `--trust-proxy` | `IPGW_WEB_TRUST_PROXY` | 默认关闭，仅在受控反向代理后启用 |
| `--trusted-proxies` | `IPGW_WEB_TRUSTED_PROXIES` | 逗号分隔的可信代理地址或网段 |
| `--allowed-origins` | `IPGW_WEB_ALLOWED_ORIGINS` | 限制浏览器来源，按实际站点填写 |
| `--clickjacking-protection` | `IPGW_WEB_CLICKJACKING_PROTECTION` | 默认开启，限制嵌入其他页面 |

旧名称 `--trust-proxy-https` 与 `IPGW_WEB_TRUST_PROXY_HTTPS` 仍可识别。容器的 `IPGW_WEB_PORT` 也影响健康检查，改端口后同时检查监听和映射。

## 反向代理

1. 外部入口只提供 HTTPS，后端仅允许受信任的代理访问。不要把管理端口直接暴露到公网。
2. 让代理覆盖来源主机和协议头，启用代理支持时同时限定可信代理。列表留空会信任任意来源的转发头。
3. 限定允许来源，确认页面能登录、刷新后仍可用，状态事件可以连续到达。事件流需要关闭代理缓冲，读取超时应覆盖心跳间隔。

## 账单与历史

在「设置与安全 → 账单与历史」按账号确认保存和同步授权。临时查询、持久保存、自动同步各有不同的范围。持久数据位于服务端，容器更新前确认数据目录已挂载并备份。临时存储告警出现时，先导出需要的记录，再检查容量与写权限并重试。

导出的 ZIP 和历史文件含个人数据，保存在受限目录。换机后检查账号关联、流量统计周期和授权，再恢复定期同步。
