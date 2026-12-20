---
plan_id: IPGW-META-V1
revision: 2026-12-21
---

# 离线安装规范

本文说明 CLI 离线安装、归档验证和事务激活。`.github/workflows/native-install.yml` 用 `make package` 从被测提交生成一批发布格式的 CI 制品，版本为 `native-<commit>`。各平台下载并验证同一批制品。公众安装使用对应 GitHub Release 的制品。

## 选包与安装

在可联网的设备上，从同一 [CLI Release](https://github.com/UnbalancedCat/ipgw-meta/releases/latest) 下载安装脚本、顶层 `SHA256SUMS`，以及与目标系统和 CPU 匹配的归档。将这三个文件一起复制到离线设备。下面示例以 `v1.9.5` 为目标，先确认该标签的安装包可用。使用其他正式版时，将 `--version` 或 `-Version` 改为所下载批次的实际标签。

| 系统 | 归档 |
|---|---|
| Linux | `ipgw-meta-linux-amd64.tar.gz` 或 `ipgw-meta-linux-arm64.tar.gz` |
| macOS | `ipgw-meta-darwin-amd64.tar.gz`（Intel）或 `ipgw-meta-darwin-arm64.tar.gz`（Apple Silicon） |
| Windows | `ipgw-meta-windows-amd64.zip` 或 `ipgw-meta-windows-arm64.zip` |

从顶层 `SHA256SUMS` 取所选归档对应行的 SHA-256。安装器会验证归档和内部文件。运行下载的脚本前，也可用同一清单核对脚本的 SHA-256。

**Unix 个人安装（以 Linux x64 为例）**

```bash
bundle_dir="$HOME/Downloads/ipgw-offline"
archive=ipgw-meta-linux-amd64.tar.gz
sha256=$(awk -v archive="$archive" '$2 == archive || $2 == "*" archive {print $1}' "$bundle_dir/SHA256SUMS")
bash "$bundle_dir/install.sh" --bundle "$bundle_dir/$archive" --bundle-sha256 "$sha256" \
  --version v1.9.5 --install-root "$HOME/.local/share/ipgw-meta" --bin-dir "$HOME/.local/bin"
```

安装位置必须对执行安装器的用户可写。使用默认系统路径 `/usr/local/lib/ipgw-meta` 与 `/usr/local/bin` 时，以 `sudo bash` 执行脚本并省略两个目录参数。个人安装后可在 shell 启动文件中添加 `export PATH="$HOME/.local/bin:$PATH"`。

在 macOS 上，归档和自定义安装路径须使用无符号链接的绝对路径，例如用 `/private/tmp` 代替 `/tmp`。若下载的安装器拒绝默认临时目录，把命令中的 `bash` 改为 `TMPDIR=/private/tmp bash`，系统安装则用 `sudo env TMPDIR=/private/tmp bash`。在线管道安装同样可在管道右侧指定该目录。

**Windows 当前用户安装（以 x64 为例）**

```powershell
$bundleDir = Join-Path $env:LOCALAPPDATA 'ipgw-offline'
$archive = 'ipgw-meta-windows-amd64.zip'
$pattern = '^([0-9a-fA-F]{64})\s+\*?' + [regex]::Escape($archive) + '$'
$sha256 = (Select-String -LiteralPath (Join-Path $bundleDir 'SHA256SUMS') -Pattern $pattern -CaseSensitive).Matches.Groups[1].Value
& (Join-Path $bundleDir 'install.ps1') -BundlePath (Join-Path $bundleDir $archive) -BundleSha256 $sha256 -Version v1.9.5
```

归档、临时目录和安装目录须位于本地固定磁盘，且路径上不能有 junction 或其他 reparse point。自定义 `-InstallRoot` 与 `-BinDir` 须位于同一卷。用 `Get-ExecutionPolicy -List` 查看 PowerShell 脚本策略。若下载的 `.ps1` 被阻止，请核对来源和 SHA-256，遵循本机策略或联系管理员。不要关闭系统防护。

## 从 v0.1.x 升级后仍显示旧版本

旧版 `ipgw update` 无法识别新版三入口归档。请用同一版本的新安装脚本和归档完成安装。使用已发布的 `v1.9.5` 脚本时，请重新打开终端并手动检查路径，尤其是旧入口仍在 `PATH` 中的情况。

本仓库的安装脚本在安装提交后检查当前环境。若另一个 `ipgw` 优先于新入口，会提示 `PATH shadowing` 并列出两条路径。这个提示随下次 CLI 发布提供。安装器不会执行旧程序、删除旧配置或替你重排已有路径。使用 `sudo` 时，安装进程看到的 `PATH` 可能与日常终端不同。

- **Windows**　用 `Get-Command ipgw -All` 查看顺序。如果首先命中 `%USERPROFILE%\.ipgw\bin\ipgw.exe`，请在用户环境变量中把 `%LOCALAPPDATA%\IPGW-Meta\bin` 移到旧目录前面。也可以只移除用户 `Path` 中的旧条目 `%USERPROFILE%\.ipgw\bin`，保留 `%USERPROFILE%\.ipgw` 下的配置。
- **Linux 和 macOS**　用 `command -v ipgw` 查看实际路径。如果首先命中旧版 `/usr/local/bin/ipgw`，而新入口在 `~/.local/bin`，运行 `export PATH="$HOME/.local/bin:$PATH"`，并在常用 shell 的启动文件中保存该设置。

自定义安装请使用实际指定的入口目录。重新打开终端，核对路径后再运行 `ipgw -V` 和 `ipgw-meta -V`，两者都应显示目标版本。如果版本一致但仍按旧命令工作，请用 `ipgw mode` 查看[分发模式](../reference/cli.md#分发模式与帮助)，需要时用 `ipgw mode set meta` 切换。

## 旧版 Windows 安装迁移与恢复

`v1.5.0` 至 `v1.8.1` 的内置自更新可能只替换 PATH 中的 CLI 文件，导致它们与安装目录里的 `active` 不一致。使用 `v1.8.2` 或更新版本同一批次的正式版安装脚本和归档，按原来的安装路径覆盖安装一次。在线用户可使用 README 的 PowerShell 安装命令。离线用户可照上面的步骤执行。当前 CLI 已显示目标版本时，覆盖安装仍可以恢复受管状态。验收可用 `ipgw -V`、`ipgw-meta -V` 与 `ipgw-legacy -V` 核对三个入口。

安装器验证现有 `active` 和入口的归属。可接受的入口为当前受管版本、已校验的目标归档，或与八个历史正式版的官方 Windows x64 / ARM64 同名文件大小和 SHA-256 匹配的文件。有效受管安装也能补回缺失的入口。未知文件、异常链接或损坏的受管版本需要先核对安装路径和文件归属，脚本会保留冲突文件。迁移会保留现有 launcher 配置、账号配置和凭据。

## 卸载 CLI

`install.sh --uninstall` 与 `install.ps1 -Uninstall` 在拿到脚本后可以离线执行。卸载仅移除能够确认属于 CLI 的入口和版本文件，空的安装目录随之清理。同目录 GUI、未受管文件、用户配置（`config.yaml` / `launcher.yaml`）和系统凭据库会保留。Windows 仅清理有记录证明由 CLI 安装器添加、且目录不再有共享用途的用户 `PATH` 条目。自定义安装须传入原来的 `--install-root` / `--bin-dir`（或 `-InstallRoot` / `-BinDir`）。

以下示例对应上面的当前用户安装。请在存放已校验脚本的目录中执行。系统级 Unix 安装使用原脚本的默认路径和对应安装权限。

```powershell
.\install.ps1 -Uninstall
```

```bash
bash ./install.sh --uninstall --install-root "$HOME/.local/share/ipgw-meta" --bin-dir "$HOME/.local/bin"
```

## REL-INSTALL-001：离线 acquisition

Unix 固定接口：

```text
install.sh --bundle ABS_ARCHIVE
           --bundle-sha256 HEX64
           [--version EXPECTED]
           [--install-root ABS_PATH]
           [--bin-dir ABS_PATH]
```

Windows 固定接口：

```text
install.ps1 -BundlePath ABS_ARCHIVE
            -BundleSha256 HEX64
            [-Version EXPECTED]
            [-InstallRoot ABS_PATH]
            [-BinDir ABS_PATH]
```

- bundle 与 SHA-256 必须同时出现；缺少任一项均在产生副作用前失败。
- 离线模式不得初始化下载器、解析 release URL、执行 DNS 或调用网络。
- bundle 必须是绝对、本地、大小为 1 字节至 100 MiB 的普通文件。安装器拒绝 symlink、junction、reparse point、UNC、设备路径和其他非磁盘文件。
- Unix 拒绝 group/world writable 来源；Windows 拒绝 Users、Authenticated Users 或 Everyone 可写来源。
- 安装器先把来源复制到自己创建的私有临时目录，再对副本验证调用方提供的 SHA-256；验证期间不再次读取外部路径。
- 在线与离线仅 acquisition 不同，随后必须进入同一条验证和激活链，不能维护宽松的离线旁路。

## REL-INSTALL-002：归档、路径与权限

共同验证链固定为：

```text
outer SHA-256
→ exact member names/types/sizes
→ bounded extraction
→ inner SHA256SUMS
→ canonical release manifest
→ transactional activation
```

- manifest 必须精确列出当前平台的三个入口、launcher 元数据、版本、平台、大小和 SHA-256；多余、缺失、重复或大小不符的成员全部拒绝。
- 只接受普通文件和必要目录；拒绝绝对路径、`..`、alternate data stream、控制字符、大小写或 Unicode 归一化冲突、symlink、hardlink、FIFO、设备和其他特殊成员。
- 解包必须限制单成员大小、总大小、成员数量和压缩比，并始终写入安装器创建的私有 stage。
- install root、bin dir 和 config dir 必须是绝对、本地、非根路径，彼此不得相同、祖先重叠或指向仓库/用户主目录等宽泛目标。
- 从现有祖先到最终目标逐级拒绝 symlink、junction 和 reparse point；路径校验与打开/替换必须尽量使用同一已验证句柄或平台原语，避免 check/use 之间重新解析。
- 需要原子 rename 的 stage、version、active 和 backup 必须位于同一卷；无法证明时停止，不能复制后伪装成原子切换。
- Unix 正式目录为 `0755`、binary 为 `0755`、公开 metadata 为 `0644`，私有 stage/backup 为 `0700/0600`。Windows v1 仅当前用户安装，私有目录只允许当前用户、SYSTEM 和 Administrators。

## REL-INSTALL-003：事务、回滚与失败注入

安装事务依次发布已验证 version、分离旧 active、切换新 active、发布三个入口及 launcher，然后处理 PATH（仅 Windows 更新用户 PATH）并持久化 commit。失败时依据受限 journal 逆序恢复。未知或无法安全恢复的状态必须保留恢复材料并 fail closed。

固定前向 failpoint：

```text
after_verified_stage
after_version_publish
after_old_active_detach
after_active_switch
after_entry_1
after_entry_2
after_launcher_publish
after_path_update
before_commit
```

固定回滚 failpoint：

```text
before_restore_active
before_restore_entry_1
before_remove_new_version
```

测试变量只允许 `IPGW_INSTALL_TEST_ROOT`、`IPGW_INSTALL_TEST_TOKEN`、`IPGW_INSTALL_TEST_FAILPOINT`、`IPGW_INSTALL_TEST_ROLLBACK_FAILPOINT`。只有离线模式、测试根由当前运行创建且权限私有、token 精确匹配、所有输入和目标经解析后严格位于测试根内时才生效。禁止 eval、任意命令/路径、命令替换和 sleep hook。

六个原生平台都必须验证发布脚本的安装、升级、卸载、三入口 `--version`、launcher 默认行为和基础回滚。还须通过 PATH 中的 launcher 执行受管自更新，并再次运行安装器验证三个入口与活动版本一致。Linux amd64、Windows amd64、macOS arm64 还必须覆盖所有固定 failpoint、rollback failure、路径攻击和权限矩阵。原生 runner 不可用时门禁为 blocked，交叉编译不能替代。
