---
title: WebUI HTTP API
description: 按用途查找接口、请求和响应字段，区分公开入口、通用功能与客户端内部操作。
tableOfContents:
  maxHeadingLevel: 2
---

这是客户端与自身 WebUI 服务之间的接口。集成时请固定 UI 版本。长期脚本优先选 [CLI JSON](/developer/json/) 或 [Go SDK](/developer/sdk/)。以下仅作离线说明，官网不会访问你的实例。

## 调用约定

所有路径都包含 `/api/v1`。先读取 `GET /api/v1/auth/status`，仅在受信任的本机应用或 HTTPS 管理界面完成授权。除健康检查与鉴权入口外，均受服务访问策略保护。管理员会话和校园网登录状态独立。

- **通用**适用于桌面和独立 WebUI，具体写入能力以当前部署返回值为准。**桌面**需要原生窗口或系统集成。
- **内部**用于多步交互、授权或界面协调，不能假定跨版本稳定。**兼容**为旧客户端保留。
- 查询参数放在 URL，其他输入默认使用 JSON 正文。账号选项为 `profile`、`bind_ip` 和 `automatic`。分页 `page` 从 1 开始。登录材料只交给可信原生界面处理，切勿拼接到地址或输出日志。
- 历史操作共享 `X-History-Window` 窗口标识，`account` 来自当前窗口的账号列表。更改策略前先读取 `revision`。收到 409 先重新读取，避免覆盖并发修改。

## 读懂响应

普通成功响应的结果在 `data`。例如 `GET /api/v1/status` 查询成功，即使网关会话离线也可以返回 HTTP 200。下面是虚构示例。

```json
{"ok":true,"data":{"network":"reachable","session":"offline","observed_at":"2026-12-01T00:00:00Z"}}
```

失败示例为 HTTP 400。先检查输入，避免自动重试写入。错误对象可能省略 `retryable`，请结合[错误处理](/developer/errors/)判断。流和文件下载使用各自的响应格式。

```json
{"ok":false,"error":{"code":"invalid_argument","message":"参数不完整"}}
```

下列各项列出用途、主要输入和成功时的关键字段。重连快照与 `GET /api/v1/keepalive` 一致，日志快照与 `GET /api/v1/logs` 一致。事件流请查 [SSE 实时事件](/developer/events/)。

## 健康检查与管理会话

### GET /api/v1/health

**公开** · 确认服务可响应

- 输入　无
- 返回　`status`、`version`，不代表校园网在线

### GET /api/v1/auth/status

**公开** · 检查访问要求

- 输入　无
- 返回　`auth_required`、`authenticated`、`desktop_mode`、`secure_credential_transport`、`version`、`core_version`

### POST /api/v1/auth/session

**鉴权** · 由管理界面建立会话

- 输入　`token`，仅限可信 HTTPS
- 返回　`authenticated`，失败停止并检查管理员设置

### DELETE /api/v1/auth/session

**鉴权** · 退出管理界面

- 输入　无
- 返回　`authenticated` 为 `false`，不会注销校园网

### GET /api/v1/events

**通用** · 订阅状态

- 输入　保持连接
- 返回　`text/event-stream`，见实时事件

### GET /api/v1/activities

**通用** · 查看近期操作

- 输入　无
- 返回　`activities` 数组，含 `action`、`outcome`、`timestamp`

## 网关登录与注销

### GET /api/v1/status

**通用** · 只读探测当前出口

- 输入　查询 `profile`、`bind_ip` 可选
- 返回　`network`、`session`、`observed_at`，可含 `local_network`

### POST /api/v1/login

**通用** · 按选定账号登录

- 输入　`profile`、`method`，可选 `bind_ip`、`expected_username`、`qr_provider`、`force_refresh`、`switch`
- 返回　`outcome` 和 `status`，扫码返回 202 以及 `state`，等待最终结果

### GET /api/v1/login/qr/status

**通用** · 读取扫码状态

- 输入　无
- 返回　`state`、`provider`，可含 `expires_at`、`outcome`

### DELETE /api/v1/login/qr

**通用** · 取消待处理的扫码

- 输入　无
- 返回　取消后的 `state`

### POST /api/v1/login/sms/start

**内部** · 发起交互流程

- 输入　`profile`、`expected_username`、`bind_ip`、`switch`
- 返回　`state`，等待用户操作

### POST /api/v1/login/sms/captcha

**内部** · 提交人工填写的图形验证

