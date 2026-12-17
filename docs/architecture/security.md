---
plan_id: IPGW-META-V1
revision: 2026-08-28-r2
---

# 安全边界

v1.9 的[前台保活](decisions/ADR-0033-foreground-keepalive.md)只接受 env/file 引用。过程诊断、锁文件与用户服务模板不嵌入凭据。网络探测只保留阶段枚举和疑似合成地址的布尔信号，不保留目标地址、原始请求、响应或错误文本。Profile 交换文件不含凭据及其引用，但含用户名，必须通过私有渠道传输。不得随日志或工单上传。

历史 P2 独立开发验证的同轮内存会话、私有交互与系统 DNS/PKI 边界（已归档于 Git 历史 `79ac51a~1`）不扩大产品信任、不读取或输出 CTL；本页秘密和 HTTPS 约束始终全部适用。

P3 静态取键使用 [ADR-0021](decisions/ADR-0021-cas-key-use-relation.md) 的有界内存分析；不执行脚本，不使用 Windows 信任诊断或 JS 运行时。来源/关系/结构不完整时在凭据读取前停止，输出不包含 AST、原始错误或公钥。

## SEC-SECRET-001：秘密定义与禁止落盘

密码、Gateway Key（`ipgw-key`）、手机号、验证码、Cookie、CAS ticket、TGT、LT、QR payload、原始认证响应和带查询参数的认证 URL 均视为秘密或敏感认证材料。它们不得进入源码、测试 fixture、配置 YAML、launcher 状态、协议缓存、JSON 输出、Observer、普通日志、诊断包或公开 evidence。

v1.7 起显式 `--qr-image`（二维码图片）与 `--method sms`（官方图形验证码）允许在仅当前用户可读写的私有临时子目录（Unix `0700`/`0600`、Windows 受保护当前用户 DACL）短暂落盘图片，仅向 `stderr` 输出路径，并在流程结束、失败、过期或取消时无条件自动删除整个临时目录；绝不持久化到配置或日志，且严禁对接任何自动识别或绕过图形验证码的程序（详见 [`ADR-0032`](decisions/ADR-0032-qr-providers-temp-image-and-sms-interaction.md)）。

Base64 不是加密。配置只保存 credential provider 引用：桌面默认 OS keyring，另支持环境变量、权限受限文件和 TTY prompt。Unix 文件 provider 强制 `0600`，Windows 限制为当前用户 ACL。

Unix 私密文件路径拒绝用户可控的父目录 symlink 和最终文件 symlink。macOS 固定系统别名例外必须同时满足 [`ADR-0010`](decisions/ADR-0010-macos-trusted-system-path-alias.md) 与 [`MIG-FILE-001`](../operations/config-migration.md#mig-file-001写入与权限)；该锚点之后的全部组件不得放宽，也不能用整路径 symlink 解析或 CI 临时目录覆盖绕过。

## SEC-HISTORY-001：历史泄露响应

已确认进入历史的测试 session 必须按以下顺序处理：

1. 尽可能通过正常注销/会话管理使其失效；
2. 删除真实 fixture，替换为合成数据；
3. 在受控备份后使用 `git-filter-repo --sensitive-data-removal --replace-text` 重写所有相关 refs；
4. 扫描全部历史，核对受影响 tag，强制更新远端并要求协作者重新克隆；
5. 按 [GitHub 官方流程](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/removing-sensitive-data-from-a-repository)处理缓存和 PR 引用。

仓库重写属于单独的高风险运维动作，不得由普通代码补丁隐式执行。

M0 与本节的未完成外部事项必须继续如实跟踪，但不再作为 Candidate、Promotion、release 或真实验收的状态门禁；精确风险接受和仍保留的独立 hard gate 见 [`ADR-0011`](decisions/ADR-0011-nonblocking-m0-governance.md)。新的可达秘密、有效凭据、secret scan finding 或泄漏测试失败仍必须立即 fail closed，本例外只适用于已经失去 ref 可达性的既知旧对象及其外部缓存处置。

2026-08-27 的隔离镜像演练、tag 映射及 `refs/codex` tree-ref 陷阱记录为 `EVID-HISTORY-DRYRUN-001`（历史归档于 Git 历史 `79ac51a~1`）；该记录不代表真实 refs 或远端已清理。

## SEC-TRANSPORT-001：秘密不经 HTTP

任何账号、密码、Cookie 或 ticket 都不得通过 HTTP 发送。系统 TLS 校验不可关闭，也不提供明文兼容开关。具体 redirect 和 endpoint 行为见 [`PROTO-REDIRECT-001`](protocol-correctness.md)。

CAS 页面要求的 RSA PKCS#1 v1.5 字段是 HTTPS 内的协议兼容封装，不是传输安全边界。只有从官方 CAS 同源 HTTPS 页面或公开登录脚本为本次认证动态发现、并满足 [`ADR-0014`](decisions/ADR-0014-cas-rsa-compatibility-envelope.md) 结构与容量约束的密钥才可使用；不得固定、缓存或 fallback 到历史公钥。现网 RSA-512 例外不扩大到 TLS、release signing、配置加密或任何其他密码学用途。

匿名 captive/`ac_id` 发现不复用认证 Cookie Jar，最多在同一网关 host 内手动跟随一次经过 [`PROTO-DISCOVERY-001`](protocol-correctness.md#proto-discovery-001发现优先) 校验的无 query redirect。该例外只允许产生不可信协议提示，不扩大到 CAS、activation、status、logout、跨 host 跳转或网卡类型 fallback。

## SEC-LOG-001：最小可观测性

结构化事件仅包含阶段、耗时、脱敏结果、错误码和无秘密的网络类别。用户名默认不记录；IP 仅在用户明确请求的业务输出中出现。错误消息不能包含完整 URL、表单、header 或响应体。自动化测试必须对 stdout、stderr、JSON 和 Observer 做 canary 泄漏断言。

## SEC-UPDATE-001：客户端内置自更新边界

v1.5 起依据 [`ADR-0030`](decisions/ADR-0030-self-update-trust-and-atomic-apply.md) 恢复内置自更新（`ipgw-meta update` / `ipgw-legacy update`）：必须仅经系统 PKI HTTPS 访问固定官方 GitHub 域名，校验外层与内部 `SHA256SUMS` 与 `bundle-manifest.json`，在私有临时目录执行有界解包并原子替换三入口，任意步骤失败自动回滚，且全程不触碰任何用户凭据或校园网配置。

## SEC-REPORT-001：安全失败语义

协议不确定、身份不匹配、人工挑战或 TLS 失败必须 fail closed，返回稳定 typed error；不得退化为密码错误、离线或成功。取消必须保留 context 错误并映射退出码 130。

## SEC-WEBUI-001：WebUI 与保活安全边界

依据 [`ADR-0031`](decisions/ADR-0031-webui-desktop-and-keepalive.md)，`ipgw-web` 默认仅监听 `127.0.0.1`；非回环监听强制要求通过 `IPGW_WEB_TOKEN` 或 `--token-file` 提供 Admin Token（禁止 CLI 明文参数），缺失则 fail closed 拒绝启动。非回环明文 HTTP 通道禁止通过网页提交明文密码；QR payload 仅经瞬态 SSE 推送，绝不进入状态接口、历史记录或日志；保活仅以网关 `Status()` 为判据，遇到异账号冲突（默认）或认证/人工挑战错误立即暂停停试。
