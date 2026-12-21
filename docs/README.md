# IPGW-Meta 文档中心

第一次使用可从[项目首页](../README.md)选择版本，也可在[官网](https://ipgw-meta.unbalancedcat.cn/)体验使用虚构数据的桌面端、移动 WebUI 和命令行。桌面和 WebUI 使用 `ui-v*` 标签，CLI 和 Go SDK 使用 `v*` 标签。具体版本及下载文件请查看[发布列表](https://github.com/UnbalancedCat/ipgw-meta/releases)。

本版手册对应 CLI / SDK `v1.9.6` 和 `ui-v0.2.3-beta`，UI 内置同版内核。升级后仍显示旧版时先[核对命令路径](operations/offline-install.md#从-v01x-升级后仍显示旧版本)，再用 [`ipgw help mode`](reference/cli.md#分发模式与帮助)查看分发模式说明。手机访问 WebUI 时可在[底栏拖动切换分组](reference/webui.md#手机导航)。

## 安装与升级

- [桌面客户端与 WebUI 安装、校验与升级须知](operations/ui-install.md)
- [Docker Hub 部署手册](dockerhub.md)
- [离线安装规范](operations/offline-install.md) · [升级后仍运行旧版](operations/offline-install.md#从-v01x-升级后仍显示旧版本)
- [配置迁移手册](operations/config-migration.md)

## 使用指南

- [桌面与 WebUI 界面预览](reference/webui.md#界面一览) · [首次登录和凭据保存](reference/webui.md#首次使用和凭据保存) · [自动重连与暂停](reference/webui.md#自动重连与暂停) · [套餐与账单](reference/webui.md#套餐与账单)
- [CLI 参考](reference/cli.md) · [查看与切换分发模式](reference/cli.md#分发模式与帮助)
- [无 GUI / 无人值守认证手册](runbooks/headless-auth.md)
- [Clash / Mihomo TUN 与 Fake-IP 排障](runbooks/tun-troubleshooting.md)

## 开发参考

官网按发行版提供[命令行手册](https://ipgw-meta.unbalancedcat.cn/cli/overview/)、[Go SDK](https://ipgw-meta.unbalancedcat.cn/developer/sdk/)、[CLI JSON](https://ipgw-meta.unbalancedcat.cn/developer/json/)、[HTTP API](https://ipgw-meta.unbalancedcat.cn/developer/http/) 和 [SSE](https://ipgw-meta.unbalancedcat.cn/developer/events/)。仓库内的文档可包含尚未发布的主线变化。

- [Go SDK 参考](reference/go-sdk.md)
- [JSON CLI 参考](reference/json-cli.md) · [分发器帮助输出](reference/json-cli.md#分发器帮助)
- [WebUI 与桌面端参考](reference/webui.md)
- [总体架构](architecture/overview.md)
- [协议正确性](architecture/protocol-correctness.md)
- [安全边界](architecture/security.md)
- [架构决策记录（ADR）](architecture/decisions/README.md)
- [认证能力矩阵](compatibility/auth-capabilities.md)
- [功能与兼容迁移矩阵（v1 / 1.x）](upgrade/migration-matrix.md)
- [外部方案调研：官方 `ipgw-key` 与 `Neboer/ipgw-py-manager`](research/2026-11-30-ipgw-key-and-python-client-survey.md)
- [官方 CAS 匿名协议调研：智慧东大 App 扫码与短信登录](research/2026-12-02-neu-app-qr-and-sms-survey.md)

## 维护与验收

- [官网开发、演示与发布检查](operations/website.md) · [移动导航回归](operations/website.md#移动导航回归)
- [开发路线图](upgrade/roadmap.md) · [实施状态](upgrade/status.md) · [待办池与发版前检查](upgrade/backlog.md)
- [发布手册](operations/release.md) · [独立 WebUI 构建信息](operations/release.md#独立-webui-构建信息) · [内部版本记录](upgrade/internal-versions.md) · [历史查询基准](operations/history-read-benchmarks.md)
- [cli-dev 异机构建与验收（CLI / SDK、GUI、WebUI）](operations/cli-dev-testing.md)
- [v1.9 CLI 换机验收清单](operations/v1.9-cli-verification.md) · [v1.9.6 与 ui-v0.2.3-beta 联合验收](operations/v1.9-cli-verification.md#release-196)
- Windows 实机报告 · [第一阶段 `9b655645`](operations/2026-12-17-windows-acceptance.md) · [第二阶段 `56ede555`](operations/2026-12-17-windows-phase2-acceptance.md) · [本机最终验收 `f00a82ff` 与 W06 方案](operations/2026-12-17-windows-final-acceptance.md)
- [BL-022 跨权限锁复用补测与发布建议（2026-12-18）](operations/2026-12-18-windows-bl022-acceptance.md)
- [BL-054 日期选择器紧凑布局与智能定位（Windows 本机验收通过，2026-12-19）](operations/2026-12-18-bl054-date-picker.md)
- [校园网现网验收清单（`v1.3.0` 历史清单）](operations/daytime-verification-checklist.md)