- 输入　`phone`、`captcha_code`，仅在原界面处理
- 返回　下一步 `state`

### POST /api/v1/login/sms/code

**内部** · 完成人工确认

- 输入　`code`，仅在原界面处理
- 返回　`state`，完成后复查 `status`

### GET /api/v1/login/sms/status

**内部** · 查看短信进度

- 输入　无
- 返回　`state`、`outcome`，失败可含 `error_code`

### DELETE /api/v1/login/sms

**内部** · 取消人工流程

- 输入　无
- 返回　最终 `state`

### POST /api/v1/logout

**通用** · 注销选定出口

- 输入　`profile`、`bind_ip`
- 返回　`outcome` 和 `status`

### POST /api/v1/logout/all

**通用** · 逐一注销本机出口

- 输入　无，操作前确认范围
- 返回　`total`、`succeeded`、`failed`、`results`，逐项检查

## 账号与授权

### GET /api/v1/profiles

**通用** · 读取本机配置

- 输入　无
- 返回　`default_profile`、`profiles`，异常时可含 `auth_recovery`

### POST /api/v1/profiles

**通用** · 新增或编辑

- 输入　`name`、`username`、`provider`，可选 `reference`、`bind_ip`、`switch`、`qr_provider`、`set_default`、`create_only`
- 返回　`name`、`reference`，重名且要求新建返回 409

### DELETE /api/v1/profiles/{name}

**通用** · 删除指定配置

- 输入　路径 `name`，可选查询 `successor`
- 返回　`deleted`，可能附带 `history_account`、`history_sync`

### POST /api/v1/profiles/{name}/default

**通用** · 选择默认账号

- 输入　路径 `name`
- 返回　`default_profile`，留意 `reconnect_paused`

### POST /api/v1/profiles/purpose

**内部** · 调整凭据用途

- 输入　`name`、`binding`、`purpose`
- 返回　`name`，刷新配置后核对授权

### POST /api/v1/profiles/purpose/reset

**内部** · 用户确认后恢复损坏或缺失的授权状态

- 输入　`revision`、`confirm`，过期返回 409
- 返回　`reset`，重新检查每个授权

## 自助服务

### POST /api/v1/dashboard/qr/start

**内部** · 扫码读取自助概况

- 输入　`profile`、`expected_username`、`bind_ip`、`qr_provider`
- 返回　`state`，完成后等待 `dashboard_data`

### GET /api/v1/sessions

**通用** · 列出在线设备

- 输入　查询账号选项
- 返回　`sessions` 数组

### POST /api/v1/sessions

**通用** · 按指定配置查设备

- 输入　请求体账号选项
- 返回　`sessions` 数组

### POST /api/v1/sessions/kick

**通用** · 下线本人选中的设备

- 输入　`profile`、`bind_ip`、`ids` 或 `all`，批量需 `confirm`
- 返回　`items`、`succeeded`，部分失败检查 `error`.`succeeded`

### GET /api/v1/account/summary

**通用** · 查询套餐

- 输入　查询账号选项
- 返回　`identity`、`online_session_count` 等

### POST /api/v1/account/summary

**通用** · 按配置查询套餐

- 输入　请求体账号选项
- 返回　`identity`、`online_session_count` 等

### GET /api/v1/account/usage

**通用** · 查询使用明细

- 输入　查询账号选项和 `page`
- 返回　`page`、`records`

### POST /api/v1/account/usage

**通用** · 按配置查询用量

- 输入　请求体账号选项，查询 `page`
- 返回　`page`、`records`

### GET /api/v1/account/bills

**通用** · 查询结算账单

- 输入　查询账号选项和 `page`
- 返回　`page`、`records`、`points`、`revision`

### POST /api/v1/account/bills

**通用** · 按配置查询账单

- 输入　请求体账号选项，查询 `page`
- 返回　`page`、`records`、`points`、`revision`

### GET /api/v1/account/recharges

**通用** · 查看缴费记录

- 输入　查询账号选项和 `page`
- 返回　`page`、`records`

### POST /api/v1/account/recharges

**通用** · 按配置查询缴费

- 输入　请求体账号选项，查询 `page`
- 返回　`page`、`records`，不提供支付

### GET /api/v1/account/bills/history

**兼容** · 读取旧精简结算

- 输入　查询 `profile`
- 返回　`enabled`、`months`、`revision`、`points`

### PUT /api/v1/account/bills/history

**兼容** · 修改旧保存策略

