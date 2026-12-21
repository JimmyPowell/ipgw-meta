---
plan_id: IPGW-META-V1
revision: 2026-12-21
---

# Go SDK 参考

module：`github.com/UnbalancedCat/ipgw-meta`
根包：`ipgw`

### 只读查询示例

以下示例适用于 `v1.9.6`，公共 SDK 接口与 `v1.9.5` 一致。在[发布列表](https://github.com/UnbalancedCat/ipgw-meta/releases)确认目标版本后，在已初始化的 Go 模块中运行 `go get github.com/UnbalancedCat/ipgw-meta@v1.9.6`。示例只查询一次网关，不读取账号配置或打印身份信息。

```go
package main

import (
    "context"
    "fmt"
    "time"

    ipgw "github.com/UnbalancedCat/ipgw-meta"
)

func main() {
    client, err := ipgw.NewClient()
    if err != nil {
        fmt.Println("初始化失败", ipgw.CodeOf(err))
        return
    }
    ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    defer cancel()
    state, err := client.Status(ctx)
    if err != nil {
        fmt.Println("查询失败", ipgw.CodeOf(err))
        return
    }
    fmt.Println("网关会话状态", state.Session)
}
```

网关状态与自助服务分开查询。读取每日流量需要自助服务认证，已有 `DashboardSession` 时可复用同一会话。业务拒绝按[帮助编号](#v19-业务帮助编号)处理。

## SDK-API-001：公开 façade

```go
func NewClient(opts ...Option) (*Client, error)

func WithBindIP(netip.Addr) Option
func WithRoundTripper(http.RoundTripper) Option
func WithObserver(Observer) Option
func WithProtocolStateStore(ProtocolStateStore) Option

func (c *Client) Status(context.Context) (Status, error)
func (c *Client) Login(context.Context, LoginRequest) (LoginResult, error)
func (c *Client) Logout(context.Context) (LogoutResult, error)
func (c *Client) ListInterfaces(context.Context) ([]Interface, error)

func (c *Client) OpenDashboard(context.Context, DashboardAuthRequest) (*DashboardSession, error)
func (c *Client) ListSessions(context.Context, DashboardAuthRequest) ([]OnlineSession, error)
func (c *Client) AccountSummary(context.Context, DashboardAuthRequest) (AccountSummary, error)
func (c *Client) KickSessions(context.Context, KickSessionsRequest) (SessionKickResult, error)
func (c *Client) ListDailyTraffic(context.Context, DashboardAuthRequest) ([]DailyTraffic, error)
func (c *Client) ListUsageHistory(context.Context, DashboardAuthRequest, PageRequest) ([]UsageRecord, error)
func (c *Client) ListBills(context.Context, DashboardAuthRequest, PageRequest) ([]BillRecord, error)
func (c *Client) ListRecharges(context.Context, DashboardAuthRequest, PageRequest) ([]RechargeRecord, error)

func (s *DashboardSession) ListSessions(context.Context) ([]OnlineSession, error)
func (s *DashboardSession) AccountSummary(context.Context) (AccountSummary, error)
func (s *DashboardSession) KickSessions(context.Context, []string) (SessionKickResult, error)
func (s *DashboardSession) KickAllSessions(context.Context) (SessionKickResult, error)
func (s *DashboardSession) ListDailyTraffic(context.Context) ([]DailyTraffic, error)
func (s *DashboardSession) ListUsageHistory(context.Context, PageRequest) ([]UsageRecord, error)
func (s *DashboardSession) ListBills(context.Context, PageRequest) ([]BillRecord, error)
func (s *DashboardSession) ListRecharges(context.Context, PageRequest) ([]RechargeRecord, error)
func (s *DashboardSession) Refresh(context.Context) error
func (s *DashboardSession) Close() error
```

`client.ListDailyTraffic(ctx, auth)` 或已打开的 `session.ListDailyTraffic(ctx)` 返回 `[]ipgw.DailyTraffic`。每项含校园自然日 `Date`（`YYYY-MM-DD`，UTC+8）与 `TrafficBytes`（`int64`）。一次只读请求取得自助服务 `/statistic/index` 当前提供的日期，无分页或补齐。明确的零保留，缺日不推算。格式变化使用 `protocol_changed` 和已有的 `dashboard_log` 分类。自助服务限流时，`Retry-After` 支持秒数与 HTTP 日期，上限为 24 小时。已有会话可接着查询 `ListUsageHistory` 等明细，无需再次认证。

2026-12-15 对照同一范围的官方月统计，14 个日值之和乘 1000 与月字节数完全一致。按天数值以十进制 kB 解析，使用十进制定点换算，避免浮点误差。只读取静态 JSON，不执行页面脚本。重复日期、负数、非整字节或格式不匹配时返回 `protocol_changed`。客户端不额外查询月统计。

`NewClient` 不访问网络。SDK 不读取 profile 或配置文件、不选择 keyring、不渲染 CLI，也不持有全局状态。调用者提供的 RoundTripper 不得被修改；认证 Cookie Jar 和 redirect policy 按操作隔离。

`OpenDashboard` 建立进程内短生命周期的自助服务内存会话（`DashboardSession`），支持 `AuthMethodPassword`（`CredentialPurposeDashboard`）、`AuthMethodTerminalQR`（`QRProviderNEU` / `QRProviderWeChat`）与 `AuthMethodSMS`（`SMSInteractionHandler`），进入自助服务主页后强制校验页面学号与 `ExpectedUsername` 精确匹配；Cookie 与 CSRF token 仅存于内存并随 `Close()` 丢弃，绝不落盘，且不暴露任何 HTML 或原始接口类型。

批量踢下线（`KickSessions` / `KickAllSessions`）按顺序逐项刷新 CSRF token 并执行，不因单项失败中断剩余项；结果始终包含完整的 `Items`（每项含 `SessionID`、`Outcome` 与脱敏 `Error`）、`Succeeded` 与 `Failed`，若存在任一失败同时返回首个失败对应的稳定 `*Error`。

## SDK-LOGIN-001：认证输入

```go
type LoginRequest struct {
    Method           AuthMethod
    QRProvider       QRProvider
    ExpectedUsername string
    Credentials      CredentialProvider
    Switch           SwitchPolicy
    Interactions     InteractionHandler
    SMSInteractions  SMSInteractionHandler
}
```

- `AuthMethodPassword`、`AuthMethodTerminalQR`、`AuthMethodSMS`（v1.7，见 [`ADR-0032`](../architecture/decisions/ADR-0032-qr-providers-temp-image-and-sms-interaction.md)）与 `AuthMethodKey`（v1.3，见 [`ADR-0029`](../architecture/decisions/ADR-0029-gateway-key-auth.md)）是 1.x 允许值。
- `AuthMethodTerminalQR` 可通过 `QRProvider` 指定 `QRProviderNEU`（智慧东大 App）或 `QRProviderWeChat`（企业微信/微信；SDK 零值保持向后兼容默认 `QRProviderWeChat`，CLI 层默认 `QRProviderNEU`）。
- `ExpectedUsername` 必填；同账号在线和账号冲突判断发生在读取 CredentialProvider 之前。
- `SwitchRefuse` 为默认；`SwitchLogoutExisting` 必须完成注销和离线验证才继续。
- password 与 key 方法要求 CredentialProvider（分别使用 `CredentialPurposeLogin` 与 `CredentialPurposeGatewayKey`）；terminal QR 要求 `InteractionHandler`；SMS 登录要求 `SMSInteractionHandler`。
- `Credential`、`QRCodePrompt`、`SMSCaptchaPrompt`、`SMSCaptchaResponse` 与 `SMSCodeResponse` 均无 JSON 契约，禁止序列化、记录或持久化。

`LoginResult.Outcome` 为 `logged_in` 或 `already_online`；`LogoutResult.Outcome` 为 `logged_out` 或 `already_offline`。两者都携带最终 `Status`。

## SDK-STATUS-001：状态模型

`Status` 包含：

- `NetworkState`：成功到达网关时为 `reachable`；真正的网络失败返回 error，不伪装为 offline；
- `SessionState`：`online`、`offline`、`unknown`；
- 可选 username 和 online IPv4；
- UTC `ObservedAt`；
- 可选 `OnlineSummary`，流量用整数 bytes、时长用整数 seconds、余额用 `Money{Currency, MinorUnits}`。

`ListInterfaces` 是纯本地方法，只返回 UP、非 loopback 的具体 IPv4，结果包含名称、index 和 `netip.Addr`，不探测网关。

## SDK-ERROR-001：错误契约

稳定 `ErrorCode`：

```text
invalid_argument  config  network  authentication
session_conflict  protocol_changed  interaction_required
unsupported       internal
```

`Error` 包含 Code、可本地化 Message、Retryable、脱敏 Details 与不参与 JSON 的 Cause。实现必须按稳定 error code／challenge kind 选择固定的脱敏 Message 模板，不得拼接上游错误、原始响应或任意详情。调用者使用 `CodeOf`/`IsCode`，不能解析或依赖 message。`errors.Is` 必须保留 `context.Canceled` 与 `context.DeadlineExceeded`；CLI 再将用户取消映射为 130。

身份不匹配时 details 可包含 expected/actual username 供直接业务调用者处理，但 CLI、日志和 evidence 必须按安全策略决定是否呈现，默认不得记录账号。

产品实现只允许向 `ErrorDetails.ProtocolPart` 写入固定脱敏枚举 `cas_login`、`cas_qr`、`gateway_status`、`gateway_activation`、`gateway_logout`、`gateway_key`、`redirect`、`dashboard_sso`、`dashboard_home`、`dashboard_kick` 与 `dashboard_log`；向 `ErrorDetails.HelpID` 仅写入固定脱敏枚举 `SRUN-ARREARAGE-001`、`SRUN-RECONNECT-001`、`SRUN-DEVICE-LIMIT-001` 与 `CAS-CREDENTIALS-001`；CLI 公共 JSON 边界必须清空未知值。在 `protocol_changed` 下，状态、注销、激活响应解析失败分别使用 `gateway_status`、`gateway_logout`、`gateway_activation`。CAS 登录页或密码提交响应无法识别时使用 `cas_login`。仅在可定位时提供阶段，不能通过此字段判断凭据是否有效。不得在 details 中加入 URL、header、body、账号、IP 或其他上游内容。

## SDK-INTERACTION-001：人工挑战

```go
type QRCodePrompt struct {
    Provider     QRProvider
    Payload      string
    ExpiresAt    time.Time
    PollInterval time.Duration
}

type InteractionHandler interface {
    PromptQRCode(context.Context, QRCodePrompt) error
}

type SMSCaptchaPrompt struct {
    Image       []byte
    ContentType string
}

type SMSCaptchaResponse struct {
    Phone       string
    CaptchaCode string
}

type SMSCodeResponse struct {
    Code string
}

type SMSInteractionHandler interface {
    PromptSMSCaptcha(context.Context, SMSCaptchaPrompt) (SMSCaptchaResponse, error)
    PromptSMSCode(context.Context) (SMSCodeResponse, error)
}
```

QR prompt 与 SMS 交互回调只在调用期间存在；SDK 管理轮询、取消、期限、多账号 `numberlist` 匹配与最终页面验证，并将图形验证码原始字节交给调用方由人工查看输入（严禁自动识别或绕过图形验证码）。`InteractionDetails` 只允许固定、脱敏元数据：`challenge_kind`、`origin_method`、`capability_status`、可选 `session_binding`、`resume_mode`、`tty_required` 与可选 `help_id`。恢复方式只用固定 `resume_mode` 枚举表达；v1 允许 `retry_in_tty`、`restart`、`official_portal`，会话绑定值使用 `cas_session`。不得提供自由文本用户动作、投递提示或从上游内容派生的字段。

## SDK-OBSERVE-001：可观测性

Observer 只接收封闭 Event：operation started/finished、protocol discovered、interaction required。Event 只含名称、操作、阶段、结果和 UTC 时间；不得加入任意 map、URL、header、body、username、IP 或认证材料。

## SDK-CACHE-001：协议状态存储

`WithProtocolStateStore` 在 v1 只是为未来保留的公开扩展缝，不会启用持久协议缓存的 Load、Save 或 fallback。v1 尚不能生成可靠的 network fingerprint；绑定 IP 不是网络身份，不能据此证明缓存来自同一网络。因此 Client 每次操作都动态发现协议，发现失败时返回 `protocol_changed`。

未来启用 `ProtocolStateStore` 前，必须先具备可靠且不含秘密的 network key。届时存储只允许保存曾通过业务成功和最终身份校验的 discovery 结果，按 network key 隔离且最长 7 天；Load/Save 接受 context，启发式诊断结果不得保存为已验证状态。协议行为以 [`PROTO-DISCOVERY-001`](../architecture/protocol-correctness.md#proto-discovery-001发现优先) 为准。

## SDK-CONCURRENCY-001：并发与边界

- Client 只读调用并发安全；同 Client 的 Login/Logout 串行。
- 所有网络方法接受 context、限制响应大小并设置分阶段超时。
- `Status` offline 是成功结果；HTTPS/TLS/解析失败是 typed error。
- SDK 的安全和成功不变量以 [`protocol-correctness.md`](../architecture/protocol-correctness.md) 为准。

## v1.9 业务帮助编号

用 `ipgw.BusinessHelpIDOf(err)` 检查含包装的 `authentication` 错误。可匹配 `HelpIDArrearage`（欠费）、`HelpIDReconnect`（重连）、`HelpIDDeviceLimit`（设备上限）、`HelpIDCASCredentials`（统一认证明确拒绝账号或凭据）。未识别、泛化认证失败和其他错误返回空字符串。不要推断密码错误或 Key 过期，也不要解析 Message。

## 流量快照

`DashboardSession.TrafficSnapshot(ctx)` 复用已校验的套餐观测并保留显示单位和小数位。`Status.TrafficSnapshot()` 仅在在线、账号明确且有读数时返回快照，网关显示精度未知。`BillingMonth(t)` 按 UTC+8 每月 1 日零点换月。

`CompareTrafficSnapshots(a, b)` 可离线比较同账号、同来源、同计费月的正序读数。负数、倒序、周期不符、来源或账号不匹配及计数下降均返回 `CodeInvalidArgument`，可用 `ipgw.CodeOf(err)` 判断。`TrafficDelta.Increase` 为观测字节差，受舍入、延迟和账号多设备使用影响。零表示未观察到变化。账号标识只用于匹配，仍属于私人数据。CLI 的独立快照命令尚未提供。

自助服务历史分页若收到 HTTP 429，返回可重试的 `network` 错误。调用者可用 `errors.As` 提取 `interface{ RetryAfter() time.Duration }` 读取建议等待时间，最长 24 小时，缺失或无效时为 1 分钟。SDK 不自动重复认证。

### v1.9.3 流量快照的单位

`TrafficSnapshot.DisplayUnit` 保留已知的显示单位，套餐原始短单位 K、M、G、T 规范为 KB、MB、GB、TB，空单位与 byte、bytes 规范为 B，二进制单位保留 KiB、MiB、GiB、TiB。大小写兼容。原始字节及显示精度不变，无单位信息的网关快照可省略该字段。
