---
plan_id: IPGW-META-V1
revision: 2026-12-21
---

# CLI 参考

本文以 `v1.9.6` 为准。首次使用可先执行 `ipgw-meta status` 查询网关，或用 `ipgw-meta doctor` 做离线检查。`doctor --probe` 只增加一次匿名网关检查，不验证凭据。

| 场景 | 命令 | 使用前确认 |
|---|---|---|
| 在终端扫码登录 | `ipgw-meta login --profile campus --method qr` | 已配置学号或工号，按需指定 `--qr-provider neu` 或 `wechat` |
| 使用网关密钥 | `ipgw-meta login --profile campus --method key` | 该配置引用的是 [IPGW Key](https://ipgw.neu.edu.cn/ipgw-key/)，不能用它查询自助服务 |
| 查询套餐 | `ipgw-meta account --profile campus` | 默认使用[统一身份认证密码](https://pass.neu.edu.cn/tpass/pwd) |
| 在 SSH 中保活 | `ipgw-meta keepalive run --profile server --method password` | 已通过环境变量或受限文件配置 CAS 密码，见[无人值守手册](../runbooks/headless-auth.md) |
| 换机 | `ipgw-meta profile import profiles.json` | 默认只预览，[重新绑定凭据后再提交](../operations/config-migration.md#profile-transfer) |

命令中的 `campus` 和 `server` 是示例配置名。账号配置不自动识别凭据类型，运行前请确认所选方法。

## CLI-BINARY-001：三个入口

| 二进制 | 无参数行为 | 生命周期 |
|---|---|---|
| `ipgw-legacy` | 保留 1.x 旧版无参数登录 | 整个 1.x 支持，最早 2.0 移除 |
| `ipgw-meta` | 只读 status/help，不隐式登录或注销 | 新命令主入口 |
| `ipgw` | 按模式分发，不执行网络或凭据逻辑 | 安装级稳定入口 |

### 分发模式与帮助

分发模式优先级为 `--mode` > `IPGW_MODE` > 独立 launcher 配置（`launcher.yaml`） > 安装批次默认值。安装器保留已有选择。首次写入配置时，检测到旧安装默认使用 `legacy`，全新安装默认使用 `meta`。

从 v1.4 起，`ipgw` 分发器提供模式管理命令。查看帮助不会改写 `launcher.yaml`，也不会触发登录。

```text
ipgw mode [show] [--json]            # 查看当前生效模式、来源优先级与 launcher.yaml 路径
ipgw mode set <meta|legacy> [--json] # 原子写入 launcher.yaml 持久化切换默认模式
ipgw help mode                       # 查看模式优先级和用法
ipgw mode --help                     # 也可用 ipgw mode -h
```

从 `v1.9.6` 起，`meta` 和 `legacy` 下的 `ipgw help`、`ipgw --help` 都列出分发器命令。`ipgw help mode` 与 `ipgw mode --help` 等价，两种写法共用 [`mode.help` JSON 输出](json-cli.md#分发器帮助)。在 `v1.9.5` 上请用 `ipgw mode --help`。如果升级后 `ipgw -V` 仍显示旧版本，先[检查 PATH](../operations/offline-install.md#从-v01x-升级后仍显示旧版本)。

## CLI-TREE-001：现代命令树

```text
ipgw-meta
  status
  login [-m|--method password|qr|sms|key] [--qr-provider neu|wechat] [--qr-image] [-s|--switch]
  logout [-a|--all] [-y|--yes]
  session
    list [-m|--method password|qr|sms] [--qr-provider neu|wechat] [--qr-image]
    kick [<id>...] [-a|--all] [-y|--yes] [-m|--method password|qr|sms] [--qr-provider neu|wechat] [--qr-image]
  account
    [summary] [-m|--method password|qr|sms] [--qr-provider neu|wechat] [--qr-image]
    usage [--page N] [-m|--method password|qr|sms] [--qr-provider neu|wechat] [--qr-image]
    bills [--page N] [-m|--method password|qr|sms] [--qr-provider neu|wechat] [--qr-image]
    recharges [--page N] [-m|--method password|qr|sms] [--qr-provider neu|wechat] [--qr-image]
  network
    list
    scan [--scope all|bound]
  profile
    list
    show [NAME]
    add NAME ...
    edit NAME [--username USER] [--network-bind-ip IPv4|--clear-bind-ip] [--switch refuse|logout-current] [--qr-provider neu|wechat|--clear-qr-provider] [--credential-provider PROVIDER] [--credential-ref REF] [--rotate-credential] [--default]
    default NAME
    remove NAME
    migrate [-y|--yes] [--credential PROFILE=PROVIDER]
    export FILE (--profile NAME | --all)
    import FILE [--skip-existing] [--credential NAME=PROVIDER]... [-y|--yes]
  keepalive
    run -m|--method key|password [--interval SECONDS]
    systemd -m|--method key|password [--interval SECONDS]
  doctor [--probe]
  logo [-s|--style pixel|shade|ascii|all]
  update [--check] [-y|--yes]
  help [command]
```

所有顶层与子命令均支持 `-h` / `--help`（不触碰网络与凭据）；`profile default NAME` 于 v1.4 引入，用于原子切换已保存的默认账号（不触碰凭据存储）；`update` 于 v1.5 引入（`ipgw-meta update` 与 `ipgw-legacy update` 共用同一安全实现，详见 [`ADR-0030`](../architecture/decisions/ADR-0030-self-update-trust-and-atomic-apply.md)）。`ipgw-meta` 继续严格禁止 `-p` / `--password` 命令行密码参数。

`session` 与 `account`（`account` 无子命令等同 `account summary`）于 v1.1 引入；`account usage`、`account bills` 与 `account recharges`（只读缴费记录，不含在线支付）于 v1.2 引入，支持 `--page N`（默认 `1`）。`session kick` 要求显式提供纯数字 `<id>...` 或 `--all`（不可混用）；`--all` 在非 TTY 或 `--json` 模式下强制要求 `--yes`，在 TTY 未提供 `--yes` 时于 stderr 提示确认（拒绝返回退出码 `130`）；批量踢下线逐项执行并完整输出每项成败，存在任一失败时返回首个失败对应的非零退出码。

`ipgw-legacy` 在 1.x 同步支持 `kick [-u USER] [-p PASS] [<id>...] [-a|--all] [--yes]` 与 `info [-u USER] [-p PASS] [-a|--all] [-i|--package] [-d|--device] [-l|--log N] [-b|--bill N] [-r|--recharge N]`：无参数 `info` 保持本地只读 `status`，`info -a` 回归原版 `neucn/ipgw` 语义（在单次自助服务会话中查询账户套餐、在线设备与第 1 页明细/账单/缴费记录；多网卡扫描请使用 `ipgw-meta network scan`）。

`network list` 只枚举本地 UP、非 loopback IPv4；`network scan` 才对候选地址组合调用 status。单网卡超时仅记入该项错误，不中断整次扫描；父上下文取消时立即中止。

`logout` 默认注销当前解析目标。`logout --all` 按本机可用 IPv4 去重并逐项注销，账号名下其他设备由 `session kick --all` 管理。`--all` 与全局 `--bind-ip` 互斥，非 TTY 或 JSON 模式必须提供 `--yes`。人类 TTY 未传 `--yes` 时在 stderr 请求确认，拒绝返回退出码 `130`。

网卡枚举失败或没有可用 IPv4 时，在任何注销请求前直接报错，且不回退到默认路由。开始批量注销后，单项失败会被记录并继续处理其余网卡，退出码取首个单项失败。取消会立即中止，并保留已完成项的结果。

`ipgw update` 对受管 CLI 安装使用同一发布批次中经过 SHA-256 校验的离线安装器，保留原安装根和命令入口目录。独立解压的安装会在当前目录更新三个入口。`update --check` 只检查发布版本。遇到旧版 Windows 入口冲突，或无法唯一确认旧自定义安装时，使用相同目录参数运行官方安装器。`-y` / `--yes` 只跳过确认，不会获取额外权限。

确认有可用更新后，`ipgw update` 在下载前检查安装目录和命令入口目录的写入权限，独立解压的安装检查程序所在目录。权限不足时报告具体目录并以退出码 `2` 结束，原版本和三个入口保持不变。受管安装会同时列出安装目录和命令入口目录，两处的属主可能不同，请由相应用户或管理员核对后按原路径更新。程序不会自动提权、修改目录权限或另装一份。

下载后仍由安装器再次检查。安装阶段失败或取消时，若无法确认原版本已完整恢复，会提示核对当前版本、三个入口和恢复文件，此时原版本可能已经改变。本机安装失败返回 `1`，发布文件校验失败返回 `6`，只有下载失败返回可重试的 `3`。JSON 字段见 [`update` 失败原因](json-cli.md#update-失败原因)。

安装恢复步骤见 [安装迁移与恢复](../operations/offline-install.md#旧版-windows-安装迁移与恢复)。

`doctor [--probe]` 离线检查版本、配置、凭据引用类型与语法、受限文件权限、本机 IPv4 和绑定。它不读取环境变量凭据值、文件内容或钥匙串，也不验证登录能力。显式 `--probe` 复用一次匿名只读网关状态请求，定位 DNS、TCP、TLS、HTTP 或网关解析失败。会话离线也可以通过检查。退出码取第一个失败项（配置 `2`、网络 `3`、协议 `6`），只有警告返回 `0`。参见[网络排障 FAQ](../runbooks/tun-troubleshooting.md)。

`network scan --scope all|bound` 默认 all，保持枚举全部地址后逐项 status 的行为。bound 要求命令中显式有效的 `--bind-ip IPv4`，不能从 profile 补齐；枚举必须恰有一个匹配项，随后仅探测该项。缺失、无匹配、重复匹配、非法 scope 在请求前返回现有 invalid_argument，取消沿用取消分类；不回退到 all。全局 --bind-ip 本身不缩小扫描范围。产品 JSON 仍使用现有 results 数组。

现代入口接受以下全局参数：

| 参数 | 含义 |
|---|---|
| `--json` / `--output json` | 启用单 envelope JSON 输出 |
| `--output human` | 显式使用人类输出 |
| `--profile NAME` | 选择 named profile；省略时使用默认 profile |
| `--bind-ip IPv4` | 为本次请求覆盖出站 IPv4 |
| `--config PATH` | 覆盖 profile 配置路径；相关 marker、journal、protocol cache 与 migration backup 以该文件父目录为 BaseDir |
| `-V` / `--version` | 三个入口输出同一构建版本并退出；人类输出固定为 `IPGW-Meta VERSION`，JSON 沿用单 envelope 契约；不得读取 profile、凭据或网络 |
| `-h` / `--help` | 显示分组帮助信息（支持顶层及各子命令后接 `-h`/`--help`） |

## CLI-AUTH-001：登录与账号切换

- 默认 method 是 `password`；QR、短信登录与官方 Gateway Key 必须分别显式使用 `login --method qr`、`login --method sms` 或 `login --method key`（不提供 `--key` 明文命令行参数，Key 同样通过 profile 的 `keyring`/`env`/`file`/`prompt` 托管）。
- 使用 `--method sms` 时（仅限人类 TTY），CLI 会将官方图形验证码保存至仅当前用户可读写的私有临时文件并在输入完成或取消后自动删除；手机号、图形验证码答案与 6 位短信验证码仅在内存中消费，绝不落盘或写入日志。非 TTY 或 `--json` 模式直接返回 `interaction_required`（退出码 `7`）。
- 使用 `--method qr` 时，扫码渠道按命令行 `--qr-provider neu|wechat`、profile 的 `qr_provider`、默认 `neu` 的顺序解析。`neu` 对应智慧东大 App，`wechat` 对应企业微信或微信。`--qr-image` 额外导出仅当前用户可访问的临时 PNG，登录结束、失败或取消后自动删除。
- `ExpectedUsername` 必须来自显式参数或选定 profile，不得从在线状态反推目标账号。
- 同账号已在线返回成功 `already_online`，且不读取凭据。
- 异账号在线时，`login --switch` 或 profile 的 `logout-current` 策略允许先注销。否则采用默认 `refuse` 策略并返回退出码 `5`。只有注销及离线复核成功后才继续登录。
- 换号失败后原会话可能已经断开，请先在同一出口用 `ipgw-meta status` 核对。明确认证拒绝返回 `4`，只有明确的 CAS 凭据拒绝才附 `CAS-CREDENTIALS-001`。响应无法识别返回 `6`，可通过已有 [JSON 字段](json-cli.md) `error.details.protocol_part` 区分注销、CAS、激活或状态解析失败。离线状态和退出码 `6` 均不能证明密码错误。
- meta 不提供推荐的命令行密码参数。`ipgw-legacy -p` 只为 1.x 兼容保留，并必须警告 shell history 风险。
- 非 TTY 或 JSON 模式遇到二维码、OTP 或设备验证时不呈现、不轮询，返回 `interaction_required` 和退出码 7。

## CLI-KEEPALIVE-001 前台保活（v1.9）

`ipgw-meta keepalive run --method key|password` 立即检查网关，仅在离线时登录。`-m` 是 `--method` 的短参数。必须选对凭据类型，限 `env` 和受限 `file`，不会尝试交互或回退。省略 `--profile` 时使用启动时的默认项，出口优先级为 `--bind-ip`、Profile 绑定、默认路由。每轮检查固定的账号、凭据引用和有效绑定，配置删除或目标改变退出 `2`。同一引用下的文件可安全轮换，进程环境变量更新需要重启。

每轮最长 25 秒，完成后等待 `--interval` 指定的整数秒（15–3600，默认 60）。可重试网络故障按默认 60、120、240、300 秒退避，之后保持上限，恢复即重置。自定义间隔下上限取 300 秒与间隔的较大值。其他错误停试。同一用户下其他进程占用出口返回 `2`，网关已有异账号返回 `5`。保活始终拒绝换号，忽略 `logout-current`。Ctrl-C 或 SIGTERM 取消在途操作并退出 `130`，不注销。

状态变化与退避间隔变化时向 stderr 输出脱敏提示，`--json` 仅在结束时输出一次结果。Linux `keepalive systemd` 接受相同参数，仅生成用户服务模板，其他系统返回 `unsupported`（2）。见[无头部署手册](../runbooks/headless-auth.md)。

## CLI-STREAM-001：输出通道

人类模式为默认。业务结果写 stdout，提示、二维码、警告和脱敏诊断写 stderr。v1.4 起人类模式使用开放表格与按 Unicode East Asian Width 对齐的键值输出。人类输出的配色要求 stdin 和 stderr 均连接实际终端、`TERM` 非 `dumb` 且 `NO_COLOR` 为空或未设置。JSON 模式下，stdout 恰好包含一个以换行结尾的 JSON envelope，无 ANSI 控制码。stderr 只输出脱敏诊断。取消、参数解析错误和启动期失败也遵循同一规则。

### 彩虹横幅与 `logo`

配色启用且 stdout 也连接终端时，顶层 `ipgw-meta` 帮助、`doctor` 报告和 `update` 结果会在正文前自动显示随机样式的彩虹横幅。宽度依次取正整数 `COLUMNS`、stdout 的终端宽度、100 列。每种样式按宽度选择图标与字标并排、仅字标与版本行，或单行版本标题。

`ipgw-meta logo [-s|--style pixel|shade|ascii|all]` 单独显示横幅。省略样式时随机选择 `pixel`、`shade` 或 `ascii`，`all` 依次显示三种样式。显式调用 `logo` 时按人类模式的配色条件渲染，配色禁用时 stdout 只输出一行纯文本 `IPGW-Meta VERSION`。JSON 模式返回所选样式与可用样式列表。[`logo` JSON 字段](json-cli.md#json-error-001错误对象)

## CLI-EXIT-001：稳定退出码

| 退出码 | 错误 code / 语义 |
|---:|---|
| 0 | 成功，包括 offline status、already_online、already_offline |
| 1 | `internal` 或未分类错误 |
| 2 | usage、`config`、`invalid_argument`、`unsupported` |
| 3 | `network`、deadline |
| 4 | `authentication` |
| 5 | `session_conflict` |
| 6 | `protocol_changed` |
| 7 | `interaction_required` |
| 130 | 用户取消、Ctrl-C、`context.Canceled` |

命令实现必须返回错误到统一入口映射退出码；禁止打印错误后返回 `nil`。

## CLI-PROFILE-001：Profile

v1.9 的 `profile export FILE` 必须指定 `--profile NAME` 或 `--all`。`profile import FILE` 默认预览，显式 `--yes` 才提交。使用 `--skip-existing` 跳过同名项，重复传入 `--credential NAME=env:VAR`、`NAME=file:ABS` 或 `NAME=prompt` 绑定新增项。导入导出选项可放在唯一文件的前后或两侧。用 `--` 结束选项时，其后只能有一个文件名。重复或冲突的范围、空值、缺值及重复的同名凭据映射都会被拒绝。即使所有同名项均跳过，提交也会持锁复核源文件、目标配置和挂起的迁移。完整流程见[跨机导入导出](../operations/config-migration.md#profile-transfer)。

profile 是应用层概念，保存 username、可选 bind IP、switch policy、可选默认扫码渠道 `qr_provider`（`neu` 或 `wechat`）与 credential provider 引用，不保存密码。支持的 provider 为 `keyring`、`env`、`file` 和 `prompt`；command provider 不属于 v1。

### 新建 profile

桌面交互环境默认选择 keyring。省略 `--credential-provider` 时，CLI 生成不可预测的全新引用，在人类 TTY 中隐藏输入密码，确认 keyring 写入并回读成功后才提交 profile；该路径在非 TTY 或 JSON 模式下失败，不从 keyring 自动降级：

```shell
ipgw-meta profile add campus --username YOUR_USERNAME --default
```

其他 provider 只保存引用或读取策略，不在 profile 命令中接收密码：

```shell
ipgw-meta profile add campus-env \
  --username YOUR_USERNAME \
  --credential-provider env \
  --credential-ref IPGW_PASSWORD

ipgw-meta profile add campus-file \
  --username YOUR_USERNAME \
  --credential-provider file \
  --credential-ref /absolute/private/path/ipgw.password

ipgw-meta profile add campus-prompt \
  --username YOUR_USERNAME \
  --credential-provider prompt
```

可选的 `--network-bind-ip IPv4` 写入 profile 级绑定，`--switch refuse|logout-current` 写入默认切换策略（未指定时采用 `refuse`），`--qr-provider neu|wechat` 写入 profile 默认扫码渠道。`--default` 将新 profile 设为默认；若此前没有默认 profile，第一个新 profile 自动成为默认。

file provider 的路径应使用绝对路径。迁移命令强制绝对路径；普通 profile 虽可把相对引用解释为 BaseDir 下路径，也不建议依赖这一行为。Unix credential 文件不得授予 group/other 或 execute 权限；Windows 必须通过当前用户 ACL 检查。profile YAML 只记录引用。

`profile list` 与 `profile show [NAME]` 分别用于枚举和查看。`profile remove NAME` 只删除配置项，keyring 项、环境变量和凭据文件仍由相应 provider 管理。

### 编辑 profile

`profile edit NAME` 要求至少传入一个修改参数。编辑 username、绑定 IP、切换策略或默认扫码渠道时保留原凭据引用。`--clear-bind-ip` 与 `--clear-qr-provider` 可分别清空对应字段，不可与对应设置参数同时使用。`--default` 同时把该 profile 设为默认。`--switch refuse|logout-current` 只写入后续登录使用的切换策略。

- 切换到 `env` 或 `file` 时必须提供 `--credential-ref`，分别填写环境变量名或凭据文件路径。切换到 `prompt` 时省略引用，原引用会被清空。这些修改只写配置。
- `--rotate-credential` 只适用于编辑后使用 `keyring` 的 profile。轮换、切换至 `keyring` 或更换 keyring 引用均要求在人类 TTY 隐藏输入新凭据。默认生成新引用，也可显式提供未使用的 `--credential-ref`。新项写入并回读验证后才原子提交配置。若原凭据存于 keyring，提交成功后仅在本配置文件内确认没有其他引用时尝试清理旧项。切换出 keyring 时旧项仍由用户管理。

### 迁移旧配置

交互迁移先输出脱敏 preview，逐 profile 解决冲突和 credential provider，再请求最终确认：

```shell
ipgw-meta profile migrate
```

TTY 可选择 `keyring`、`env:VARIABLE`、`file:ABSOLUTE_PATH` 或 `prompt`。只有来源中存在可安全导入的旧秘密时才允许 keyring；CLI 为其创建全新不透明引用，且绝不覆盖既有 keyring 项。可重复提供 `--credential` 预先解决部分或全部 profile：

```shell
ipgw-meta profile migrate \
  --credential campus=keyring \
  --credential lab=prompt
```

非 TTY 或 JSON 模式必须使用 `--yes`，并为每个 pending profile 恰好提供一个 env 或绝对 file 映射；keyring 和 prompt 在自动化迁移中被拒绝：

```shell
ipgw-meta --json profile migrate --yes \
  --credential campus=env:IPGW_PASSWORD \
  --credential lab=file:/absolute/private/path/lab.password
```

映射值是 provider 引用，不是密码。迁移器不读取或设置 env，不创建或写入 credential file；操作者必须通过独立的秘密管理流程准备它们。缺失、重复、未知 profile、相对 file 路径、未解决冲突或配置损坏都会在副作用前失败，并在 JSON 的脱敏 `error.details.migration` 中提供不含秘密的报告。

迁移的事务、备份与幂等规则详见 [`MIG-CONFIG-001`](../operations/config-migration.md#mig-config-001目标布局)。

## 保活退出后的恢复

`keepalive run` 在认证失败时退出。欠费时通过官方渠道充值，需要重连时重新连接网卡，设备数已满时先核对账号并下线不需要的设备。统一认证明确拒绝时检查账号及凭据引用。处理后重新启动保活，生成的用户服务使用 `Restart=no`。出口被占用时，关闭其他客户端的对应规则（包括已暂停的规则）或停止任务。锁不可用时检查配置目录权限和文件系统的文件锁支持。

### v1.9.3 凭据帮助

登录和配置帮助提供[学校 IPGW Key](https://ipgw.neu.edu.cn/ipgw-key/)及[统一身份认证密码找回](https://pass.neu.edu.cn/tpass/pwd)入口，不调用浏览器。IPGW Key 仅用于网关登录，CLI 保活可显式指定 Key。更换钥匙串凭据后，配置写锁内先检查同一配置文件的其他引用。仍有引用则保留原条目。无法判断其他配置文件是否共用。删除配置只移除引用，旧受限文件由用户确认后手动清理。