- 输入　查询 `profile`，正文 `enabled`、`months`、`revision`
- 返回　刷新后的结算记录

### DELETE /api/v1/account/bills/history

**兼容** · 清理旧记录

- 输入　查询 `profile`，附 `revision`
- 返回　清理后的结算记录

## 账单与历史

### GET /api/v1/account/history/accounts

**内部** · 查看可查询账号

- 输入　窗口标识
- 返回　`accounts`、`bytes`、`warning`、`storage`

### GET /api/v1/account/history/sync

**内部** · 查询同步队列

- 输入　窗口标识
- 返回　按账号返回任务状态

### POST /api/v1/account/history/preview

**内部** · 预览范围

- 输入　`account`、`filter`
- 返回　匹配范围和统计

### POST /api/v1/account/history/records

**内部** · 分页阅读明细

- 输入　`account`、`filter` 含 `kind`、`page`、`size`
- 返回　记录与分页信息

### POST /api/v1/account/history/statistics

**内部** · 按范围统计

- 输入　`account`、`filter`
- 返回　聚合结果

### POST /api/v1/account/history/snapshots

**内部** · 读取流量快照

- 输入　`account`、`filter`
- 返回　快照数据

### POST /api/v1/account/history/capture

**内部** · 生成一次快照

- 输入　`account`、`profile` 等来源选项
- 返回　本次采集结果

### POST /api/v1/account/history/settings

**内部** · 修改保存或同步策略

- 输入　`account`、`revision`、`action`、`months`、`auto`、`hours`，按需授权
- 返回　`true`，重新读取账号策略

### POST /api/v1/account/history/clear

**内部** · 清空指定范围

- 输入　`account`、`revision`、`filter`
- 返回　`true`，刷新账号统计

### POST /api/v1/account/history/delete

**内部** · 删除已归档账号

- 输入　`account`、`revision`，不指定分类
- 返回　`true`，重新读取列表

### POST /api/v1/account/history/link

**内部** · 重新关联配置

- 输入　`account`、`revision`、`profile`、`binding`
- 返回　`true`，复查来源

### POST /api/v1/account/history/sync

**内部** · 启动一次同步

- 输入　`account`、`profile`、`full` 等
- 返回　任务信息，跟踪 `history_sync`

### POST /api/v1/account/history/export

**内部** · 导出个人记录

- 输入　`account`、`filter`、`full`
- 返回　ZIP 或 CSV 文件，妥善保存

### POST /api/v1/account/history/import

**内部** · 检查或导入备份

- 输入　查询 `account`、`revision`、`apply`，正文为归档
- 返回　`added`、`duplicates`、`conflicts`，确认后才应用

### POST /api/v1/account/history/retry-storage

**内部** · 修复存储后重试

- 输入　空 JSON 对象
- 返回　`true`，复查 `storage`

### POST /api/v1/account/history/release

**内部** · 释放当前窗口资源

- 输入　窗口标识
- 返回　`true`

## 网络与重连

### GET /api/v1/network/interfaces

**通用** · 查看网络接口

- 输入　无
- 返回　`interfaces`，含 `name`、`ip`

### POST /api/v1/network/scan

**通用** · 读取出口状态

- 输入　`scope`、`bind_ip`
- 返回　`results`，逐项核对状态

### GET /api/v1/keepalive

**通用** · 查看自动重连

- 输入　无
- 返回　`state`、`rules`、`enabled_count`、`online_count`、`alert_count`

### PUT /api/v1/keepalive

**兼容** · 写入基础配置

- 输入　`enabled`、`profile`、`bind_ip`、`interval_seconds`、`max_backoff_seconds`、`auto_switch`
- 返回　重连快照

### POST /api/v1/keepalive/rules

**通用** · 新建或编辑规则

- 输入　`id`、`name`、`enabled`、`profile`、`bind_ip`、`interval_seconds`，按需提供 `authorize` 和 `binding`
- 返回　重连快照，检查暂停原因

### DELETE /api/v1/keepalive/rules/{id}

**通用** · 移除一条规则

- 输入　路径 `id`
- 返回　重连快照

### POST /api/v1/keepalive/toggle-all

**通用** · 切换全部规则

- 输入　`enabled`
- 返回　重连快照

### POST /api/v1/keepalive/trigger

**通用** · 立即检查指定规则

- 输入　必须有 `rule_id`，空字符串检查全部启用规则
- 返回　重连快照，可能执行已授权的重连

