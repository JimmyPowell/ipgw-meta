# IPGW-Meta Agent 导航

本仓库是东北大学校园网认证 Go SDK、跨平台命令行客户端（`ipgw` / `ipgw-meta` / `ipgw-legacy`）、桌面端 / 无头 WebUI（`ipgw-gui` / `ipgw-web`）以及官方网站（`site/` -> `https://ipgw-meta.unbalancedcat.cn`）的统一仓库，产品规范位于 [`docs/`](docs/README.md)。

## 强制安全与协议约束

- 不把密码、手机号、验证码、Cookie、CAS ticket、TGT、LT、原始认证响应或带查询参数的认证 URL 写入仓库、测试、官网模拟数据或日志。
- `site/` 官网中的交互式软件模拟器、示例截图、文档与更新日志必须使用 100% 虚构/脱敏数据（如示例学号 `20260001`、RFC1918 示例 IP `10.10.x.x`），严禁混入真实账号、真实 IP、BSSID 或有效凭据。
- 不以 HTTP 发送任何凭据、Cookie 或 ticket，不禁用 TLS 验证（禁止 `InsecureSkipVerify`），不加入不安全降级开关。
- 不把“公网可访问”当作目标账号登录成功；成功判据以 [`PROTO-LOGIN-001`](docs/architecture/protocol-correctness.md#proto-login-001登录成功不变量) 为准（网关业务成功 + 最终在线 + 最终用户名精确匹配）。
- 修改公共 SDK、CLI、JSON、退出码或配置契约时，同步更新对应 `docs/` 文档与测试；发布新版本（`v1.x` / `ui-v*`）或变更用户安装方式时，同步更新 `site/` 的下载指引、FAQ 或更新日志。

## 待办池与发版前检查

- 非紧急的小问题、优化项与技术债统一记录在 [`docs/upgrade/backlog.md`](docs/upgrade/backlog.md)，默认采取“攒一攒、随后续版本合并处理”的策略，不为单个小改动频繁发版。
- 每次准备修改代码、准备发布新版本（`v1.x` / `ui-v*`）前，或用户单独询问时，主动查阅 [`docs/upgrade/backlog.md`](docs/upgrade/backlog.md)，列出当前 `待处理` / `搁置` 的相关条目，由用户决定本次是否一并处理、继续搁置或放弃；处理完成后同步更新对应条目状态。

## 官网文档与版本

- 操作指南独立撰写，页首的适用版本、来源和示例按已发布标签复核。技术参考提取流程见[官网运维手册](docs/operations/website.md#同步发行版手册)。主线未发布功能不提前写入站内手册。
- 客户端日志分为 [UI](site/src/content/docs/changelog/ui.md) 和 [CLI](site/src/content/docs/changelog/cli.md)。[官网日志](site/src/content/docs/changelog/site.md)按北京时间的 ISO 周年与周次编号。开发预览、仅同步下载版本、重试和重新部署不升版。官网不单独打标签。
- 修改来源、入口或接口时同步检查命令、参数、HTTP 操作、SSE、错误码与示例，维护站内链接和旧书签。切换软件版本须先核对发行包和镜像，保留现有部署条件。

## 开发与验证命令

```bash
go test ./...
go test -race ./...
go vet ./...
make all
```

官网（`site/` 初始化后）：

```bash
npm --prefix site run contracts:verify
npm --prefix site run typecheck
npm --prefix site run build
```

## 文档入口

- 架构：[`docs/architecture/overview.md`](docs/architecture/overview.md)
- 协议正确性：[`docs/architecture/protocol-correctness.md`](docs/architecture/protocol-correctness.md)
- 安全边界：[`docs/architecture/security.md`](docs/architecture/security.md)
- CLI / SDK / JSON / WebUI：[`docs/reference/`](docs/reference/)
- 认证能力：[`docs/compatibility/auth-capabilities.md`](docs/compatibility/auth-capabilities.md)
- 配置迁移 / 离线安装 / 发布 / 官网运维：[`docs/operations/`](docs/operations/)
- 官网架构与 Codex 协作手册：[`docs/operations/website.md`](docs/operations/website.md)
- 1.x 后续功能矩阵、路线图与待办池：[`docs/upgrade/migration-matrix.md`](docs/upgrade/migration-matrix.md) · [`docs/upgrade/roadmap.md`](docs/upgrade/roadmap.md) · [`docs/upgrade/backlog.md`](docs/upgrade/backlog.md)
