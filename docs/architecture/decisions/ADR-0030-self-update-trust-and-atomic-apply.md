---
plan_id: IPGW-META-1X
revision: 2026-12-02
---

# ADR-0030：1.x 安全内置自更新信任模型与双布局原子替换

- 状态：`accepted`
- 关联规范：[安全边界](../../architecture/security.md#sec-update-001客户端内置自更新边界)、[离线安装规范](../../operations/offline-install.md)、[CLI 参考](../../reference/cli.md)

## 背景

`v1.0` 期间因旧版自更新缺少完整性校验、大小限制与原子回滚，`SEC-UPDATE-001` 与 `MIG-UPDATE-001` 暂时冻结了内置自更新。随着 `v1.0`–`v1.4` 建立了标准化 GitHub Releases 原子发布包（六平台归档 + 顶层 `SHA256SUMS` + 内部 `SHA256SUMS` + `bundle-manifest.json` + 事务离线安装器 `install.sh` / `install.ps1`），用户需要一条简单且安全的命令行升级入口（`ipgw-meta update` / `ipgw-legacy update`）。

## 决策

1. **显式命令入口**：
   - `ipgw-meta update [--check] [-y|--yes] [--json]` 与 `ipgw-legacy update [--check] [-y|--yes] [--json]` 共用 `internal/updater` 安全引擎。
   - `update` 永不读取 `config.yaml`、profile、keyring、环境变量凭据或校园网状态。
   - 非 TTY 或 `--json` 执行实际更新（非 `--check`）强制要求 `-y`/`--yes`；TTY 未带 `-y` 时在 `stderr` 交互确认，拒绝返回退出码 `130`。
2. **1.x 信任与校验模型**：
   - 仅允许 **HTTPS + 系统 PKI** 访问固定官方 GitHub 域名（`api.github.com`、`github.com` 与 `*.githubusercontent.com`），禁止 `InsecureSkipVerify` 与 HTTP 降级；允许使用 `http.ProxyFromEnvironment` 以便校园网用户经代理访问 GitHub。
   - 严格限制下载与解包大小（元信息 `<= 1 MiB`、`SHA256SUMS <= 64 KiB`、归档 `1..100 MiB`、单文件 `<= 64 MiB`、总解包 `<= 100 MiB`、成员数 `<= 32`）。
   - 全链校验：外层 `SHA256SUMS` → 私有临时目录（`0700`）有界解包（拒绝 `..`/绝对路径/symlink/多余成员）→ 内部 `SHA256SUMS` → 规范 `bundle-manifest.json`（校验版本号、平台、三入口大小与 SHA-256）。
3. **双布局原子替换与回滚**：
   - **官方安装器布局**（`<install-root>/versions/<ver>/` + `<install-root>/active`）。通过 Windows 硬链接或 Unix 符号链接确认安装和三个入口的归属，核对原安装目录后下载并校验同一 Release 的安装脚本，以离线模式传入两处已确认的目录。缺少脚本、归属不明或写入权限不足均中止，避免将受管安装当成独立目录覆盖。写入权限在下载前检查，应用前由安装器再次检查，失败时重新核对目录权限以区分权限问题和其他安装失败。安装器启动后失败，或独立目录未能完整回滚时，视为状态未确认，不声称原版本未改动。更新器不自动提权，也不修改目录权限。Unix 使用 Bash 执行事务安装器。
   - **手动裸二进制目录**：在同目录同卷创建临时文件，先将既有入口重命名为 `.old.<nonce>`（兼容 Windows 运行中 `.exe` 改名），再原子重命名新入口到位；任意一步失败时逆序恢复所有 `.old.<nonce>` 备份。

## 后果

- 解冻 `SEC-UPDATE-001` 与 `MIG-UPDATE-001`，在 1.x 中提供安全、跨平台、支持失败回滚的自更新能力。
- 未来若引入独立离线公钥签名（如 Ed25519 / minisign），可在同一校验链之前叠加验签层而不破坏 CLI 契约。
