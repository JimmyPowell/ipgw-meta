# 发布操作手册

本文档说明 IPGW-Meta 的自动化验证、打包与发布流程。

## 自动化门禁（CI）

每个 PR 以及推送到 `cli-dev`、`main` 的提交都运行 `.github/workflows/ci.yml` 与 `.github/workflows/native-install.yml`。

```text
go test ./...        (Linux / Windows / macOS)
go test -race ./...  (Linux)
go vet ./...
actionlint
gitleaks             (规则自检 + 全历史秘密扫描)
make all             (六平台三入口交叉编译)
native-install       (六平台原生安装与回滚覆盖：三平台完整套件 + 三平台 smoke)
```

### 双版本发布顺序

本轮 `v1.9.6` 与 `ui-v0.2.3-beta` 由维护者确认在[发布后补验校园网](v1.9-cli-verification.md#release-196)。其他版本按下列常规流程执行。

1. 复查[待办池](../upgrade/backlog.md)、[升级须知](ui-install.md#升级须知)和[联合验收清单](v1.9-cli-verification.md#6-联合发版必验项)。区分开发版、测试构建与正式标签。保留每项证据对应的提交和平台。
2. 从 `cli-dev` 发版时，等待该分支的 CI 与原生安装通过，再创建到 `main` 的草稿 PR。使用主线集成分支时，在草稿 PR 上检查同一批任务。涉及 GUI、WebUI、镜像及 Docker Hub 说明的变动还需通过前端测试、跨平台打包、双架构构建、源码镜像检查及说明校验。PR 上的发布任务应跳过。
3. 复核差异并转为可审阅状态。满足分支保护后压缩合并，保留开发分支。比对已验收分支与合并提交的 Git 文件树，核对 `main` 检查，以及说明文件变更时的 Docker Hub 同步结果。
4. 在同一个通过验收的主线提交上，依次签名发布 CLI 和 UI。先确认 CLI 标签 CI 和 Release 成功，再下载验证六个归档、内部清单、两个安装脚本及校验和。通过后才能推 UI 标签。
5. 对照[选包表](ui-install.md#选包与校验)检查 UI 预发布标记、八个程序包、安装脚本、校验和与内置内核。回读 Windows 两个 EXE 的版本与图标、GUI 的 DPI 清单。核对 GHCR 和已启用的 Docker Hub 的精确版本、`beta` 与 `sha-<7位提交>`，确认双架构、内核版本、仓库说明及 `latest` 未变。
6. 资产验齐后单独提交[官网同步 PR](website.md#更新发布版本)。按公开标签更新手册、下载清单、演示、截图及日志，检查通过后合入主线。核对实际生产部署、正式域名清单、下载与安装指令、搜索、演示和旧链接。

首次推送标签前，修复变更要重新接受相应检查。首次推送后只可重跑明确不会重复发布的临时失败检查。需要改代码、补换已公开资产或重复发布时停止后续步骤，保留标签和已有资产，向维护者报告。

## CLI / SDK 发布包

通过 `make package`（调用 `scripts/release.sh`）生成六平台发布包，每个目标平台归档包含版本一致的：

- `ipgw`（模式分发器）
- `ipgw-meta`（现代 CLI）
- `ipgw-legacy`（1.x 兼容 CLI）
- `LICENSE`、`bundle-manifest.json` 与内部 `SHA256SUMS`

同时在 `release/` 根目录产出 `install.sh`、`install.ps1` 与顶层 `SHA256SUMS`。内外两份校验清单均对原始文件字节计算 SHA-256，摘要与文件名之间固定为两个空格，以兼容 Git Bash 与 Linux 构建环境。安装器在离线核验 SHA-256 后原子切换 `active` 指向，失败自动回滚。

## CLI / SDK 发布步骤

下列为常规流程。对应版本的现网记录与验收安排见[联合清单](v1.9-cli-verification.md)。

在隔离目录中分别让旧版和新版 `ipgw` 排在 `PATH` 首位。核对旧版优先时安装成功并报告实际命中的程序和预期入口，新版优先时无误报。保留原配置，按[升级排障步骤](offline-install.md#从-v01x-升级后仍显示旧版本)确认三入口版本。分别在 `meta` 和 `legacy` 下核对顶层帮助、`ipgw help mode`、`ipgw mode --help` 与 [JSON 输出](../reference/json-cli.md#分发器帮助)。

1. 确保变更已通过 PR 合入受保护的 `main`，且 CI 与原生安装检查全部通过。
2. 维护者在校园网环境对拟发布提交复核有线和 Wi-Fi 的登录、查询、注销、网关 QR、Gateway Key、网关主动短信及 `:8800` 密码主路径。留存提交或构建、平台、网络、方法、时间、脱敏结果与身份匹配记录。记录格式可参考 [v1.3.0 历史现网验收清单](daytime-verification-checklist.md)。
3. 维护者为 `main` 上通过验证的提交创建并推送带签名的版本 tag，以已发布的 `v1.8.2` 为语法示例，勿重建已有标签。

```bash
git tag -s v1.8.2 -m "Release v1.8.2"
git push origin v1.8.2
```

4. `.github/workflows/release.yml` 监听 `v*` tag 自动执行测试、静态检查、六平台打包、校验 `SHA256SUMS`，并发布 GitHub Release（附带全部归档、安装脚本与校验和）。
5. 发版文稿随候选提交审阅。每个 CLI 标签独立使用 `.github/release-notes/<标签>.md`，见本轮 [v1.9.6 文稿](../../.github/release-notes/v1.9.6.md)。工作流只读取与标签同名的文稿，缺失或空文件时停止。新装与升级的默认模式、凭据重绑及认证限制见[配置迁移](config-migration.md)和[认证能力矩阵](../compatibility/auth-capabilities.md)。

## UI 与 Docker 发布

仅发布 UI 补丁时，从最新主线建立集成分支，复查 UI、内核版本和[官网发布条件](website.md)。例如 `ui-v0.2.2-beta` 沿用 `v1.9.5` 内核，只需发布 UI 标签。合并前检查客户端、文档配图、演示与下载清单。合入主线后，官网会等待同一标签和提交的安装包、校验和及双架构镜像验齐，再整体切换。

官网换域名时，核对桌面端打开的地址、WebUI 链接、「复制网址」和 GitHub About 的 Website 都指向 [IPGW-Meta 官网](https://ipgw-meta.unbalancedcat.cn/)。从 `ui-v0.2.1-beta` 的旧地址访问，按[旧域名兼容](website.md#旧域名兼容)复核 301 跳转和深链。官网演示内点击入口应只显示「已在官网」。

应用版本来自 `ui-v*` 标签。GUI、独立 WebUI 与 Docker 共用 `internal/webui/version.go` 的内核版本值，内核变更时单独维护该值。自行构建默认显示源码构建标记，有 Git 构建信息时附短提交号。

- **GitHub Release `ui-v*`**。`.github/workflows/release-gui.yml` 共用一份构建后的前端，打包桌面 GUI、独立 `ipgw-web`、UI 安装脚本及 `SHA256SUMS`。带预发布后缀的 tag 发布为 GitHub prerelease，例如 [`ui-v0.1.16-beta`](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/ui-v0.1.16-beta)。
- **Docker `linux/amd64` / `linux/arm64`**。`.github/workflows/release-web-docker.yml` 在 `ui-v*` tag 推送时构建镜像，并发布到 GHCR `ghcr.io/unbalancedcat/ipgw-meta/ipgw-web` 及已配置发布凭据时的 Docker Hub `unbalancedcat/ipgw-meta`。预发布 tag 去掉 `ui-v` 前缀后用作固定镜像 tag（例如 `0.1.16-beta`），同时更新 `beta`。正式发布更新完整版本、次版本和 `latest`。镜像还带有 `sha-<短提交>`，无发布 tag 的手动构建使用 `edge`。手动重发时应选择与输入 `release_tag` 对应的运行 ref。见 [Docker 部署说明](../dockerhub.md)。

### 独立 WebUI 构建信息

[UI 构建工作流](../../.github/workflows/release-gui.yml)在 `RUNNER_TEMP` 下创建独立的暂存和归档目录，避免上一平台的产物进入下一次 Go 构建的工作区状态。上传步骤读取本次生成的归档目录。

对 Linux amd64、Linux arm64、macOS arm64 和 Windows amd64 的 `ipgw-web` 逐个运行 `go version -m`。`vcs.revision` 必须等于 `git rev-parse "${GITHUB_SHA}^{commit}"` 的结果，且 `vcs.modified=false`。任一项不符立即中止。复核已下载的归档时，用标签所指提交比对。`ui-v0.2.2-beta` 既有包的标记差异见 [BL-058](../upgrade/backlog.md#bl-058-连续打包导致后续平台的-go-构建信息误标-vcsmodifiedtrue)。

## UI 发布前离线校验

更新 `web/src/release-notes.md`，按新增、改进、修复排列 4～6 条短句。每行形如 `- **新增** 功能说明`。末尾空一行，附内核版本及必要的升级提醒。客户端直接内置，GitHub 按类型分组，同一条变化只维护一次。模板中的 `changelog-start` 与 `changelog-end` 必须唯一，安装、升级和版本对比链接放在标记之外。每轮核对对比起点、正式 UI 目标、内核版本和 Docker 断言。

```sh
python -B -m unittest discover -s scripts -p 'test_*.py'
python -X utf8 scripts/render-ui-notes.py ui-v0.2.3-beta
```

按[收尾专项](cli-dev-testing.md#收尾专项)构建并回读 Windows 两个 EXE。无标签构建使用 `dev`，发布构建使用实际 UI 标签。GitHub Release 的预发布判断先去掉 `ui-v` 前缀。Docker 工作流在 UI 标签推送时独立执行，发布前应在 PR 完成镜像构建与版本检查。手动触发 Docker 工作流可能推送镜像，离线验收请勿触发。