## 偏好和桌面窗口

### GET /api/v1/preferences

**通用** · 读取偏好

- 输入　无
- 返回　`window_mode`、`default_qr_provider`、`confirm_before_logout` 等

### PUT /api/v1/preferences

**通用** · 保存偏好

- 输入　先读取并保留其他偏好，再修改目标字段
- 返回　保存后的偏好，窗口类选项仅桌面生效

### POST /api/v1/desktop/open-dashboard

**桌面** · 打开主界面

- 输入　无
- 返回　`handled`，缺少能力为 `false`

### POST /api/v1/desktop/open-help

**桌面** · 打开指定帮助

- 输入　`target`
- 返回　`opened`

### POST /api/v1/desktop/open-path

**桌面** · 打开允许的本地位置

- 输入　`target`，受限标识
- 返回　`opened`

### GET /api/v1/desktop/autostart

**桌面** · 查询开机启动

- 输入　无
- 返回　`available`、`enabled`

### PUT /api/v1/desktop/autostart

**桌面** · 调整开机启动

- 输入　`enabled`
- 返回　`available`、`enabled`

### GET /api/v1/desktop/tray-mode

**桌面** · 查询 Linux 托盘模式

- 输入　无
- 返回　`available`、`mode`、`effective`

### PUT /api/v1/desktop/tray-mode

**桌面** · 设置 Linux 托盘

- 输入　`mode` 选 `auto`、`main_window` 或 `popover`
- 返回　`mode` 与 `effective`

### POST /api/v1/desktop/window

**桌面** · 控制原生窗口

- 输入　`action`，按操作附加 `mode`、`edge`、`dx`、`dy` 等
- 返回　`ok`，依赖窗口能力

## 系统与日志

### GET /api/v1/system/info

**通用** · 查看运行环境

- 输入　无
- 返回　`runtime_mode`、`version`、`core_version`、`can_self_update`

### GET /api/v1/system/web-config

**通用** · 检查服务策略

- 输入　无
- 返回　`config_path`、`writable`、`config`、`locks`

### PUT /api/v1/system/web-config

**通用** · 更新可写服务配置

- 输入　`trust_proxy`、`trusted_proxies`、`allowed_origins`、`clickjacking_protection`
- 返回　`config` 和 `locks`，检查需要重启的选项

### GET /api/v1/system/backup

**通用** · 导出配置

- 输入　无
- 返回　`schema_version`、`profiles`、`preferences`、`keepalive_rules`

### POST /api/v1/system/restore

**通用** · 恢复配置

- 输入　完整配置备份，`schema_version` 为 1
- 返回　`profiles_restored`、`rules_restored`

### GET /api/v1/system/diagnostics

**通用** · 生成诊断摘要

- 输入　无
- 返回　`text`，分享前检查隐私

### GET /api/v1/logs

**通用** · 查看日志缓冲

- 输入　无
- 返回　`recording`、`level`、`entries`

### POST /api/v1/logs/recording

**通用** · 切换日志记录

- 输入　`enabled`
- 返回　日志快照

### PUT /api/v1/logs/level

**通用** · 设置级别

- 输入　`level`
- 返回　日志快照

### DELETE /api/v1/logs

**通用** · 清理日志

- 输入　无，先确认保留需求
- 返回　日志快照

### GET /api/v1/logs/download

**通用** · 下载本地日志

- 输入　无
- 返回　`text/plain` 附件

## 软件更新

### GET /api/v1/update/check

**通用** · 查询界面版本

- 输入　无
- 返回　`ui`、`core`，内核字段为兼容保留

### GET /api/v1/update/status

**通用** · 查询更新任务

- 输入　无
- 返回　`state`、`target_version`、`progress_percent`

### POST /api/v1/update/apply

**通用** · 应用已确认版本

- 输入　`version`，仅支持可自更新的本机安装
- 返回　更新状态，Docker 需更新镜像

### GET /api/v1/update/changelog

**通用** · 查看更新说明

- 输入　查询 `only_check`、`local`、`mode`
- 返回　`current_version`、`releases`、`should_show_whats_new` 等

### POST /api/v1/update/changelog/seen

**内部** · 管理更新弹窗

- 输入　`claim`、`action`，过期时返回 409
- 返回　`last_seen_version`

### POST /api/v1/update/preview

**内部** · 本地开发版预览

- 输入　开发环境专用
- 返回　`show`、`deferred`，正式环境不可依赖
