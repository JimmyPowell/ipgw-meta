# Clash / Mihomo TUN 与 Fake-IP 排障

**认证和查询都正常时，无需修改代理或 DNS 设置。** 单次超时不足以判断是代理引起的。先在实际运行客户端的机器上检查，SSH 用户看远端，WebUI 用户看服务端，Docker 用户在相同容器网络环境中检查。

## 先区分出错环节

1. 运行 `ipgw-meta doctor`，离线确认配置、活跃网卡和绑定地址是否可用。多网卡时带上与原命令相同的 `--profile` 和 `--bind-ip`。
2. 运行 `ipgw-meta doctor --probe`。它只对网关发起一次匿名 HTTPS 状态查询。`session=offline` 表示网关可达、当前未登录。这里成功并不能验证 CAS 或自助服务。
3. 按症状核对下面的目标。只检查相关域名，不需要复制登录链接或提交凭据。

| 症状 | 需要核对的目标 | 建议顺序 |
|---|---|---|
| 网关超时 | `ipgw.neu.edu.cn:443` | 确认校园网接入与出口绑定，再看解析结果、命中规则、端口和 TLS |
| 网关正常，统一认证失败 | `pass.neu.edu.cn:443` 和网关 | 检查 CAS 的解析、路由、系统时间与证书。遇到人工验证请停止自动重试 |
| 只有套餐、账单或在线设备查询失败 | `ipgw.neu.edu.cn:8800` 和 CAS | 检查非标准端口是否允许、该服务对应规则是否正确，再查看认证方式是否支持自助服务 |

`dns` 代表解析异常，`tcp` 代表连接建立失败，`tls` 代表握手或证书检查失败，`http` 代表 HTTP 交换出错，`gateway_parse` 代表网关数据无法识别。`unknown` 表示现有证据不足。不要关闭 TLS 校验。反馈问题时只提供版本、错误码、失败阶段与网络类型。

## 为什么 DIRECT 后仍可能得到 Fake-IP

- 客户端的默认传输不采用应用层 HTTP 代理。系统 TUN 仍可能接管连接。
- Fake-IP 是 DNS 返回给应用的合成地址。使用该地址也可能正常连接。客户端只在 TCP 失败且目标落入常见基准测试网段时给出疑似提示，自定义地址池可能无法识别。
- DIRECT 决定流量走哪个出口。DNS 是否返回合成地址由独立规则决定。请在代理客户端核对实际命中的规则和 DNS 模式。

## 可选的最小调整

仅在确认现有策略需要直连时，将所需条目合并到现有 `rules` 列表，放在会先匹配的广泛规则或 `MATCH` 之前。仅改涉及的主机，保留其余规则和 DNS 上游。

```yaml
rules:
  - DOMAIN,ipgw.neu.edu.cn,DIRECT
  - DOMAIN,pass.neu.edu.cn,DIRECT
```

如果核实还需要真实 DNS 结果，先检查 `dns.fake-ip-filter-mode`。以下片段只适用于 `blacklist` 模式。把两项加入已有列表，不要重复定义 `dns` 或覆盖订阅配置。

```yaml
dns:
  fake-ip-filter:
    - ipgw.neu.edu.cn
    - pass.neu.edu.cn
```

在 `whitelist` 模式中，只有匹配项才使用 Fake-IP，应调整命中范围。在 `rule` 模式中按从上至下的优先级，在更宽的匹配项之前加入 `DOMAIN,ipgw.neu.edu.cn,real-ip` 和 `DOMAIN,pass.neu.edu.cn,real-ip`。不同客户端的覆写方式可能不同，先备份自己的配置，再按 [Mihomo DNS 文档](https://wiki.metacubex.one/config/dns/) 与 [路由规则](https://wiki.metacubex.one/config/rules/) 核对。

每次只改一个因素，重新运行原来的探测或查询。应用本身不会修改代理、DNS、路由或网卡。更多场景见[无头环境手册](headless-auth.md)。
