---
title: 常见问题
description: 排查 Clash 或 Mihomo TUN 超时、宿舍路由器断网，以及离线安装、凭据存放和客户端更新问题。
---

## 在线体验

### 官网演示会连接校园网吗？

不会。首页的[在线体验](/#demo)只使用虚构数据，请勿输入个人信息。在「桌面」左侧可以打开「套餐与账单」「在线设备」和「自动重连」。

「桌面」「命令行」和「移动 WebUI」共用同一份演示数据。宽屏下三个窗口并排显示。中等宽度下，高度足够时分两行展示，空间有限时可用工具栏切换。手机上默认展示移动 WebUI，即通过手机浏览器访问的界面，无需安装 App。

点「快控面板」，选「注销」，再到「命令行」运行 `ipgw-meta status`，就能看到演示账号的离线状态。「全屏体验」可放大演示，「重置演示」可恢复预设数据。

在手机上打开「移动 WebUI」并点「全屏体验」，模拟手机边框会自动隐藏。浏览器支持时，还可以点「沉浸全屏」收起演示工具栏，点右上角的缩小按钮即可返回。若浏览器拒绝全屏，仍可在无边框视图中操作。

### 如何在演示窗口和网页之间切换滚动？

鼠标移进窗口即可滚动其中的内容，滚到头也会停在窗口内。把鼠标移到窗口外即可继续滚动网页。触屏直接划过时滚动网页，轻点窗口后可在里面滑动，再点「退出交互」或窗口外部即可返回网页。

全屏时可直接操作。点右上角的关闭按钮或底栏的「退出全屏」即可返回。

### 在线终端可以运行哪些命令？

在「命令行」输入 `help` 查看支持的命令。试试 `ipgw-meta profile list` 查看示例配置，或用 `ipgw-meta account bills` 查看模拟账单。按 ↑ 可调回上一条命令。输入 `ipgw-meta logo --style all` 可以查看三种彩色标志。

这里的命令只操作演示数据。需要访问本机文件、保存凭据或连接真实校园网时，请[安装命令行客户端](/getting-started/cli/)。

## 网络与登录

### 开启 Clash 或 Mihomo 代理后登录超时怎么办？

先在实际运行客户端的机器上排查。使用 WebUI 时查看服务所在的 NAS 或服务器。正常使用时无需调整代理或 DNS。

1. 确认已接入校园网。运行 `ipgw-meta doctor` 离线检查配置、网卡和绑定地址，多网卡时沿用出错时的账号与出口。
2. 运行 `ipgw-meta doctor --probe`，通过一次匿名网关请求定位问题。`session=offline` 表示网关可达、当前未登录。这次检查不会验证统一身份认证（CAS）或账单服务。
3. 仅网关失败时查 `ipgw.neu.edu.cn:443`，仅统一认证失败时查 `pass.neu.edu.cn:443`，只有账单或设备查询失败时还要查 `ipgw.neu.edu.cn:8800`。若出现证书错误，先核对系统时间和证书，保留 TLS 校验。

TUN 路由和 Fake-IP 解析分别生效。确认需要调整时，只改受影响的域名，每次只改一项并复查。不同 DNS 模式的配置见 [TUN 排障手册](/guides/proxy/)。

### 宿舍路由器或多设备环境下如何避免误踢或断网？

NAT 模式下，校园网看到的是宿舍路由器外网口的会话。路由器下的电脑和手机可能共享这条会话，注销或踢掉它都会影响这些设备。

- 先用「刷新状态」或 `ipgw-meta status` 确认当前在线账号。管理设备时先查看[在线设备列表](/guides/devices-and-billing/)，按会话 ID 单独下线。
- 保留「检测到其他账号在线时自动注销并切换」的默认关闭设置。确实要切换账号或全踢时，先确认同一会话上的设备可以断网。
- 「首页 → 全部注销」操作本机各 IPv4 出口。「在线设备 → 全部下线」操作所选账号的所有在线会话。两者都可能中断当前连接或 SSH 会话。

### 换号失败后为什么原账号也离线了？

换号需要先注销原账号，再登录目标账号。新登录失败时原连接可能已经断开。请在同一出口运行 `ipgw-meta status`，先核实当前状态，再决定是否恢复原账号。

CLI 退出码 `4` 表示认证失败，`6` 表示协议响应无法识别。只凭离线状态或退出码 `6` 无法断定密码错误。需要人工验证时请停止自动重试，按学校门户提示处理。

### 为什么不能用「能否访问公网」判断登录成功？

公网可能经另一张网卡可达，也可能是路由器上已有的账号在放行。一次新登录必须先得到**网关明确的业务成功响应**，再确认**最终状态在线**，并核对**最终用户名与目标账号精确匹配**。三项都满足时，客户端才会报告成功。如果目标账号已经在线，客户端会直接返回 `already_online`，不会读取凭据。可在「首页」或用 `ipgw-meta status` 核对账号。查看[登录成功判据（PROTO-LOGIN-001）](/guides/security/#登录成功的判断)。

## 自动重连与账单

### IPGW Key 登录后为什么还要密码？

IPGW Key 可用于网关登录和 [CLI 前台保活](/guides/network-and-reconnect/#在终端里保活)。桌面端或 WebUI 的自动重连、账单自动同步各自需要 CAS 密码授权。只查套餐总览或在线设备时可尝试「扫码查询」。手动查询历史或下线设备请使用 CAS 密码。

### 规则为什么显示已暂停？

先查看「自动重连」中的暂停原因。欠费、设备数已满、需要重新授权或同一出口被其他任务占用，处理方式各不相同。先解除原因，再按提示[恢复规则](/guides/network-and-reconnect/#规则暂停后怎么恢复)。只想查询状态时用「首页 → 刷新状态」，点「检查并重连」可能会执行登录。

### 为什么升级后流量数字变大了？

`ui-v0.2.0-beta` 改用十进制 GB，1 GB 等于 1,000,000,000 字节，原始字节数不变。要核对某天的用量，在「套餐与账单 → 上网明细」选择对应年份和「官方统计」。灰色格子也可能代表尚未拉取的数据。详见[流量与账单](/guides/devices-and-billing/)。

### 换机后能看到原来的账单吗？

账号配置导出不含账单和自动同步授权。需要带走历史时，在原机「设置与安全 → 账单与历史 → 管理数据」按账号导出 ZIP，到目标机预览后再导入。历史文件未加密，实例管理员可读取。请妥善保管文件，并在目标机[核对保存范围和同步授权](/guides/devices-and-billing/#保存和自动同步)。

## 安装与更新

### 无法访问 GitHub 时如何离线安装？

**桌面端或独立 WebUI** 可在联网设备上打开首页的[下载与安装](/#install)，选择目标平台，下载安装包和同版本的 `SHA256SUMS`。提前准备好系统依赖，转到目标设备后核对校验值。首页的在线安装命令需要目标设备联网。

校验通过后，`.zip` 或 `.tar.gz` 包可解压运行，Debian / Ubuntu 的桌面端 `.deb` 包请用系统包管理器安装。遇到校验失败或安全警告时先停止，保留系统防护，复核来源。[桌面端与 WebUI 安装说明](/guides/verify/#gui-与-webui)

**命令行客户端** 离线安装需要同版本的安装脚本、归档和校验清单。

1. 在一台能访问 GitHub 的设备上，从首页[下载与安装](/#install)选择「命令行 CLI」，下载目标系统和架构对应的归档、安装器（Windows 的 `install.ps1`，Linux 或 macOS 的 `install.sh`）及 `SHA256SUMS`。以下以 [v1.9.6](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/v1.9.6) 为例，版本参数应与下载的文件一致。
2. 把文件转到目标设备的私有本地目录。核对脚本的 SHA-256，再在安装器所在目录运行对应命令。把示例路径换成归档的本地绝对路径，把校验值换成 `SHA256SUMS` 中对应归档的 64 位十六进制值。

   **Windows PowerShell**

   ```powershell
   .\install.ps1 -BundlePath 'C:\Downloads\ipgw-meta-windows-amd64.zip' -BundleSha256 '<归档的 SHA-256>' -Version v1.9.6
   ```

   **Linux 示例，macOS 使用对应的 darwin 归档**

   ```bash
   bash ./install.sh --bundle '/home/user/downloads/ipgw-meta-linux-amd64.tar.gz' \
     --bundle-sha256 '<归档的 SHA-256>' --version v1.9.6 \
     --install-root "$HOME/.local/share/ipgw-meta" --bin-dir "$HOME/.local/bin"
   ```

3. 安装器会在本机校验归档并安装。Linux 和 macOS 用户请确认 `~/.local/bin` 已加入 `PATH`。重新打开终端，运行 `ipgw-meta --version` 核对结果。[CLI 离线安装规范](/guides/verify/#cli-离线安装)

### 升级后为什么 `ipgw -V` 仍显示旧版本？

安装脚本提示 `PATH shadowing detected` 时，新的程序已经装好，但终端仍可能优先找到旧入口。脚本会列出实际入口和预期入口，保留原来的程序和配置。

重新打开终端，对比 `ipgw -V` 和 `ipgw-meta -V`。如果只有前者仍是旧版，Windows 用 `Get-Command ipgw -All`，Linux 或 macOS 用 `command -v ipgw` 检查实际运行的程序。按[升级后仍显示旧版本](/getting-started/cli/#升级后仍显示旧版本)调整 `PATH`，保留旧配置。`ipgw mode set` 只能选择启动模式，无法改变终端查找程序的顺序。

### 更新下载到 100% 后为什么提示 `network request failed`？

如果 CLI 安装在 `/usr/local` 等系统目录，常见原因是当前用户没有写入权限。`v1.9.6` 及更早版本会把它显示为网络失败，`-y` 也只跳过确认。用 `ls -ld /usr/local/lib/ipgw-meta /usr/local/bin` 查看目录属主，再由管理员运行 `sudo /usr/local/bin/ipgw-meta update`，原路径保持不变。自定义安装请换成实际目录。见[系统级安装的更新](/cli/update/#系统级安装)。

### ipgw、ipgw-meta、ipgw-legacy 三个命令怎么选？

日常操作和新脚本优先用 `ipgw-meta`，直接运行会进行只读状态查询或显示帮助。要延续旧版 `info`、`kick` 等用法可选 `ipgw-legacy`，它在无参数时会尝试登录。想用短命令时用 `ipgw`，运行 `ipgw mode` 可确认它指向哪个入口，`ipgw help mode` 或 `ipgw mode --help` 可查看模式优先级。查看[三个 CLI 入口](/getting-started/cli/#选哪个命令)。

### CLI 与桌面端、WebUI 怎么分别更新？

| 安装方式 | 版本线 | 如何更新 |
| --- | --- | --- |
| 命令行客户端 | `v1.x` | 用 `ipgw-meta update --check` 检查，用 `ipgw-meta update` 校验并安装更新。 |
| 桌面客户端、独立运行的 WebUI | `ui-v*` | 在「设置与安全」检查更新，手机端从「系统 → 关于」进入。支持原地更新且有新版本时可点「立即更新并重启」，其他安装方式请按原渠道升级。 |
| Docker WebUI | `ui-v*` 对应的镜像标签 | 在 Compose 目录拉取新镜像并重建容器，见 [Docker 镜像升级步骤](/getting-started/web-docker/#更新-docker-镜像)。 |

桌面端与 WebUI 只检查自身版本线。设置页同时显示界面版本和内置协议内核版本，例如 `ui-v0.2.3-beta` 对应内核 `v1.9.6`。应用内更新会一起替换当前程序及其内核。查看[更新概览](/changelog/)和 [CLI 自更新规范（ADR-0030）](https://github.com/UnbalancedCat/ipgw-meta/blob/main/docs/architecture/decisions/ADR-0030-self-update-trust-and-atomic-apply.md)。

仍在使用 `ui-v0.2.1-beta` 时，点击「IPGW-Meta 官网」会自动跳转到 [ipgw-meta.unbalancedcat.cn](https://ipgw-meta.unbalancedcat.cn/)。从 `ui-v0.2.2-beta` 起，客户端直接打开新地址。

## 凭据安全

### 密码和 ipgw-key 存在哪里？安全吗？

桌面端可交给系统凭据库保管，例如 macOS 钥匙串（Keychain）或 Windows 凭据管理器（Credential Manager）。NAS 和服务器可选 `file` 文件托管（Unix 用 `0600`，Windows 限制文件 ACL）或 `env` 环境变量托管。受限文件的内容未加密。独立 WebUI 新增配置默认「每次输入」，CLI 单次交互可选 `prompt`。

`config.yaml` 只记录引用，如钥匙串条目标识、文件路径或环境变量名。客户端通过校验证书的 HTTPS 与学校认证服务通信。从其他设备打开 WebUI 时请使用 HTTPS，并把密码、Key 和管理员令牌留在所选的存储位置。查看[凭据与传输安全边界](/guides/security/)。
