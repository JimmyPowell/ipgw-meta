---
title: 安装包与校验
description: 离线安装 CLI，核对桌面和 WebUI 的归档，恢复旧版 Windows 入口。
---

先在目标设备查清操作系统、处理器架构和想运行的程序。桌面选 `ipgw-gui`，无桌面服务选 `ipgw-web`，需要在终端运行命令则选 CLI。x64 对应 amd64，Apple Silicon 对应 arm64。

## 核对下载

从[下载区](/#install)进入对应版本的发布页，带上同一批的 `SHA256SUMS` 和归档。若使用安装脚本，一并下载并验证脚本。不要把 CLI 的清单用于 GUI。

```powershell
Get-FileHash .\ipgw-meta-windows-amd64.zip -Algorithm SHA256
```

Linux 用 `sha256sum`，macOS 用 `shasum -a 256`，其后跟文件路径。找到清单里同名的一行，比对完整的 64 位十六进制值。找不到、校验不符或系统报告拦截时，先停止并重新核对来源，保留系统防护。

## GUI 与 WebUI

从 [UI 发布页](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/ui-v0.2.2-beta)下载对应架构。先停止旧实例、备份数据，再解压到独立目录。Windows 桌面需要 WebView2，Debian 和 Ubuntu 可优先选 deb 以便处理依赖。启动后核对「设置与安全」里的版本。无界面服务请继续看[监听与访问](/guides/web-service/)。

## CLI 离线安装

把[同版脚本、归档和清单](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/v1.9.5)放在目标设备同一目录。下面以 Linux x64 个人安装为例，在该目录执行。摘要由同名记录读取，安装器再核验归档。

```bash
archive=ipgw-meta-linux-amd64.tar.gz
digest=$(awk -v f="$archive" '$2 == f || $2 == "*" f {print $1}' SHA256SUMS)
bash ./install.sh --bundle "$PWD/$archive" --bundle-sha256 "$digest" --version v1.9.5 --install-root "$HOME/.local/share/ipgw-meta" --bin-dir "$HOME/.local/bin"
```

确认 `$HOME/.local/bin` 在 PATH 中。macOS 更换对应归档名并使用不经过符号链接的绝对路径。Windows x64 先核对摘要，再运行以下命令。

```powershell
$archive = 'ipgw-meta-windows-amd64.zip'
$pattern = '^([0-9a-fA-F]{64})\s+\*?' + [regex]::Escape($archive) + '$'
$digest = (Select-String -LiteralPath .\SHA256SUMS -Pattern $pattern).Matches.Groups[1].Value
.\install.ps1 -BundlePath (Resolve-Path $archive).Path -BundleSha256 $digest -Version v1.9.5
```

## 旧版 Windows 恢复

重新打开终端，运行 `Get-Command ipgw -All`、`where.exe ipgw` 和 `ipgw-meta --version`。记录各个入口实际所在的目录。若仍命中旧版，请按[路径检查](/getting-started/cli/#升级后仍显示旧版本)核对 PATH。自定义安装沿用原来的 `-InstallRoot` 和 `-BinDir`，放在同一固定磁盘卷，避开目录联接。无法确定目录归属时保留原件，暂缓清理。
