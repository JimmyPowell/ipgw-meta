# cli-dev 异机构建与验收

> 这里记录内部构建的验收方法。测试公开包请从[正式标签验收入口](v1.9-cli-verification.md#release-196)开始，按标签和校验和识别程序，避免混用分支构建。

以下 `0.1.23-beta` 与模拟 `ui-v0.2.0-beta` 的步骤对应历史验收基线。复测当前源码时，请另查[安装与分发器验收](release.md#cli--sdk-发布步骤)、[独立 WebUI 构建信息](release.md#独立-webui-构建信息)和[移动导航回归](website.md#移动导航回归)。模拟包须使用所检出版本的发布说明和资源版本号。

本轮验证 CLI / SDK 1.9.5 和 GUI / WebUI 0.1.23-beta。请用**包含收尾修复的同一候选提交**构建全部程序。上轮 Windows 实测基线为 `f00a82ff`，前两阶段按原提交单独对照。`3cc0bdcc` 上曾出现 Windows 配置写锁继承权限错误。v1.10 终端控制台在独立的 [tui-dev 分支](https://github.com/UnbalancedCat/ipgw-meta/blob/tui-dev/docs/operations/v1.10-tui-verification.md)，请使用另一目录构建。

> **Windows 验收提醒**　早期完整 race 在构建临时分发器时受系统防护拦截。源机复测及[独立 Windows 复测](2026-12-17-windows-final-acceptance.md#同提交第三阶段补充证据)通过，原拦截原因仍未确定。请先看 [BL-049](../upgrade/backlog.md#bl-049-windows-防护拦截安装测试的临时分发器)，保留防护设置，不运行被拦截的文件。

先用临时配置和模拟数据检查，随后按[联合验收清单](v1.9-cli-verification.md)补做有条件的现网项目。全程使用本次构建的程序，无需覆盖已安装版本。

| Windows 实机记录 | 已核对的范围 |
|---|---|
| [第一阶段 · `9b655645`](2026-12-17-windows-acceptance.md) | 并发初始化、CLI 与 GUI 双向互斥、自动重连及账单同步。记录了设备页下线本机后首页未刷新的问题 |
| [第二阶段 · `56ede555`](2026-12-17-windows-phase2-acceptance.md) | 56 个检查点已执行。双端首页复测、换号、互斥、自动重连及关闭同步后的手动查询均有证据。后续见[五项反馈](2026-12-17-windows-phase2-acceptance.md#本轮反馈) |
| [本机最终验收 · `f00a82ff`](2026-12-17-windows-final-acceptance.md) | W01～W11 共 10 项通过，W06 待修。保留 14 px 菜单，按[侧栏方案](2026-12-17-windows-final-acceptance.md#已确认的对比稿)处理 BL-050、051 |
| [BL-022 跨权限补测 · `f00a82ff`](2026-12-18-windows-bl022-acceptance.md) | 同一用户双向交替复用和普通用户最终读回通过。普通用户文件符号链接仍为 `SKIP`，保留条件性补测。2026-12-18 [评审](../upgrade/backlog.md#bl-022-windows-首次启动的配置目录权限和三端并发写锁)已解除单项阻断 |

以下清单用于复测。每次构建单独记录提交和结果，保留首次异常。只改文档的提交不改变原实测版本。

## 1. 获取同一批源码

等待维护者提供本轮完整候选 SHA 或推送后再拉取。`39d09cc8` 是本轮收尾之前的文档基线，`f00a82ff` 的实测不能代替本轮 UI、资源与历史拉取复验。

在新目录克隆 `cli-dev`，保留日常使用的客户端和其他分支。已有专用检出时，先确认工作树干净且当前分支为 `cli-dev`，再执行 `git pull --ff-only origin cli-dev` 并从下方的版本核对步骤开始。

```sh
git clone --single-branch --no-tags --branch cli-dev https://github.com/UnbalancedCat/ipgw-meta.git ipgw-cli-dev
cd ipgw-cli-dev
git status --short --branch
git rev-parse HEAD
git rev-parse origin/cli-dev
git log --oneline --abbrev=8 --reverse 9b655645..HEAD
go version
```

- [ ] **提交核对**　确认 Git 历史包含 `39d09cc8`，当前提交与本轮指定的候选 SHA 一致，使用同一份源码重新构建前后端。记录完整 SHA，混用前端或二进制时重新构建。
- [ ] **构建核对**　使用 Go 1.27.0 或兼容的新版本。只测 CLI 可跳过前端步骤。**构建 WebUI 或 GUI 必须先完成第 2 节**。
- [ ] **验收顺序**　按第 3 节使用隔离目录。先执行[收尾专项](#收尾专项)，再复查[第五轮专项](#第五轮专项)、[视觉与高 DPI 专项](#视觉与高-dpi-专项)及[第四轮专项](#第四轮专项)，同步保留[第三轮回归](#5-第三轮集中修复必测项)。[BL-022](#bl-022-windows-并发初始化) 单列文件符号链接补测，记录 PASS 或 SKIP，权限不足不改系统策略。按第 6 节反馈。

## 2. 准备嵌入式前端

使用 Node.js 24 和 npm。以下命令均在仓库根目录运行，Windows PowerShell 可将 `npm` 写成 `npm.cmd`。任一步失败先停止，避免继续使用旧产物。

```sh
node --version
npm --prefix web ci
npm --prefix web test
npm --prefix web run typecheck
npm --prefix web run build
```

确认 `internal/webui/dist/index.html` 和 `assets/` 已生成。每次修改前端后需要重新构建前端和对应的 Go 程序。生产构建会复制 `web/public/.gitkeep`，保留嵌入目录占位。

### 浏览器专项

单独在 `web` 下执行。普通 `npm test` 和现有 CI 不启动浏览器。首次运行可用 `npx playwright install chromium` 安装本地浏览器。已安装 Edge 的 Windows 可在 PowerShell 执行 `$env:IPGW_TEST_BROWSER = "msedge"`，无需另装。不要在真实管理会话中运行用例。

```sh
cd web
npm run test:browser
cd ..
go test -count=1 -v -run '^TestEmbeddedFrontendModules$' ./internal/webui
```

Linux 桌面端使用 WebKitGTK，macOS 使用 WKWebView。弹窗等布局改动另用 WebKit 复核，首次运行先执行 `npx playwright install --with-deps webkit`。

```sh
cd web
npm run build
IPGW_TEST_BROWSER=webkit npx playwright test sheet-layout.spec.mjs
```

浏览器命令会重新构建。Playwright 用隔离的浏览器上下文加载生产文件，拦截请求并提供合成数据。Go 测试另外核对内嵌首页、托盘、模块引用和响应类型。若 Go 测试跳过，请检查构建目录。

## 3. 选择测试机平台

### Linux / SSH 和 macOS

```sh
umask 077
work=$(mktemp -d)
cfg="$work/isolated/config.yaml"
out="$PWD/build/cli-dev"
mkdir -p "$out"
rev=$(git rev-parse --short=8 HEAD)
go build -trimpath -ldflags "-X main.version=v1.9.5-dev.$rev" -o "$out/ipgw-meta" ./cmd/ipgw-meta
"$out/ipgw-meta" --version
"$out/ipgw-meta" --config "$cfg" profile add sample --username sample-user --credential-provider prompt --default
"$out/ipgw-meta" --config "$cfg" doctor
```

已构建前端时可启动仅监听本机的 WebUI。按 Ctrl-C 停止这个测试进程。

```sh
go build -trimpath -o "$out/ipgw-web" ./cmd/ipgw-web
"$out/ipgw-web" --config "$cfg" --web-config "$work/isolated/web.yaml" --listen 127.0.0.1:19234
```

通过 SSH 测试时，在自己的电脑另开终端执行 `ssh -N -L 127.0.0.1:19235:127.0.0.1:19234 USER@HOST`，替换登录名和主机，再访问 [转发页面](http://127.0.0.1:19235/)。多人共用的主机请先按 [WebUI 手册](../reference/webui.md)配置管理鉴权。

有桌面环境时可在原终端继续测试 GUI。macOS 需要 Xcode 命令行工具，Linux 需要 C 编译器、pkg-config、GTK 4 和 WebKitGTK 6.0 开发库。

```sh
go build -C desktop -trimpath -o "$out/ipgw-gui" .
"$out/ipgw-gui" --config "$cfg" --show
```

### Windows PowerShell

桌面界面需要 WebView2。打包需要 Python 3.10+、支持硬链接的检出目录及 Go 工具链，首次运行可能下载 `go-winres v0.3.3`。旧版仍在托盘会唤起旧窗口，承担重连的实例请保留，换一台独立测试机。先验证各端首次启动，**不要预建测试目录，也不要先运行 CLI 初始化 GUI 或 WebUI 的目录**。

```powershell
$work = Join-Path ([IO.Path]::GetTempPath()) ("ipgw-" + [guid]::NewGuid().ToString("N"))
$out = (New-Item -ItemType Directory -Force -Path .\build\cli-dev).FullName
$rev = git rev-parse --short=8 HEAD
go build -trimpath -ldflags "-X main.version=v1.9.5-dev.$rev" -o "$out\ipgw-meta.exe" ./cmd/ipgw-meta
if ($LASTEXITCODE) { throw "CLI 构建失败，停止验收" }
python -X utf8 scripts/build-windows-ui.py --out-dir "$out"
if ($LASTEXITCODE) { throw "Windows 资源生成或回读失败，停止验收" }
& "$out\ipgw-gui.exe" --config "$work\gui\config.yaml" --show
```

在完整主窗口核对版本，关闭开发演示后验证空账号引导。主动新建「每次输入」的测试账号，退出再开，确认能读取。随后在同一 PowerShell 窗口启动独立 WebUI，另用全新目录。

```powershell
& "$out\ipgw-web.exe" --config "$work\web\config.yaml" --web-config "$work\web\web.yaml" --listen 127.0.0.1:19234
```

访问 [本机页面](http://127.0.0.1:19234/)，重复上述步骤。按 Ctrl-C 停止测试服务后单独验证 CLI。

```powershell
$cfg = Join-Path $work 'cli\config.yaml'
& "$out\ipgw-meta.exe" --version
& "$out\ipgw-meta.exe" --config $cfg profile add sample --username sample-user --credential-provider prompt --default
& "$out\ipgw-meta.exe" --config $cfg doctor
```

仅测 CLI 时可直接运行对应构建及 CLI 验证段。首次启动成功后，仍需单独验证并发初始化。

### BL-022 Windows 并发初始化

#### `9b655645` 异机离线复测记录

2026-12-16，Windows amd64、Go 1.27.0。测试机报告专项 **2,700/2,700 通过**。根模块和 Desktop 普通测试、race 和 vet 最终均通过。

| 场景 | 常规 | 压力 | race 压力 |
|---|---:|---:|---:|
| GUI、WebUI、CLI 分别初始化 | 各 100/100 | — | — |
| 全新目录并发初始化 | 100/100 | 500/500 | 500/500 |
| 旧锁并发恢复 | 100/100 | 500/500 | 500/500 |
| 全新目录三子进程同启 | 100/100 | — | — |
| 旧锁三子进程同启 | 100/100 | — | — |

另用旧提交的原始并发测试验证新实现，通过 100/100，单独计数。历史同步暂停与重试用例的偶发失败见 [BL-036](../upgrade/backlog.md#bl-036-历史同步暂停与重试用例偶发失败)。

#### `9b655645` 异机实机验收记录

2026-12-16，Windows 11 Professional 26H2 amd64，普通用户。以下结果来自异机报告与逐轮记录，单独计数。三个程序均来自同一候选提交。

| 实机检查 | 结果 | 核对内容 |
|---|---:|---|
| GUI、WebUI、CLI 独立首次初始化 | 各 1/1 | 在不存在的配置目录下分别启动，使用虚构账号和「每次输入」 |
| 三个实际客户端同时启动 | 5/5 | 每轮全新目录，三进程运行时间有重叠。CLI 均退出 0，再次保存均返回 200，重启后三端均读回修改 |
| 合规旧锁原地恢复 | 1/1 | 首次写入及再次编辑后文件 ID 一致，父目录权限不变 |
| 异常目录保护 | 2/2 | CLI 返回 2，GUI 显示修复指引，重新检查仍拒绝写入。原文件和权限不变 |
| 硬链接与目录联接专项 | 3/3 | Windows 文件系统上的 Go 用例，覆盖独占锁、共享锁和目录联接 |
| 锁文件符号链接 | `SKIP` | 创建链接时跳过，保护断言尚未执行 |

五轮进程创建时间差依次为 12.21、10.83、10.58、10.41、11.56 毫秒。各轮均经运行中的服务及 CLI 复核，第 5 轮另在 GUI 和浏览器确认重启后显示。未见目录或锁文件 DACL 错误。进程运行时间重叠只能说明并发启动，无法证明每轮都发生了锁竞争。

**12 月 16 日初始化专项的验证范围**　实机检查了首页引导、两端保存方式、虚构配置、默认项接替和开发版预览。官方帮助仅核对链接。日期、分页和同步布局使用合成数据及 320、360、390、1280 像素的桌面浏览器视口。测试前后两次只读采样均在线且账号一致，未登录、注销、换号或下线设备，未开启保活或自动同步。该专项未验证真实账单、设备管理、同步和物理手机。后续 R1、R2 的结果单独见[现网验收记录](2026-12-17-windows-acceptance.md#现网结果)。

#### `56ede555` 锁文件符号链接补测

[2026-12-17 独立结果](2026-12-17-windows-phase2-acceptance.md#bl-022)按权限分开记录。普通用户创建链接时 `SKIP`，管理员补测实际创建链接并验证拒绝保存，`PASS`。两次使用不同临时目录，未覆盖普通与提权进程交替复用同一把锁。管理员补测已完成，原有 `9b655645` 同启数据单列。

#### `f00a82ff` 双向跨权限复用

[2026-12-18 R1](2026-12-18-windows-bl022-acceptance.md#本次结果) 在两个全新目录分别按相反权限顺序串行读写。两组通过，普通用户最后读回两组配置均成功。普通用户符号链接用例仍在创建链接阶段跳过。[源端评审](../upgrade/backlog.md#bl-022-windows-首次启动的配置目录权限和三端并发写锁)已解除单项阻断，有条件时继续补测。

**普通用户待核实**　在已有创建文件符号链接权限的 Windows 普通用户环境，从同一候选的仓库根目录运行。用例使用独立临时目录，无需操作真实配置。

```powershell
go test -v -count=1 -run '^TestStoreSaveWindowsRejectsLockReparsePoint$' ./internal/config
```

须看到 `--- PASS: TestStoreSaveWindowsRejectsLockReparsePoint` 才能记为该权限下通过。若显示 `--- SKIP`，即使包级结果为 `ok` 且退出码为 0，仍需保留 `SKIP`。

#### 离线复测与实机步骤

在 Windows 上，从包含本轮修复的仓库根目录运行。下面的测试均离线运行，使用临时目录、模拟网关和测试锁。**不要删除实际的 `config.yaml.lock`，不要更改真实配置目录权限。**

1. 先核对新锁创建时即受保护、合法旧锁原地恢复、异常锁拒绝、已有目录权限不变、迁移及 `.lkg` 轮换。再测只读探测和首次添加账号。符号链接测试若因权限跳过，请注明 `SKIP`，目录联接和硬链接结果分别记录。在允许创建文件符号链接的测试机补测所有跳过的相关用例。

```powershell
go test -v -count=1 -run '^Test(StoreWindowsLock|StoreSaveWindowsRejectsLock|PrivateWritesWindows|LegacyPrivateLockWindows|SharedLockWindows|AtomicWrite|MigrationJournal)' ./internal/config
go test -v -count=1 -run '^Test(ExistingInheritedDirectoryIsNotRepaired|ColdConfigDesktopFirstProfile)$' ./internal/webui
```

2. 常规复测每项 100 轮。`fresh` 从不存在的配置目录开始，`legacy` 仅预置合法私有目录和带继承权限的旧锁。三子进程测试将桌面、WebUI 和 CLI 的初始化代码分别放入独立测试进程，全部就绪后一起放行。每轮核对首次写入、再次保存和重新读取。任一失败、少跑或缺少用例都不得判为通过。

```powershell
function Invoke-Bl022Check([string]$Pattern, [int]$Rounds, [int]$Cases, [switch]$Race) {
    $options = @('test', '-v', '-timeout=15m', "-count=$Rounds", '-run', $Pattern)
    if ($Race) { $options += '-race' }
    $lines = & go @options ./internal/webui
    $code = $LASTEXITCODE
    $passed = @($lines -match '^\s*--- PASS: (TestColdConfigPaths/\S+|TestColdConfigLegacyLock|TestWindowsConfigInitProcesses/\S+) ').Count
    $expected = $Rounds * $Cases
    Write-Output "$Pattern  race=$Race  $passed/$expected  exit=$code"
    if ($code -ne 0 -or $passed -ne $expected) {
        $lines | Select-String -Pattern '--- FAIL|initialization:|child:|DACL|WARNING: DATA RACE' | Select-Object -First 12
        throw 'BL-022 验收未通过，记录失败入口和阶段后停止'
    }
}
Invoke-Bl022Check '^TestColdConfigPaths$/^(desktop|web|cli)$' 100 3
Invoke-Bl022Check '^TestColdConfigPaths$/^concurrent$' 100 1
Invoke-Bl022Check '^TestColdConfigLegacyLock$' 100 1
Invoke-Bl022Check '^TestWindowsConfigInitProcesses$' 100 2
```

3. 在同一 PowerShell 窗口做 500 轮压力复测。`-Race` 需启用 CGO 并使用匹配架构的编译器，Windows amd64 上先确认 `gcc -dumpmachine` 输出以 `x86_64` 开头。两种场景在普通与 race 模式下都应为 500/500。随后完成第 4 节全量回归。

```powershell
Invoke-Bl022Check '^TestColdConfigPaths$/^concurrent$' 500 1
Invoke-Bl022Check '^TestColdConfigLegacyLock$' 500 1
Invoke-Bl022Check '^TestColdConfigPaths$/^concurrent$' 500 1 -Race
Invoke-Bl022Check '^TestColdConfigLegacyLock$' 500 1 -Race
```

4. **实机三端同启**　在没有旧 GUI 实例的隔离测试机上，另选一个尚不存在的专用目录。按上方示例在三个终端分别准备 GUI、WebUI 和 CLI `profile add` 命令。三个 `--config` 指向同一个新路径，`--web-config` 也放在该目录下，使用空闲的回环端口。尽量同时启动，只添加 `prompt` 测试账号。确认三端没有权限错误，完全退出后重新打开，核对配置可读且可再次保存。条件允许时用普通和提权进程交替复用同一锁。记录独立结果，自动化子进程通过不能代替此项。
5. **异常目录**　在另一临时位置预先创建带继承权限的目录，确认程序拒绝写入，保留原权限和文件，并展示[恢复指引](../reference/webui.md#windows-目录恢复)。只有位于合规私有目录且权限符合旧版规则的锁文件可以原地恢复。

## 4. 测试优先级与预期

**安装测试环境**　请让测试临时目录与仓库目录互不包含。异机首次安装测试因两者重叠失败，改用仓库外独立临时目录后通过。Windows 上如自定义了 `TEMP`、`TMP` 或 `GOTMPDIR`，请在回归前核对路径。

**先保护现有连接。** 桌面 GUI 是单实例程序，旧版仍在托盘时再次启动会唤起旧窗口。若原实例承担保活，请保留它，改测独立 WebUI 或使用另一台机器。临时配置隔离账号和历史，用户级保活锁仍会共享。不要在唯一的 SSH 链路上断网、注销或换号。

- [ ] **身份核对**　CLI 输出 `v1.9.5-dev.<短提交号>`。本机浏览器打开 [WebUI](http://127.0.0.1:19234/)，或使用 GUI。在「设置与安全」核对 `0.1.23-beta · dev`、内核 `v1.9.5` 和本次 Git 提交前缀。只有测试账号，保存和自动同步默认关闭。
- [ ] **无需认证**　按[清单第 2、3 节](v1.9-cli-verification.md)验证无秘密迁移、冲突处理、匿名探测。在当前示例配置中给 `doctor` 加 `--probe` 只做单次网关探测。使用测试账号时无需输入凭据或启用保活。
- [ ] **离线回归**　在根目录执行下列命令。桌面测试需要本平台桌面构建依赖，race 需要启用 CGO 和兼容的 C 编译器。保留多窗口临时记录、恢复后不自动落盘、ZIP 去重、锁失败和恢复竞态回归。在 Windows amd64 上先用 `gcc -dumpmachine` 核对 64 位编译器。

```sh
go test -count=1 -timeout=12m ./...
go vet ./...
go test -race -count=1 -timeout=15m ./...
go test -C desktop ./...
go vet -C desktop ./...
go test -C desktop -race ./...
```

- [ ] **独立测试出口**　另建授权测试配置，按[详细清单](v1.9-cli-verification.md)核对 Linux SSH 下 Key / 密码与 env / file、CLI 和 UI 双向互斥、手动恢复及断网退避。已在线不能证明新凭据认证成功。
- [ ] **实机专项**　Windows 普通与提权进程交替取得同一锁，GUI 钥匙串同步、关闭再开、休眠恢复及完整同步周期。核对真实账单、全年热力图、移动端操作和重启留存。只在隔离数据上做清空、故障模拟和 Docker 挂载恢复。

### 收尾专项

本轮为 1.9.5 / 0.1.23-beta。在正常系统防护下执行，使用隔离目录和模拟数据。以下检查均无需登录或注销校园网、换号、下线设备或修改真实配置。

**Windows 打包与版本资源**

第 3 节生成的 Windows 验收包已包含版本资源。普通 `go build` 适合日常开发，复核文件属性请使用打包工具。若检出目录已有资源对象，先确认其来源或换干净的源码副本。不要覆盖他人正在构建的资源。

```powershell
python -B -m unittest discover -s scripts -p "test_*.py" -v
if ($LASTEXITCODE) { throw "打包脚本回归失败" }
python -X utf8 scripts/render-ui-notes.py ui-v0.2.0-beta
if ($LASTEXITCODE) { throw "内核版本或更新摘要不一致" }
$beta = Join-Path $out "simulate-beta"
python -X utf8 scripts/build-windows-ui.py --version ui-v0.2.0-beta --out-dir "$beta"
if ($LASTEXITCODE) { throw "本地模拟打包失败" }
Get-ChildItem -LiteralPath $out,$beta -Filter "*.exe" -File |
    Where-Object { $_.Name -in 'ipgw-gui.exe','ipgw-web.exe' } |
    ForEach-Object { $_.VersionInfo } |
    Format-Table FileName,FileVersion,ProductVersion,FileVersionRaw,ProductVersionRaw
```

- [ ] **BL-052**　四个 EXE 图标均可见。开发版字符串为 `0.1.23-beta-dev`、数字为 `0.1.23.0`。模拟版为 `0.2.0-beta`、`0.2.0.0`。打包工具会回读资源，GUI 同时检查清单版本和每显示器 DPI。模拟包只在隔离环境验收，版本页面尚未发布，不触发下载或更新。
- [ ] **W06 / BL-050、051**　GUI、桌面 WebUI 在 1080p、2K、4K 和常用缩放下分别复测。固定窗口及滚动位置，Logo、8 项菜单和底部开关中心距左缘 32 CSS px，收起时纵坐标不变。展开文字 14 px，菜单高 36 px，品牌区高 56 px，Logo 36 px。展开时开发版带绿色 DEV，模拟版带琥珀色 BETA，稳定版隐藏标签。另查 920/919 px、WebUI 640/639 px、矮窗滚动、键盘焦点、更新圆点和拖动跨屏。
- [ ] **更新说明**　在 320、360、390 px 和桌面窗口分别检查。首次安装静默。升级只显示本版 6 条短摘要与十进制换算提醒。按需显示顶部账单卡片。开发版无本版详情链接。用离线模拟数据验证点击历史才联网、重复版本隐藏、旧格式正文可展开、失败可重试、多窗口关闭后共享已读。CLI 中文文稿 4 条，链接指向本次对应的版本。
- [ ] **BL-053**　以下测试在临时目录使用模拟账号。分别验证首次拉取、慢速锁准备、持锁拒绝、释放恢复、等待调度和永久错误暂停。若失败，记录用例、阶段和脱敏错误。BL-036 原始断言仍待取证。

```sh
go test -count=100 -run '^TestHistoryInitialGrantWhilePulling$/^done$' ./internal/webui
go test -race -count=10 -run '^(TestHistoryAdmissionSlowSetupAndContention|TestHistoryAdmissionTick|TestHistoryStartLockUnavailablePauseAndRetry|TestHistoryStartFailureGuards)$' ./internal/webui
npm --prefix web run test:browser -- sidebar.spec.mjs update-card.spec.mjs
```

BL-022 普通用户文件符号链接有条件再测。BL-044 无需主动换号。BL-049 遇系统警告立即停测并保留脱敏信息。真实校园网与 Docker 专项在独立授权环境按[联合验收清单](v1.9-cli-verification.md#6-联合发版必验项)记录。

### 第五轮专项

本轮基线 `78aecf28` 收录的是 [Windows 第二阶段报告](2026-12-17-windows-phase2-acceptance.md)。报告中的实测二进制来自 `56ede555`。本轮请记录新候选的完整提交号、GUI / WebUI 运行方式、窗口尺寸、缩放和结果。无需为了验证失败分支而断开现有校园网。

```powershell
git merge-base --is-ancestor 78aecf28 HEAD
if ($LASTEXITCODE -ne 0) { throw '缺少第二阶段实测基线' }
git log --oneline 78aecf28..HEAD
go test -count=1 -v -run '^TestSwitch(FailureClassification|ProtocolAdvice)$' ./internal/cli
go test -count=1 -run '^Test(LoginCASResponseNilRequestDoesNotPanic|UnrecognizedActivationReportsStage)$' .
$env:IPGW_TEST_BROWSER = 'msedge'
npm --prefix web run test:browser -- history-toolbar.spec.mjs credential-layout.spec.mjs history-counts.spec.mjs
```

以上专项在仓库根目录运行，先按构建步骤安装前端依赖。测试使用内存响应及隔离浏览器，不读取校园网账号。浏览器测试会重新构建前端。

- [ ] **BL-044**　明确凭据拒绝返回 `authentication` / 4 和 `CAS-CREDENTIALS-001`，普通认证失败不带该编号。无法识别的 CAS 或注销响应返回 `protocol_changed` / 6，阶段分别为 `cas_login`、`gateway_logout`。两种情况都可能已离线，注销结果不明时不得继续提交密码。仅用合成数据覆盖，不故意输错密码，不在本机注销或换号。若在另行授权的测试中自然遇到失败，只记录操作类型、退出码、`error.code`、可选 `protocol_part` / `help_id` 和同一出口独立查询的会话状态。不要为采集 JSON 重放换号或保留原始输出。
- [ ] **BL-045**　三类账单分别检查「全部日期」、跨年长日期、重置和 CSV。历史区从 753 缩到 752 CSS px 时，日期按钮不超过 184 px，三个控件间距均为 8 px。320、360、390 px 窗口检查日期、同步操作和表格外层均无横向溢出。
- [ ] **BL-046、047**　在 GUI 和浏览器分别核对展开侧栏菜单 14 px、折叠图标、悬停、焦点和选中态。临时凭据弹窗标题 16 px，说明、按钮及输入框 14 px。用虚构长账号核对换行、输入遮盖、可见性切换和键盘取消，无需提交。深浅色和高 DPI 各走查一次，其他表单保持原字号。
- [ ] **BL-048**　核对「刷新近期记录」确认窗按类别显示保存范围，每个分页类别最多 5 页，单查每日流量无分页说明。合成场景重复刷新两次，最近同步显示「本次处理 29 条」，结算账单仍为「当前显示 3 条」，选择「近 30 天」并确定后为 1 条。检查按类别切换、仅本窗口、永久和不同自然月期限。拉取全部仍受保存期限约束，取消弹窗不应发起查询。真机无需更改真实保存策略或开启同步。
- [ ] **BL-022**　在已有文件符号链接权限的普通用户下按[补测步骤](#bl-022-windows-并发初始化)检查保护断言。另在已获授权、具备两种权限环境的专用测试机上，用同一用户和同一新建私有配置路径依次由普通、提权、普通进程保存及重读虚构配置。另换新路径按相反顺序复测。每次确认锁文件 ID、所有者和受保护权限未异常变化，配置可重读。只反馈是否一致。未具备条件时分别记 `SKIP` 或 `live_unverified`，不修改系统策略，不用管理员结果替代普通用户结果。
- [ ] **BL-036**　重复运行 `go test -count=100 -run '^TestHistoryStartLockUnavailablePauseAndRetry$' ./internal/webui`，加 `-race` 再测。另测 `TestHistoryAdmissionTick` 和 `TestHistoryStartFailureGuards`。首个异常按[第四轮专项](#第四轮专项)保留脱敏证据。H2～H4 未制造锁竞争，不能据此关闭。
- [ ] **BL-049**　按下方[分发器复测](#bl-049-windows-分发器复测)单独记录安装测试、系统防护与完整 race 的结果。

#### W06 修改后复验

- [ ] **BL-050**　按[图标中心对照](2026-12-17-windows-final-acceptance.md#bl-050)，在 GUI 和桌面 WebUI 分别检查收起、展开与自动窄栏。比较同一窗口、同一滚动位置下的中心坐标，重点看末项和底部开关。
- [ ] **BL-051**　按[品牌区方案](2026-12-17-windows-final-acceptance.md#bl-051)核对 DEV、BETA 和稳定版，检查标题区拖动、双击、缩放和深浅色。用修改后的实际提交单独记录结果。

#### BL-054 日期选择器回归

- [ ] 在桌面 GUI 和 WebUI 按[离线测量坐标](2026-12-18-bl054-date-picker.md#复现与测量)复测。1040 × 700 和 760 × 520 下从上、中、下三个位置打开，首次显示就能看到完整六周和「取消」「确定」，无需滚动。
- [ ] 默认缩放下检查面板约为 246 × 422 CSS px，起止日期卡与七列日期网格对齐。快捷范围仅有「今天」「近 7 天」「近 30 天」「全部」，选择跨年区间后两个日期均完整可见。
- [ ] 按[复验清单](2026-12-18-bl054-date-picker.md#源端复验清单)检查三类账单与历史读数、窄屏和缩放、键盘焦点与区间筛选。单独记录极矮视口的居中对话框和固定操作区。

#### BL-049 Windows 分发器复测

目标是用同一份源码验证分发器能否正常构建和安装，并确认托管更新确实执行。无需校园网登录、换号、注销、启动常驻客户端、修改真实配置或更改防护设置。使用独立 Windows 测试目录和测试用户，保持现有防护开启。不要恢复、运行或上传已隔离文件。

1. 通过第 1 节取得 `cli-dev`，核对仓库来源和工具链。普通复测用拉取后的干净提交。需要和本机逐字节对照时，在专用副本中核对完整提交 `cb756d904d610ba62e5b20c5affce6fb1dcb9499`。只改文档的新提交也会影响 Go 写入的版本信息。对照时记录实际 SHA 和工作树状态。
2. Windows amd64，Go 1.27.0，准备好适用于 Go race 的 64 位 C 编译器。按第 2 节构建前端供根模块测试使用。安装测试用本地源码，勿混入 CI 安装包或生产配置。在仓库根目录运行以下 PowerShell 命令。

```powershell
git merge-base --is-ancestor cb756d904d610ba62e5b20c5affce6fb1dcb9499 HEAD
if ($LASTEXITCODE -ne 0) { throw '缺少 BL-049 测试提交' }
if (git status --porcelain) { throw '请使用干净的专用检出' }
if ($env:IPGW_NATIVE_INSTALL_ARTIFACT_ROOT -or $env:IPGW_NATIVE_INSTALL_REQUIRED) {
    throw '请在未设置安装包测试变量的独立环境运行'
}
git rev-parse HEAD
go version
go env GOOS GOARCH CGO_ENABLED
go mod verify
if ($LASTEXITCODE -ne 0) { throw '模块校验失败，停止' }
go test -race -count=1 -v -run '^Test(NativeManagedPathUpdate|ManagedLauncherIdentity)$' ./internal/installtest
if ($LASTEXITCODE -ne 0) { throw '专项未通过，停止并记录首个失败阶段' }
```

3. 核实 `TestNativeManagedPathUpdate` 明确为 PASS，看到 `source=checkout`、`launcher_build`、`launcher_read`、`launcher_verify` 和 SHA-256。测试会在打包前检查 Go 主程序路径、目标系统和架构。SHA-256 只用于比对实际入包的分发器，无法证明安全性。专项通过且无相关防护告警后执行 `go test -race -count=1 -timeout=15m ./...`，须包含安装测试。编译失败、跳过或排除用例均不能计为通过。
4. 若出现拦截，停止该项，保留首次结果。对照同一时间、同一文件的 [Microsoft Defender 检测与处置记录](https://learn.microsoft.com/en-us/defender-endpoint/troubleshoot-microsoft-defender-antivirus)，分别核实事件 1116 和 1117。其他防护软件按其本机记录核对。未能读取记录时注明未知。仅反馈提交、系统与 Go 版本、防护引擎和安全情报版本、最后阶段、已有的 SHA-256、检测名、处置及专项和完整 race 结果。省略真实路径、用户名、配置、原始日志及二进制。不要添加排除项或重复触发拦截。

### 第四轮专项

```sh
go test -count=1 -run '^TestTransfer' ./internal/cli
go test -count=1 -run '^Test(ScopedHistoryReads|HistorySeriesIdentity)$' ./internal/webui
go test -count=100 -run '^TestHistoryStartLockUnavailablePauseAndRetry$' ./internal/webui
go test -race -count=100 -run '^TestHistoryStartLockUnavailablePauseAndRetry$' ./internal/webui
go test -race -count=5 -run '^TestHistory(AdmissionTick|StartFailureGuards)$' ./internal/webui
```

- [ ] **BL-017**　使用独立的源、目标配置和虚构的 `campus` 账号。在空的私有测试目录试 `profile export --all -- -backup.json`、`profile export one.json --profile campus`、`profile import --skip-existing one.json --credential campus=prompt`。预览后确认没有写配置，再加 `--yes` 提交。混用范围、缺值、重复映射、多文件均退出 2，已有文件和配置不变。路径遇到敏感参数保护时加 `./` 前缀。
- [ ] **BL-018 冷启动**　用空缓存打开普通首页、首装、升级引导、Mini 和托盘。记录首批 JS 与全部 JS 的 gzip 字节。首页相对 `9b655645` 的 203,109 B 至少减少 15%，全量最多增加 5%，Vite 维持单块 500 kB。核对管理登录前无事件流，登录后同一窗口仅一条。断开外部资源访问时仍可切换所有页面。
- [ ] **BL-018 状态**　桌面及 320、360、390 px 下覆盖浅色、深色、150% 缩放。检查账号编辑草稿、历史筛选、图表折叠与横向位置、弹窗和跨页定位。延迟资源后立刻返回，迟到结果不得顶替当前页。模拟丢失日志资源，局部重试后能恢复，再次失败才提供用户主动重载。核对未保存提示、未重复登录和未重放操作。
- [ ] **BL-019**　按[性能对照](history-read-benchmarks.md)固定目标账号记录量，分别测 1、10、100 个账号。四条查询结果应与旧版一致。切账号、归档、双窗口及另一实例写入后核对隔离和可见性。性能随设备变化，记录每组中位数及分配量。
- [ ] **BL-036**　分别核对立即执行、探测或启动时短暂占用、其他账号单独检查、撤销、取消和不可用。等待期间不能重复认证。释放后随下一次等待检查执行一次，永久错误仍暂停。遇到原用例失败时保留**第一次**失败的步骤、测试名、普通或 race、并行负载、事件类型、锁耗时与分类、调用次数和状态是否变化。不要仅用随后通过的次数替代失败记录。
- [ ] **BL-022 补测**　在具备文件符号链接权限的 Windows 普通测试用户下运行 `go test -count=1 -v -run '^TestStoreSaveWindowsRejectsLockReparsePoint$' ./internal/config`。务必核对具体用例的 PASS 或 SKIP。记录本次 SHA，原有三端同启结果仍只归 `9b655645`。不要提权、修改权限策略或借用真实配置。

### 视觉与高 DPI 专项

本节覆盖 BL-038 至 BL-043。请使用 `ccfdb179` 之后五批 UI 优化齐全的同一份源码。本轮核对 `ui-v0.1.23-beta` 和内核 `v1.9.5`，仅凭版本号无法区分优化前后的构建，须核对完整提交号。以下专项可用合成数据、临时配置和已有只读状态完成，无需登录、注销、换号、启用同步或切换真实规则。

先完成[浏览器专项](#浏览器专项)。Windows 在 Edge 下会通过 Chromium 字体接口核对实际中文字形。Playwright 会模拟下表的八组显示环境，按缩放比例换算 CSS 视口，并验证帮助图标中心偏差不超过 1 CSS px。模拟结果不覆盖物理屏幕锐度。

| 物理分辨率 | Windows 显示缩放 |
|---|---|
| 1920×1080 | 100%、125% |
| 2560×1440 | 100%、125%、150% |
| 3840×2160 | 150%、175%、200% |

- [ ] **字体**　分别在 GUI（WebView2）和独立 WebUI（Edge，页面缩放 100%）核对浅色和深色。重连规则说明、日志和含中文路径无新宋体回退。核对数字对齐、长路径和金额可读。最大化、还原，拖到不同 DPI 屏幕后等窗口稳定，再检查发虚、重叠和裁切。
- [ ] **紧凑窗口与图表**　Mini 和托盘在 332×360 下分别验证 0、1、5 个配置，长名称可截断，账号列表可滚动，操作按钮及暂停数量仍可见。320、360、390 px 窄屏下检查图轴、负金额、零值、双位月份和横滑。日、周、累计切换后格子不位移，星期一、三、五标签仍对齐。
- [ ] **公共控件**　悬停「临时登录」旁的信息图标，单击固定，Esc 关闭，正文不移动。账号配置「更多选项」、目录修复步骤和流量对比分组只有一枚线条箭头，收起向右、展开向下，支持 Enter 和空格。首页规则行悬停无下划线，点按只定位规则，开关动作只在合成环境验证。
- [ ] **首次使用**　在全新临时配置和「开发调试 → 首次安装」中核对四个入口的间距。按容器宽度分别检查 239、240、459、460、549、550 px。真实首页仍保留网络状态，预览不发起认证、打开外链或写配置。配置读取失败不显示添加引导。
- [ ] **更新与定位**　开发版启动演示可从顶部绿色卡片前往设置，目标高亮约 2 秒，设置页顺序不变。手动预览仅展示。正式版本用本节后文的本地模拟构建复测，无保存且无同步时出现推荐，已有非归档账号开启其中一项时隐藏。正文可离线阅读，点关闭或 Esc 后不追加弹窗。

记录操作系统、运行端、物理分辨率、系统缩放、主题和结果。自动化与实体设备分开记录，缺少的物理屏幕、手机或跨屏条件标为 `live_unverified`。截图仅使用合成数据。

### BL-037 在线设备与首页状态

[第一阶段 R1](2026-12-17-windows-acceptance.md#首页状态未刷新)在 `9b655645` 复现。[第二阶段 D5 与 W5](2026-12-17-windows-phase2-acceptance.md#bl-037)在 `56ede555` 上均通过，返回首页首次观察即为离线，独立 CLI 一致。后续候选仍应分别记录 GUI 和独立 WebUI 的结果。首页的「注销」走另一条路径，不能代替设备页验证。

按[浏览器专项](#浏览器专项)准备环境后，在仓库根目录运行。以下测试使用模拟网关、隔离临时配置及本地构建的前端，不需要校园网账号。

```sh
go test -count=1 -v -run '^Test(SessionsKickReportsCompletedRemovalsOnError|StatusProbeWindowOnlyTagsSSE)$' ./internal/webui
npm --prefix web run test:browser -- device-status.spec.mjs
```

- [ ] **离线复查**　列表回读阻塞或失败时，首页仍能更新。批量部分成功时只复查一次网关，不重发下线操作或自动重试认证。全部失败时保留原有错误，不据此推断离线。网关不可达或探测失败时不再显示旧的在线读数。
- [ ] **离线时序**　下线期间切换配置、探测期间重新上线，延迟返回的旧结果及本窗口的重复推送均不能覆盖新状态。其他窗口和托盘仍能接收状态事件。
- [ ] **独立测试终端**　仅在获准断网且可恢复的隔离测试机上，从「在线设备」下线该测试机，返回首页，先观察自动更新，再用独立 CLI 只读核对同一出口。复查前不点「刷新状态」，不重启应用。自动重连若已另行恢复连接，按最新网关结果判断，重新记录观察条件。
- [ ] **备用设备**　另选获准操作的备用设备，确认下线目标，再核对备用设备离线且测试机首页与同出口 CLI 均仍在线。不要为验收断开日常使用的连接、切换真实账号或操作其他人的设备。

记录候选 SHA、运行端、操作成功数、返回首页后的首次显示、自动更新耗时和独立核对结果。只记录脱敏结论。缺少授权、独立终端或备用设备时，对应项保留 `live_unverified`。

## 5. 第三轮集中修复必测项

依次记录每项的环境、期望与实际结果。真实网络和未具备的端侧条件保持 `live_unverified`。仅使用取得授权的测试环境，禁止为验证主动断开本机当前连接或切换账号。

### 第五批专项

先在 Windows amd64 普通用户可写的目录中运行独立 WebUI，使用第 3 节为其分配的全新配置路径。不要改动真实安装目录、配置权限或现有账号。

- [ ] **BL-033　应用内更新能力**　进入 WebUI 后打开浏览器开发者工具的「网络」面板并刷新页面。在 `GET /api/v1/system/info` 的响应中查看 `data`。受支持的便携版应返回 `can_self_update=true`、`update_method=in_place`，不再报告 `install_dir_not_writable`。开发版不显示安装按钮属于预期。只读核对即可，**不执行真实更新**。
- [ ] **BL-033　限制与清理**　对照以下表格。检测后不应残留 `.ipgw-writecheck-*` 文件。无法在真机复现的情况可先跑本节离线测试，单独记录真机覆盖情况。
- [ ] **BL-034　设置与安全**　在「目录、运行环境与备份」核对徽章。尚未初始化显示灰色，可写显示绿色，权限异常或不可写显示红色。启动流程可能已经创建目录，此时直接显示绿色正常。检查安装目录可写性不应改变配置目录权限。
- [ ] **BL-035　历史分页**　在固定窗口宽度下先翻过第 9、99 页，再用筛选把总页数从三位数缩到两位、一位并清除筛选。1～999 页期间两个按钮横向位置应保持不变。1000 页起允许页码扩宽。用 320、360、390 px 窄屏确认两个按钮和页码始终同排、页面无横向溢出。流量对比有多页时也应保持同排。数据不足时用组件测试覆盖页数边界。

| BL-033 对照环境 | `can_self_update` | `update_method` |
|---|---|---|
| 受支持的普通可写便携目录 | `true` | `in_place` |
| 受支持的便携版所在目录不可写 | `false` | `manual` |
| Docker | `false` | `docker` |
| Linux 由系统包管理器管理 | `false` | `deb` 或 `rpm` |

在仓库根目录可单独复跑以下检查。更新测试只替换临时文件，涵盖 Windows 继承权限目录、缺失目录、macOS 模拟应用包和平台限制。前端测试包括徽章状态与分页位数变化。

```sh
go test ./internal/webui -count=1 -run 'Test(SelfUpdate|DetectSelfUpdate|ColdConfigPaths|ExistingInheritedDirectory)'
npm --prefix web test
```

### 前四批联合回归

| 场景 | 操作与通过条件 |
|---|---|
| Windows 首次运行 | GUI、WebUI、CLI 使用三个不存在的目录。首次保存、退出重开均成功。用独立测试目录模拟不安全权限，出现「查看修复步骤」「重新检查」，只读探测不建目录，原文件与权限不变。[恢复指引](../reference/webui.md#windows-目录恢复) |
| 旧版升级 | 从 0.1.19-beta 的隔离账号、授权及历史升级，核对原默认项、启用状态和记录数。无变化的授权不需重做。回退使用独立副本，已读版本不降低 |
| 更新窗口 | 关闭开发演示并重启验证偏好。分别预览首装、升级和账单卡片。按[收尾专项](#收尾专项)模拟 `ui-v0.2.0-beta` 构建独立测试副本，禁止打标。离线检查首次空配置静默、旧用户完整更新、无版本但有数据时显示「本版新内容」。并开窗口仅一个弹出，关闭未确认页面等待 45 秒可重领。确认后重启不再弹出，托盘和 Mini 不消耗机会 |
| 凭据与账号 | 分别验证系统钥匙串、受限文件、环境变量、每次输入。勾选复用引用前核对用途。两个配置共用引用时轮换一个，另一个仍可用。首个普通账号默认，新增保留，删除可指定接替或留空。扫码和短信先确认目标，已在线未验证不保存 |
| 官方入口 | 桌面在系统浏览器打开，WebUI 在访问者的新标签页打开，均无额外参数。复制地址后与官方入口比对。独立 WebUI 的钥匙串限制指向同账号同步配置 |
| ZIP 互导 | 两个独立窗口各取得不同的真实套餐快照并导出 ZIP。启用保存后导入本窗口包应识别为重复，另一窗口包只增加不同记录。复测旧版含 G、M 等单位的 ZIP，字节和显示精度不变。不要向反馈报告附加归档 |
| 同步补齐 | 先关同步保留历史，再开启。默认最多 5 页，折叠图表仍能识别部分记录。重新关闭再开并明确勾选补齐，只扩展已选分页类别。手动拉取期间先等待。验证中断、换来源、撤销与重启均不会自动重复全量拉取，可从最近同步手动继续 |
| 端侧兼容 | Linux SSH 测试 CLI 保活与 UI 同出口互斥、断网恢复。手机、深浅色及高 DPI 检查日期范围、禁用菜单、热力图横滑、首次引导、翻过第 9 页和第 99 页时按钮位置，以及同步配置名截断 |

本轮前四批也可用合成数据快速核对，覆盖旧 ZIP 与双窗口去重、账号默认项、凭据轮换、首次补齐中断、离线更新说明和多窗口展示。

```sh
go test ./internal/config ./internal/webui -count=1 -run 'Test(SharedKeyringRotation|SnapshotAliasRoundTrip|TwoWindowPackageArchives|HelpDestinations|DeleteDefaultSuccessor|ProfileIndependentFileAndDefaults|SingleUseHistoryBackfill|BackfillCanceledDuringAuthentication|BundledIntroduction|NewInstallationBillingCard|InvalidStateCannotConsumeIntro)$'
```

## 6. 反馈模板

按编号或场景每项填一行，注明使用真机还是模拟数据。BL-022 请按单端、全新目录并发、旧锁并发、三子进程、实机同启分别报告。注明是否启用 race、通过数/总轮数、失败入口及阶段（目录校验、锁创建、旧锁恢复、首次写入或重读）。BL-033 只需反馈运行方式、更新能力、更新方式及禁用原因，避免粘贴完整系统信息。未实测的现网项目标为 `live_unverified`。只记录凭据来源类型，隐藏账号、IP、路径和金额。请勿附原始日志、配置、账单、ZIP、认证响应或未经遮盖的截图。

| 提交号 | 系统 / 架构 | 入口与场景 | 预期 | 脱敏结果 / 退出码 | 结论 |
|---|---|---|---|---|---|
| | | | | | 通过 / 失败 / live_unverified |
