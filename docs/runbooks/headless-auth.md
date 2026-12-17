---
plan_id: IPGW-META-V1
revision: 2026-08-28-r2
---

# 无 GUI、SSH 与无人值守认证手册

本手册适用于无桌面环境、SSH、systemd、NAS、容器和其他非交互调用。SDK 永远不启动浏览器，也不要求系统存在 GUI。

## HEADLESS-001：选择认证方式

- 无人值守网关登录优先使用官方 **Gateway Key**（`ipgw-meta login --method key`，见 [ADR-0029](../architecture/decisions/ADR-0029-gateway-key-auth.md)），并通过 `env` 或权限受限文件（`0600` / 当前用户 ACL）provider 托管 Key；避免在无头服务器上保存校园统一身份认证（CAS）主密码，且不要把 Key 或密码放进命令行参数。注意：`--method key` 仅用于网关登录，不建立 `:8800` 自助服务会话。
- 需要访问 `:8800` 自助服务（`account` / `session`）或未配置 Gateway Key 时，可使用 `password` 方法并通过 `env` 或权限受限文件 provider 提供凭据；不要把密码放进命令行参数。
- 在安全的 SSH TTY 中运行 `ipgw-meta login --method qr` 可直接在终端扫码。`--qr-provider neu` 使用智慧东大 App，`--qr-provider wechat` 使用企业微信或微信。省略时使用 profile 的默认渠道，再回退到 `neu`。
- 终端无法清晰显示二维码时，可加 `--qr-image`，按 stderr 给出的路径在可信环境打开私有临时 PNG。该文件在成功、失败、过期或取消后自动删除。若无法私下查看，请改用可信本地 TTY 或官方门户，避免复制二维码内容、转发图片或录入日志。
- 官方主动短信登录使用 `ipgw-meta login --method sms`，需要人类 TTY 和能查看私有临时图形验证码图片的环境。按提示输入绑定手机号、图形验证码和收到的 6 位短信验证码。CLI 会在图形验证码输入完成或取消后删除图片，输入值仅在内存中使用。
- QR 和主动短信都要求 stdin、stderr 连接真实终端并使用人类输出。systemd、CI 和其他无交互环境应选择 Gateway Key 或托管密码。
- OS keyring 只适用于已正确解锁并可访问相应用户会话的环境；服务器默认不假定 keyring 可用。

## HEADLESS-002：非 TTY 挑战行为

当认证要求二维码、手机验证码、设备验证或其他人工操作时：

1. 不输出挑战 payload、手机号、原始页面或 URL；
2. 不启动浏览器，不隐式等待，不从 QR 回退密码；
3. stderr 给出脱敏的人类指引；JSON stdout 只给稳定 `interaction_required` envelope；
4. 立即以退出码 `7` 结束，`retryable` 默认 `false`，明确说明“需要安全 TTY 或官方门户”；不得只提示“打开浏览器”而假定设备有 GUI。

密码或扫码登录后出现的被动短信 OTP 仍为 `detected_only`，识别后返回 `interaction_required`，由用户通过官方门户处理。主动短信登录是独立的显式交互入口。脚本应按错误 code 或退出码分支，遇到 `interaction_required` 停止自动重试。

## HEADLESS-003：systemd 建议

### v1.9 前台保活与 tmux

先准备好名为 `campus` 的 Profile，配置使用受限文件或环境变量。选用与托管内容匹配的 `--method key` 或 `--method password`。保活不使用 prompt 或钥匙串。仅选择下面一种启动方式。

```sh
# 前台运行，Ctrl-C 停止且保留当前会话
ipgw-meta keepalive run --profile campus --method key

# 需要断开 SSH 后保持运行时，改用 tmux
tmux new-session -s ipgw 'ipgw-meta keepalive run --profile campus --method key'
# 按 Ctrl-B 然后按 D 分离，重新连接时执行
tmux attach-session -t ipgw
```

### Linux 用户服务

```sh
ipgw-meta keepalive systemd --profile campus --method key > ipgw-keepalive.service
systemd-analyze --user verify ./ipgw-keepalive.service
```

