---
title: 命令行客户端
description: 安装命令行客户端，完成首次登录、网络诊断、前台保活和更新。
---

命令行客户端使用 `v1.x` 稳定版本线。它适合在终端或 SSH 中登录校园网、查看账号状态，也可供脚本调用。

想先试用，可以打开[首页演示](/#demo)，点「命令行」，输入 `help` 查看可用命令。依次运行 `ipgw-meta logout` 和 `ipgw-meta login`，观察桌面端和快控面板的状态变化。演示只使用虚构账号，请勿输入个人信息。命令在浏览器内解析，拼写错误可直接修改。部分参数只接受演示预设，出现 `•` 时可按 Ctrl+U 清除光标前的输入，再用 `help profile` 等命令查看示例。下方安装和配置步骤请在自己的设备上执行。

在终端下方点「保活演示」，会用备用网卡 WLAN 2 每隔 15 秒检查一次连接。点「模拟断线」后等到下轮检查，就能看到重新登录的结果。点「停止保活」或按 Ctrl+C 可结束检查，保留连接。用 `help profile` 查看配置命令，演示中的导出文件、迁移和服务模板只在当前页面模拟。

<a href="/#demo" data-demo-scene="cli">体验命令行</a>

## 安装

Windows、Linux、macOS 都有 x64 和 ARM64 版本。在首页[下载与安装](/#install)选择「命令行 CLI」和目标平台。复制在线安装命令到目标设备的 PowerShell 或 Bash，确认来源后执行。命令会下载并运行所示版本的脚本，脚本按本机架构下载并校验归档。

如需先检查脚本，请下载对应平台的安装脚本和同一版本的 `SHA256SUMS`。以下以 [v1.9.5](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/v1.9.5) 为例，核对脚本后在下载目录运行，版本参数要与脚本一致。目标设备无法联网时，请同时下载归档并按[离线安装步骤](/faq/#无法访问-github-时如何离线安装)操作。

### Windows PowerShell

运行 `Get-FileHash -Algorithm SHA256 .\install.ps1` 核对脚本。默认安装到当前用户目录。

```powershell
.\install.ps1 -Version v1.9.5
```

### Linux 与 macOS

Linux 用 `sha256sum install.sh`，macOS 用 `shasum -a 256 install.sh` 核对脚本。以下命令安装到当前用户目录，请确认 `~/.local/bin` 已加入 `PATH`。

```bash
bash ./install.sh --version v1.9.5 \
  --install-root "$HOME/.local/share/ipgw-meta" --bin-dir "$HOME/.local/bin"
```

安装完成后，重新打开终端，运行 `ipgw-meta --version` 确认版本。已有原版 `neucn/ipgw` 配置时，见[旧版迁移](/getting-started/migration/)。

### 升级后仍显示旧版本

从 `v0.1.x` 升级请使用上面的安装脚本，然后重新打开终端。若 `ipgw -V` 仍显示旧版本，请检查终端优先找到的程序。

- Windows 用 `Get-Command ipgw -All` 查看顺序。在用户 `Path` 中将新版 `%LOCALAPPDATA%\IPGW-Meta\bin` 移到旧版 `%USERPROFILE%\.ipgw\bin` 之前，保留 `.ipgw` 下的配置。
- Linux 和 macOS 用 `command -v ipgw` 查看路径。按上面的个人目录安装时，可在 shell 启动文件中添加 `export PATH="$HOME/.local/bin:$PATH"`。

重新打开终端，确认 `ipgw -V` 和 `ipgw-meta -V` 都显示目标版本。 两者版本一致后，如果 `ipgw` 的行为仍像旧版，请检查下面的[启动模式](#选哪个命令)。

## 试试彩色 Logo

在终端或[首页演示](/#demo)的「命令行」中运行 `ipgw-meta logo`，随机显示一种字符画，无需登录。用 `ipgw-meta logo -s pixel` 指定风格，也可换成 `shade` 或 `ascii`。想一次看完三种，运行 `ipgw-meta logo --style all`。

终端宽度达到 94 列时，三种风格都能完整显示图标和文字。窄窗口会简化为大字或彩色版本名。`ipgw-meta --json logo` 只返回风格名称和可选项。

## 选哪个命令

| 入口 | 适合谁 | 直接运行时的行为 |
| --- | --- | --- |
| `ipgw-meta` | 新用户和脚本，使用完整的现代子命令 | 只读查看状态，必要时显示帮助 |
| `ipgw-legacy` | 熟悉原版 `neucn/ipgw` 的用户，继续使用 `info`、`kick` 等旧命令 | 发起登录 |
| `ipgw` | 想用更短的命令名，或需要继续兼容旧脚本的用户 | 按当前模式分发。全新安装默认走 `ipgw-meta` |

运行 `ipgw mode` 查看当前模式和来源，`ipgw mode --help` 查看优先级。需要切换默认入口时，运行 `ipgw mode set meta` 或 `ipgw mode set legacy`。这些命令由 `ipgw` 分发器提供。

旧入口保留的 `-p` 参数会让密码暴露在终端历史或进程参数中，日常使用请选[凭据托管](/guides/auth-methods/)。

## 7 条常用命令

先连上校园网。将 `20260001` 换成自己的学号或工号，`campus` 是配置名。此例用 `prompt` 保留账号，每次需要密码时再询问。输入账号后也可直接选择扫码。

```bash
ipgw-meta profile add campus --username 20260001 --credential-provider prompt --default
```

下面的命令按需单独运行。登录后，用 `status` 核对最终在线账号。

| 操作 | 命令 |
| --- | --- |
| 查询当前出口状态 | `ipgw-meta status` |
| 用智慧东大 App 扫码登录 | `ipgw-meta login --method qr --qr-provider neu` |
| 输入统一身份认证密码登录 | `ipgw-meta login` |
| 查看套餐用量与余额 | `ipgw-meta account` |
| 查看该账号的在线设备 | `ipgw-meta session list` |
| 查看所有账号配置 | `ipgw-meta profile list` |
| 注销当前出口的会话 | `ipgw-meta logout` |

其他登录方式见[短信、微信扫码与 IPGW Key](/guides/auth-methods/)。已有配置时，用 `--profile` 指定账号。换机可[导出和导入配置](/getting-started/migration/)，不必复制凭据。

## 网络诊断与前台保活

- `ipgw-meta doctor` 离线检查配置、网卡、绑定和凭据引用。它不会读取凭据内容。
- `ipgw-meta doctor --probe` 额外发起一次匿名网关查询，帮助区分 DNS、连接、证书和响应解析问题。显示 `session=offline` 表示网关可达、当前未登录。详见[网络排障](/faq/)。
- 要在 SSH 中持续保活，先为目标账号准备环境变量或受限文件中的 IPGW Key 或 CAS 密码，再按[终端保活指南](/guides/network-and-reconnect/#在终端里保活)启动任务。交互式 `prompt` 和钥匙串不能用于 CLI 前台保活。

## 检查更新与自动化

旧版 Windows 用户若曾在 `v1.5.0` 至 `v1.8.1` 用过内置自更新，请先按原路径用新版安装器覆盖安装一次，详见[旧版安装恢复](https://github.com/UnbalancedCat/ipgw-meta/blob/v1.9.5/docs/operations/offline-install.md#旧版-windows-安装迁移与恢复)。

只想查看可用版本时运行 `ipgw-meta update --check`。执行 `ipgw-meta update` 并确认后，客户端会校验发布包，整体替换三个入口，失败时回滚。查看 [CLI 自更新规范（ADR-0030）](https://github.com/UnbalancedCat/ipgw-meta/blob/main/docs/architecture/decisions/ADR-0030-self-update-trust-and-atomic-apply.md)。

脚本可用 `ipgw-meta --json status` 获取结构化结果。参数、退出码及集成方式详见 [CLI 参考](https://github.com/UnbalancedCat/ipgw-meta/blob/main/docs/reference/cli.md)、[JSON CLI 契约](https://github.com/UnbalancedCat/ipgw-meta/blob/main/docs/reference/json-cli.md)和 [Go SDK 参考](https://github.com/UnbalancedCat/ipgw-meta/blob/main/docs/reference/go-sdk.md)。

## 卸载

退出客户端后，Windows 在已校验的安装脚本目录运行 `.\install.ps1 -Uninstall`。Linux 或 macOS 如果按本页路径安装，运行以下命令。

```bash
bash ./install.sh --uninstall \
  --install-root "$HOME/.local/share/ipgw-meta" --bin-dir "$HOME/.local/bin"
```

自定义安装请沿用原目录。卸载只清理 CLI 管理的程序和入口，保留账号配置、系统凭据库和独立安装的桌面端。
