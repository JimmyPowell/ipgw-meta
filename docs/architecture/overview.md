---
plan_id: IPGW-META-V1
revision: 2026-12-21
---

# 总体架构

## ARCH-BOUNDARY-001：产品边界

IPGW-Meta 在单仓库中维护两个 Go module。根 module `github.com/UnbalancedCat/ipgw-meta` 包含公共 `ipgw` SDK、CLI、共享应用层以及 `cmd/ipgw-web` 与 `internal/webui/`。`desktop/` 是独立的 Go module `github.com/UnbalancedCat/ipgw-meta/desktop`，Wails v3 桌面壳复用根 module 的应用层与 WebUI 后端。

```text
ipgw ──> ipgw-meta / ipgw-legacy ───────┐
ipgw-web / desktop ──> internal/webui ─┴─> internal/app ─> ipgw SDK ─> CAS / Srun / Dashboard
                                                └─> 配置与凭据托管
```

- `ipgw-legacy`：1.x 兼容旧工作流，无参数保持旧登录语义。
- `ipgw-meta`：新命令；无参数只执行只读 status/help。
- `ipgw`：处理模式查询、设置和帮助，其余命令按模式分发给对应入口。分发器不处理网络或凭据。
- 三个 CLI 入口作为同一个原子发布包安装和回滚。`ipgw-meta` 和 `ipgw-legacy` 共用应用服务、SDK 和 CLI renderer。

## ARCH-MODE-001：模式选择

优先级从高到低为 `--mode`、`IPGW_MODE`、`launcher.yaml` 和安装批次默认值。安装器保留已保存的选择。首次创建配置时，检测到已有安装则选择 `legacy`，全新安装选择 `meta`。`legacy` 最早在 2.0 移除。

终端先按 `PATH` 找到 `ipgw`，再由该程序选择模式。安装器在提交后检查入口顺序，发现遮蔽时[提示用户调整路径](../operations/offline-install.md#从-v01x-升级后仍显示旧版本)。[模式帮助](../reference/cli.md#分发模式与帮助)由分发器直接处理。

## ARCH-SDK-001：职责划分

SDK 是无配置文件、无 profile、无 keyring 决策的状态无关协议库。应用层负责：

- profile 和配置迁移；
- credential provider 选择；
- TTY/JSON 呈现；
- 三入口兼容与退出码；
- launcher 和协议缓存的持久化位置。

协议内部边界为 CAS、Srun 和 Dashboard。CLI 原子包保持纯 Go、零 CGO、无图形依赖。无头 WebUI 与桌面壳共用 `internal/webui/` 的 API 和保活服务，通过 `ui-v*` 独立发布。非 Go 客户端可使用稳定 JSON CLI 或 `ipgw-web` HTTP/SSE API。见 [ADR-0031](decisions/ADR-0031-webui-desktop-and-keepalive.md)。

## ARCH-CONCURRENCY-001：生命周期

`NewClient` 不访问网络。Client 只读操作并发安全，`Login`/`Logout` 在同一个 Client 内串行；每次认证使用独立 Cookie Jar 和 redirect policy，不能修改调用者传入的 Transport 或共享 Client。

相关决策见 [ADR 索引](decisions/README.md)。

## GUI 和 WebUI 的页面及历史读取

[App](../../web/src/App.tsx) 根据鉴权和窗口模式选择入口。[窗口控制器](../../web/src/app/useApplication.ts) 保有页面间共享的状态、会话、事件流和操作，页面通过 [ActivePage](../../web/src/app/ActivePage.tsx) 装载。按需模块只缓存已加载的组件与进行中的加载请求，失败时丢弃请求。历史明细缓存受登录状态、配置、账号、存储和数据版本限制。生产资源通过同一 `go:embed` 目录交付。

[历史查询](../../internal/webui/history_api.go) 在一个读取事务中核对目标账号的存储策略并查询数据。账号列表仍完整汇总。调度、写入和存储恢复独立运行。[同步调度](../../internal/webui/history_sync.go) 仅在全量检查完成且等待版本未变化时清除待重查标记。单账号检查和并发到达的新等待都不能清掉其他任务的重查机会。

本轮保留根模块与桌面模块。SQLite 没有进入 SDK、CLI 的构建依赖，拆分对使用方和发布链的影响见[单账号读取对照](../operations/history-read-benchmarks.md#模块边界)。