生成命令只打印模板。检查可执行文件和配置的绝对路径。如果凭据来自环境变量，请先为用户服务单独配置受限的 `EnvironmentFile=`，SSH 终端里的变量通常不会自动传入。使用文件凭据时检查服务用户对受限文件的权限。确认没有其他保活任务、没有同名本地单元需要保留后再安装。

```sh
mkdir -p ~/.config/systemd/user
install -m 600 ipgw-keepalive.service ~/.config/systemd/user/
systemctl --user daemon-reload
systemctl --user enable --now ipgw-keepalive.service
systemctl --user status ipgw-keepalive.service
# 不再运行时
systemctl --user disable --now ipgw-keepalive.service
```

保活进程内部退避。模板不自动重启永久错误，`SuccessExitStatus=130` 允许正常取消。退出 SSH 后用户服务是否继续运行取决于该主机的用户会话策略。升级或移动可执行文件后重新核对模板路径。

相同用户且锁目录共享时，同一显式地址互斥，不同显式地址可并行，默认路由独占。旧版 UI、不同系统用户和隔离容器无法协调，请自行确保每个出口只有一个调度器。锁被占用返回 2，先停止另一任务。异账号在线返回 5，保活不会继承 Profile 的自动换号设置。

### 单次命令的服务托管

- 使用 `EnvironmentFile=` 或权限受限 credential file，文件仅允许运行用户读取；不得把密码直接写入 unit、参数或日志。
- 使用明确 profile 和 bind IP，避免多网卡环境选择漂移。
- 对退出码 3 可做有上限、带退避的网络重试；对 4、5、6、7 必须停止并告警。
- stdout 可收集 JSON 业务结果，stderr 只收集脱敏诊断；日志系统仍需设置合理保留期与访问权限。
- 不将真实认证输出附加到 issue 或公共 evidence。

## HEADLESS-004：处理常见结果

| 结果 | 操作 |
|---|---|
| exit 0 / offline status | 命令成功；offline 本身不是错误 |
| exit 3 / `network` | 检查网络、DNS、系统时间与 TLS；不要启用 HTTP 降级 |
| exit 4 / `authentication` | 停止自动重试，核对凭据或由用户处理账号状态 |
| exit 5 / `session_conflict` | 人工确认目标账号，再用 `login --switch` 执行一次切换。`logout-current` profile 策略可为后续登录授权切换 |
| exit 6 / `protocol_changed` | 保留脱敏版本/网络信息并上报；不得猜测页面或绕过验证 |
| exit 7 / `interaction_required` | 显式 QR 或主动短信需要安全 TTY。被动 OTP 和设备验证交由官方门户处理 |
| exit 130 | 用户取消或 context 取消，不应当作认证失败重试 |

## HEADLESS-005：安全排障清单

- 先运行 `ipgw-meta doctor` 离线检查版本、配置、profile 凭据托管就绪度、本机 IPv4 和绑定，检查过程不读取明文凭据。要验证网关连通性，用 `ipgw-meta doctor --probe` 额外执行一次匿名只读 status 探测。脚本可加 `--json`，仅有警告时退出码仍为 `0`。
- 网络超时（退出码 `3`）先运行 `ipgw-meta doctor --probe`，再按网关、CAS 或自助服务的症状查看 [Clash / Mihomo TUN 与 Fake-IP 排障](tun-troubleshooting.md)。正常连接时不需要改配置。
- **自有路由器（AP / NAT 模式）**：产品不限制 Wi-Fi SSID 名称；NAT 模式下网关会话按路由器 WAN 口 IP 共享，若路由器改写 HTTP 跳转导致 `ac_id` 发现失败（退出码 `6`），可改用 `--method key`。
- 只记录程序版本、操作系统、网络类型、有无 TTY、认证方法、错误 code、challenge kind 与发生时间。提交排障信息前遵守 [安全边界（SEC-SECRET-001 / SEC-LOG-001）](../architecture/security.md#sec-secret-001秘密定义与禁止落盘)，不得记录或上报原始认证材料、Cookie、ticket、Key 或完整认证 URL。
