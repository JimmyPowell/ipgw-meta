---
plan_id: IPGW-META-1X
revision: 2026-12-21
---

# WebUI 与自动重连参考（`ipgw-web`）

`ipgw-web` 是面向本机浏览器、NAS、软路由与 Linux 服务器的无头纯 Go WebUI 服务，内嵌 React/Tailwind 前端，复用现有 `config.yaml` 与凭据托管提供者（`env` / `file` / `keyring` / `prompt`）；桌面客户端 `ipgw-gui` 内嵌同一套服务与界面，并额外提供系统托盘、开机自启与本地目录快捷打开能力。

## 页面加载与重试

登录入口、首页常用操作、托盘和 Mini 随应用启动就绪。账号管理、设备、网卡与重连共用一组资源，账单、日志、设置等在首次访问时加载，流量对比工具单独加载。资源均在 GUI 和 WebUI 安装包内。切页继续使用当前窗口的状态与事件流。页面资源失败时可局部重试，再次失败可选择重新加载应用。重载会丢失未保存的输入，请先保存。客户端不会自动刷新或重放操作。

历史列表、图表、快照比较和保存预览只读取目标账号。原有兼容接口保留。后台同步遇到短暂占用会继续等待，其他账号的单次检查不会清除等待状态。现有暂停策略和授权边界保持不变。

## 界面一览

以下为 `ui-v0.2.3-beta` 的界面示例。账号、地址、账单和活动记录均为虚构数据。历史设置图中的示例账号已开启持久保存，自动同步仍关闭。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/ui-v0.2.3-beta/overview-dark.png">
  <img src="../assets/screenshots/ui-v0.2.3-beta/overview.png" width="100%" alt="桌面端在线首页，展示流量、余额、自动重连规则和近期活动">
</picture>

| 网络网卡 | 自动重连 |
|---|---|
| ![分别检查各网卡出口](../assets/screenshots/ui-v0.2.3-beta/network.png) | ![在线、已暂停和已关闭的规则](../assets/screenshots/ui-v0.2.3-beta/reconnect.png) |
| **全年用量** | **结算趋势** |
| ![上网明细的日历热力图](../assets/screenshots/ui-v0.2.3-beta/heatmap.png) | ![各笔结算账单的流量](../assets/screenshots/ui-v0.2.3-beta/bills.png) |
| **通用偏好** | **账单与历史** |
| ![窗口、启动和外观设置](../assets/screenshots/ui-v0.2.3-beta/settings.png) | ![按账号选择持久保存类别、期限和同步来源](../assets/screenshots/ui-v0.2.3-beta/history-settings.png) |
| **运行日志** | **系统托盘** |
| ![按级别和来源筛选日志](../assets/screenshots/ui-v0.2.3-beta/logs.png) | <img src="../assets/screenshots/ui-v0.2.3-beta/tray.png" width="260" alt="托盘快捷面板"> |

| 手机端首页 | 手机端账单 | 手机端关于页 |
|---|---|---|
| ![手机端登录与重连](../assets/screenshots/ui-v0.2.3-beta/mobile-overview.png) | ![结算账单中的日期范围筛选](../assets/screenshots/ui-v0.2.3-beta/mobile-billing.png) | ![官网入口、界面和协议内核版本](../assets/screenshots/ui-v0.2.3-beta/mobile-about.png) |

<details>
<summary>维护者复拍说明</summary>

用[离线演示](../operations/website.md#文档与仓库截图)的虚构账号复拍，禁止连接真实账号。发版前应在单独的临时副本中准备候选图。官网版本已对齐时，从仓库根目录执行 `npm --prefix site run build`，用 `npm --prefix site run preview -- --host 127.0.0.1 --port 4392` 启动预览。另开终端执行 `node web/demo-e2e/capture-documents.mjs 4392 --repository`，端口按预览实际输出调整。

脚本会更新官网文档的深浅色图，并在 `docs/assets/screenshots/<UI 标签>/` 生成仓库画廊。检查新图和版本后更新 README 与本页的相对路径，保留旧版归档。重新构建官网，核对正文、放大图和深浅色切换。

Edge 视口采用桌面 1328 × 728、托盘 332 × 360、手机 390 × 844，像素比均为 2。首页各拍一张浅色和深色，其余用浅色。热力图要显示完整 12 个月。等待字体、图表和筛选栏稳定，确认没有个人路径或认证信息，再导出 PNG。

</details>

### 手机导航

浏览器视口宽度小于 640 px 时，WebUI 使用底栏和顶部标题栏。桌面客户端始终保留侧边栏。

1. 点按底栏的「状态」「配置」或「系统」。也可以按住指示器左右拖动，预览选中项，松手切换分组。手势被系统取消时保留原页面。
2. 点顶部标题进入组内页面。例如，查看账单选「状态 → 套餐与账单」，管理重连选「配置 → 自动重连」，查看版本选「系统 → 关于」。标题排不下时可左右滑动，切页后会自动显示当前标题。

底栏采用半透明玻璃效果。全屏、从主屏幕独立打开或浏览器工具栏收起时，底栏会为系统手势留出空间。浏览器支持减少动态效果、降低透明度或增强对比度等系统偏好时，界面会相应简化动画或改用实色底栏。

## 一键安装（GUI / WebUI）

桌面端与 WebUI 共用 `ui-v*` 版本线。请从 [GitHub Releases](https://github.com/UnbalancedCat/ipgw-meta/releases) 选择所需版本。`ui-v0.2.3-beta` 内置 `v1.9.6` 内核，升级前请查看[选包、校验和兼容性提醒](../operations/ui-install.md)。

从桌面或宽屏 WebUI 的「设置与安全」进入「版本与安全更新」，手机端从「系统 → 关于」进入。点击「[IPGW-Meta 官网 ↗](https://ipgw-meta.unbalancedcat.cn/)」可查看文档和下载。桌面端用系统浏览器打开，WebUI 用新标签页打开。若页面未打开，点击「复制网址」即可复制 `https://ipgw-meta.unbalancedcat.cn/`。官网在线演示只提示「已在官网」。

客户端只检查 `ui-v*` 更新。内核版本来自当前构建。自行构建时显示「源码构建」，有 Git 构建信息时附前 12 位提交号。开发版在侧栏和手机关于页优先标为 DEV，测试版标为 BETA。

- **Windows (PowerShell)**：
  ```powershell
  # 默认安装桌面客户端
  irm https://raw.githubusercontent.com/UnbalancedCat/ipgw-meta/main/install-ui.ps1 | iex
  # 指定组件（web 或 all）时直接调用脚本块
  & ([scriptblock]::Create((irm https://raw.githubusercontent.com/UnbalancedCat/ipgw-meta/main/install-ui.ps1))) -Component web
  ```
- **Linux / macOS**：
  ```bash
  # 安装桌面客户端（默认 gui；可传 --component web 或 all）
  curl -fsSL https://raw.githubusercontent.com/UnbalancedCat/ipgw-meta/main/install-ui.sh | bash
  ```
  - Debian / Ubuntu 桌面环境（未显式传 `--bin-dir` 时）默认下载校验 `ipgw-gui-linux-amd64.deb` 并通过 `apt-get install` 安装至 `/usr/bin/ipgw-gui`，自动补齐 GTK4 / WebKitGTK 运行时依赖并写入 `/etc/apparmor.d/ipgw-gui`（适配 Ubuntu 24.04+ 默认 AppArmor 非特权 `userns` 限制），同时自动清理可能遮蔽应用菜单的旧用户级 `~/.local/share/applications/ipgw-meta.desktop` 与 `~/.local/bin/ipgw-gui` 残留；`--uninstall` 同步支持卸载 `ipgw-gui` `.deb` 包。
  - 非 Debian 发行版、显式传 `--bin-dir` 或安装历史不含 `.deb` 的旧版标签时回退为 `.tar.gz` 用户级安装。

### Linux 托盘快控

在「设置与安全 → 窗口与启动 → 高级设置」可选择「自动」「复用主窗口」或「贴边快控」（`BL-016`）。自动模式会检查当前会话的托盘宿主，识别到 GNOME AppIndicator 时复用主窗口，其他宿主使用贴边快控。手动选择优先于自动检测，保存在本机 `webui-state.json`，配置备份与恢复不包含此设置。

复用主窗口时，托盘菜单提供「打开完整面板」和「打开 Mini 面板」。两项都使用同一个主窗口，恢复隐藏或已最小化的窗口。Mini 面板在失焦后保持显示。

## 启动参数与环境变量

| 参数 | 环境变量 | 默认值 | 说明 |
|---|---|---|---|
| `--listen` | `IPGW_WEB_LISTEN` | `127.0.0.1:19234` | 监听地址；绑定非回环地址时必须设置 Admin Token |
| `--config` | `IPGW_CONFIG` | 用户默认配置路径 | `config.yaml` 路径 |
| `--web-config` | `IPGW_WEB_CONFIG` | `<config-dir>/ipgw-web.yaml` | WebUI 非秘密服务端配置文件，首次启动时尝试生成 |
| `--token-file` | `IPGW_WEB_TOKEN` | 无 | Admin Token 来源（禁止通过命令行参数明文传 Token，也不写入 `ipgw-web.yaml`） |
| `--trust-proxy` / `--trust-proxy-https` | `IPGW_WEB_TRUST_PROXY` / `IPGW_WEB_TRUST_PROXY_HTTPS` | `false` | 启用反向代理支持（优先使用 `IPGW_WEB_TRUST_PROXY`），识别 `X-Forwarded-Host` 与 `X-Forwarded-Proto` / `X-Forwarded-Scheme` / `Forwarded` |
| `--trusted-proxies` | `IPGW_WEB_TRUSTED_PROXIES` | 空（开启反代支持时信任任意来源的代理头） | 受信任反向代理 IP 或 CIDR（逗号分隔，如 `127.0.0.1,172.16.0.0/12`） |
| `--allowed-origins` | `IPGW_WEB_ALLOWED_ORIGINS` | 空 | 允许的来源/域名白名单（逗号分隔，支持通配如 `https://*.zspace.cn`） |
| `--clickjacking-protection` | `IPGW_WEB_CLICKJACKING_PROTECTION` | `true` | 是否输出 `X-Frame-Options: DENY` 与 CSP `frame-ancestors 'none'` |
| — | `IPGW_WEB_PORT` | `19234` | Docker 镜像与 Compose 端口变量（同时用于容器健康检查） |
| — | `PUID` / `PGID` | `1000` / `1000` | Docker 镜像运行 UID/GID（禁止为 `0`），启动时自动修正 `/data` 属主与 `0700` 权限后降权运行 |
| — | `XDG_CONFIG_HOME` | `/data/.config` | Docker 镜像内当前用户的配置根目录，保活锁位于其下的 `ipgw-meta-locks`，与 `IPGW_CONFIG` 位置无关 |
| `--keepalive` | — | `false` | 启动时自动开启后台自动重连 |
| `--keepalive-profile` | — | 默认 Profile | 自动重连目标配置名 |
| `--keepalive-interval` | — | `60` | 网关 `Status()` 探测间隔（秒，最小 `15`） |
| `--keepalive-auto-switch` | — | `false` | 异账号在线时是否允许自动注销并切换（默认关闭） |
| `-V` / `--version` | — | — | 输出版本号并退出 |

## WebUI 服务端配置

启动时的优先级为命令行参数 > 环境变量 > `ipgw-web.yaml` > 默认值。显式传入命令行参数或环境变量覆盖反代开关、受信任代理、来源白名单或点击劫持保护时，对应项在「设置与安全 → 反向代理与访问安全」中锁定。

WebUI 保存未锁定的安全项时先写入 YAML，再立即应用。手动编辑 YAML、修改 `listen` 或更改启动参数需要重启服务，更改 Compose 环境变量需要重建容器。Admin Token 通过环境变量或 `--token-file` 提供。

## NAS / Docker & Docker Compose 部署

直接运行 `ipgw-web` 时 `--keepalive` 默认为关闭。仓库的 Compose 示例和下方 `docker run` 命令显式开启自动重连。首次只需查看状态时可省略该参数。若已有保存的规则，需在「自动重连」中查看并管理它们。

### Docker Compose（推荐）

仓库根目录已提供 [`docker-compose.yml`](../../docker-compose.yml) 与 [`.env.example`](../../.env.example)，Docker Hub 精简说明见 [`docs/dockerhub.md`](../dockerhub.md)：

```bash
cp .env.example .env
# 编辑 .env 设置强随机 IPGW_WEB_TOKEN（先在终端运行 openssl rand -hex 24 再粘贴真实值）
docker compose up -d
```

**镜像标签与升级**：
- 预发布阶段默认使用浮动标签 `beta`，自动指向最新 `ui-v*` 预发布版本。发布正式版时不会更新 `beta`。正式版发布后可切换为 `latest` / `X.Y`。如需锁定具体版本，请先确认目标标签（如 `0.2.3-beta`）已在所选镜像仓库发布。
- Docker 不会自动替换本地缓存的浮动标签，升级时执行：
  ```bash
  docker compose pull && docker compose up -d
  ```

### 单条 `docker run`

镜像发布至 Docker Hub（`unbalancedcat/ipgw-meta`）与 GHCR（`ghcr.io/unbalancedcat/ipgw-meta/ipgw-web`）。先在当前 shell 设置 `IPGW_WEB_TOKEN`，再启动容器。

```bash
docker run -d --name ipgw-web \
  --network host \
  -e PUID=1000 \
  -e PGID=1000 \
  -e IPGW_WEB_LISTEN=0.0.0.0:19234 \
  -e IPGW_WEB_TOKEN \
  -v /path/to/ipgw-data:/data \
  unbalancedcat/ipgw-meta:beta \
  --keepalive
```

### NAS 图形化部署注意事项（极空间 / 群晖 / 威联通）

1. **勿直接粘贴 `$(openssl rand -hex 24)`**：图形化 Compose 界面不会执行 shell 命令替换，请先在终端生成随机字符串再粘贴真实值。修改后重建容器。
2. **`/data` 权限自动修正与兜底**：容器入口脚本会按 `PUID`/`PGID`（默认 `1000:1000`，拒绝 `0`）自动对 `/data` 执行 `chown` + `chmod 700` 再降权运行。若使用旧版镜像或显式 `--user` 触发 `open config: config directory is not owned by the current user`，可在容器 `root` 终端执行 `chown -R 1000:1000 /data && chmod 700 /data`（旧版 `0.1.0-beta.3` 为 `chown -R ipgw:ipgw /data && chmod 700 /data`）。
3. **Docker 容器无系统钥匙串（`keyring`）**：无头容器内不支持 `keyring`，新增 Profile 请选 **`file`**（自动存为 `/data/secrets/` 下 `0600` 权限受限文件）或 **`env`**（通过环境变量托管）。
4. **规则均显示「无法取得保活锁」**：`0.2.0-beta` 至 `0.2.3-beta` 镜像降权后没有可写的锁目录。更新到包含修复的镜像，或在 `environment` 中设置 `XDG_CONFIG_HOME: /data/.config` 并重建容器。

### 反向代理与 NAS 远程访问配置（极空间 / 群晖 / Nginx Proxy Manager / Caddy）

> [!IMPORTANT]
> 通过 HTTPS 访问远程 WebUI。对于非回环明文 HTTP，`ipgw-web` 会拒绝通过网页表单写入凭据。

1. 在 Compose 的 `environment` 中设置 `IPGW_WEB_TRUST_PROXY: "true"` 和代理实际连接 `ipgw-web` 的 IP 或 CIDR（`IPGW_WEB_TRUSTED_PROXIES`）。也可在未设置覆盖项时，通过 WebUI「设置与安全 → 反向代理与访问安全」保存到 `/data/ipgw-web.yaml`。
2. **极空间等代理未透传 `X-Forwarded-Host` 时**：可在 `IPGW_WEB_ALLOWED_ORIGINS` 或 `ipgw-web.yaml` 的 `allowed_origins` 中加入通配域名（如 `https://*.zspace.cn`）；若通过 NAS 门户 iframe 嵌入打开被拦截，可同时设置 `IPGW_WEB_CLICKJACKING_PROTECTION: "false"`。
3. 若使用 **Nginx Proxy Manager（NPM）**，尤其是通过**非标准 HTTPS 端口（如 `:8443`）**访问时，也可在 **「高级（Advanced）」** 标签页显式透传完整 Host：

```nginx
location ~ ^/ {
    proxy_pass http://<NAS内网IP或目标主机>:19234;
    proxy_http_version 1.1;
    proxy_set_header Host $http_host;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_buffering off;
}
```

- `proxy_pass` 末尾**不要加 `/`**；`proxy_buffering off;` 用于保证 `/api/v1/events` SSE 实时推送不被缓冲。
- 不要在 NPM「自定义位置 `/`」中重复写 `proxy_set_header Host $http_host;`（会与 NPM 模板自带的 `Host $host` 产生重复 `Host` 头，导致 Go 返回 `400 Bad Request`），也不要用 `location ^~ /`（会触发 `duplicate location "/"` 导致站点离线）。

## 多网卡自动重连

已保存的规则优先于启动时的 `--keepalive*` 参数。每条规则独立选择出口。`bind_ip` 有值时，状态探测和重连绑定该 IPv4 地址。省略或留空时使用系统默认路由，覆盖 Profile 的绑定设置。`auto_switch` 同样优先于 Profile 的换号策略。`false`（默认）在发现异账号在线时暂停规则，`true` 允许注销异账号后重连。

编辑或删除规则时先取消正在进行的检查或重连，再保存到 `webui-state.json`。规则新增、编辑和删除在写入成功后才提交，写入失败时保留原规则并返回 HTTP `500`（`internal`）。旧版 `PUT /api/v1/keepalive` 与批量暂停或恢复在写入失败时返回原快照，保留原任务和出口锁。

接入 [ADR-0033](../architecture/decisions/ADR-0033-foreground-keepalive.md) 的版本与 CLI 共用出口锁。其他进程已占用时，规则显示 `paused_conflict`、错误码 `config`，不发起登录。停止占用任务后手动触发「检查并重连」或重新启用。网卡变化不会自动解除锁冲突。旧版 UI 不参与此互斥。

## 桌面快控与诊断复制

- Windows 和 macOS 单击托盘图标显示贴边快控。Mini 已显示时，单击直接聚焦 Mini。快控已显示时，重复单击只聚焦，点击其他窗口后收起。Windows 双击托盘或 macOS 从菜单选择「打开主面板」时，恢复上次的完整或 Mini 模式。
- 拖出贴边快控并松手后，主窗口切到 Mini，沿用置顶偏好。Windows 快控在拖动过程中跟随鼠标。macOS 和 Linux 在松手后切换，Wayland 由桌面环境放置窗口。展开完整窗口时恢复本次运行中记住的完整窗口位置、尺寸及最大化状态。
- 「设置与安全 → 导出脱敏诊断信息」支持一键复制。若已取得诊断但自动写入失败，点击「查看诊断信息」可手动复制只读文本。关闭预览后会清除页面中的诊断副本。

## HTTP / SSE API 契约（`/api/v1`）

所有 JSON 接口返回统一信封：`{"ok": true, "data": ...}` 或 `{"ok": false, "error": {"code": "...", "message": "...", "retryable": false}}`。

- `GET /api/v1/health`：健康检查（免鉴权）
- `GET /api/v1/auth/status`、`POST /api/v1/auth/session`、`DELETE /api/v1/auth/session` 提供 WebUI Token 鉴权与 `HttpOnly; SameSite=Strict` 会话管理。状态接口通过 `version` 和 `core_version` 分别返回客户端与内置内核版本。源码构建附 `source_build: true`，有 Git 构建信息时附 12 位 `build_revision`。
- `GET /api/v1/events`：SSE 实时推送（`status`、`keepalive`、`autostart`、`preferences`、`qr_prompt`、`qr_status`、`sms_captcha`、`sms_status`、`dashboard_data`、`activity`）。桌面连接与重连时会收到当前 `preferences` 快照。
- `GET /api/v1/status` 探测当前网关状态。可选请求头 `X-Status-Window` 为页面随机生成的非零 32 位无符号整数，使用十进制。服务端仅在对应的 `status` 推送中附加 `data.probe_window`，HTTP 响应不变。发起窗口按请求顺序处理 HTTP 结果，忽略同一窗口的推送副本。其他窗口和托盘仍可接收。此标记只用于去重，不参与鉴权。
- `POST /api/v1/login`（支持 `password` / `qr` + `qr_provider: neu|wechat` / `key`）、`GET /api/v1/login/qr/status`、`DELETE /api/v1/login/qr`、`POST /api/v1/logout`
- `POST /api/v1/logout/all` 逐个注销本机可用 IPv4 出口，按地址去重。无法枚举或没有可用出口时使用系统默认路由。单出口失败后继续执行，返回 `total`、`succeeded`、`failed` 和 `results`。默认路由的后续状态探测成功时还会返回 `status` 并广播状态。
- `POST /api/v1/login/sms/start`、`POST /api/v1/login/sms/captcha`、`POST /api/v1/login/sms/code`、`GET /api/v1/login/sms/status`、`DELETE /api/v1/login/sms`：1.7.0 人工交互式 CAS 短信登录（`ADR-0032`，仅回环或 HTTPS）
- `GET/POST /api/v1/profiles`（回环/HTTPS 下支持可选 `secret` 安全写入 `keyring` 或 `0600` 受限 `file`）、`DELETE /api/v1/profiles/{name}`、`POST /api/v1/profiles/{name}/default`
  - 新增同步配置时传 `create_only=true`，同名返回 HTTP 409，避免覆盖现有 Profile。此模式写入新文件时由服务生成独立文件名。未指定该字段时保留现有新增和编辑行为。
  - 删除正在使用的同步来源时，成功响应在 `deleted` 外附带 `history_account` 和 `history_sync`。`paused` 表示仍有同账号配置，`archived` 表示已删除最后一个配置。删除无关配置时省略这两个字段。
- `POST /api/v1/dashboard/qr/start`：通过扫码认证拉取自助服务概况与在线设备（免存 CAS 密码，适配 Gateway Key 用户）
- `GET/POST /api/v1/sessions` 查询在线设备。`POST /api/v1/sessions/kick` 下线指定设备或经确认的全部设备。批量操作中部分设备已下线又遇到错误时，保留原 HTTP 状态、`ok: false` 和错误分类，在 `error.succeeded` 中返回已确认的成功数量。没有成功记录时省略该字段。
  - GUI 和 WebUI 在 `data.succeeded` 或 `error.succeeded` 大于零时，按所选配置单独查询一次网关。首页以实际探测结果为准。设备列表回读与探测独立，部分失败后可手动重新查询列表。
- `GET/POST /api/v1/account/summary`、`GET/POST /api/v1/account/usage?page=N`、`GET/POST /api/v1/account/bills?page=N`、`GET/POST /api/v1/account/recharges?page=N`
- `GET /api/v1/network/interfaces`、`POST /api/v1/network/scan`
- `GET /api/v1/update/check` 仅通过 HTTPS 检查客户端界面 `ui-v*`。响应保留旧 `core` 对象以兼容调用方，返回 `current_version`、`platform` 和固定为 `false` 的 `update_available`，省略内核候选版本、发布链接及错误。
- `GET /api/v1/update/status` 与 `POST /api/v1/update/apply` 提供受支持的桌面及本机 WebUI 应用内 SHA-256 校验自更新。Docker 模式禁用应用内替换。
  - 安装目录的原地更新能力由 `can_self_update`、`update_method` 和 `self_update_disabled_reason` 单独表示。普通安装目录无需符合私有配置目录的权限要求。客户端在检查平台、部署方式和安装布局后，尝试在安装目录中创建并清理临时文件。macOS 桌面端检查 `.app` 所在的父目录。
- `GET /api/v1/update/changelog?only_check=1&local=1` 仅检查本机信息。可选 `mode` 为 `fresh`、`existing` 或 `upgrade`。返回 `billing_intro` 表示首装账单卡片待查看，`deferred` 表示等待完整窗口，`claimed_elsewhere` 表示另一个窗口正在展示。符合条件的窗口取得 `claim` 后显示内置正文。原 `only_check=1` 检查和无参数的在线查询保留，更新弹窗首先展示随应用内置的「新增 / 改进 / 修复」短列表。手动查看历史版本才请求最近五个 UI 版本，列表去除当前版本和重复标签，其余按版本折叠。历史加载失败可重试，本版说明仍可离线阅读。
- `POST /api/v1/update/changelog/seen` 支持 `action` 与 `claim`。展示中每 15 秒发送 `renew`，认领有效期 45 秒。`release` 只释放认领，`seen` 在用户关闭、按 Esc、确认或前往设置时提交。已过期或不匹配返回 409。`dismiss_billing` 单独关闭首装卡片。兼容无认领时旧版空请求，版本回退不降低已读记录。
- `GET/PUT /api/v1/preferences`：读写无秘密本地偏好（`silent_start`、`close_to_tray`、`default_qr_provider`、`log_level`、`auto_check_update`、`confirm_before_logout`、`window_mode: full|mini`、`mini_always_on_top`、`dev_history_preview`，持久化至 `webui-state.json`）
- `GET/PUT /api/v1/keepalive`、`POST /api/v1/keepalive/rules`、`DELETE /api/v1/keepalive/rules/{id}`、`POST /api/v1/keepalive/toggle-all`、`POST /api/v1/keepalive/trigger`：多网卡、多/同账号独立自动重连规则调度与原子批量暂停/恢复
- `GET /api/v1/activities`：最近活动记录
- `GET /api/v1/system/info`、`GET /api/v1/system/backup`、`POST /api/v1/system/restore`、`GET /api/v1/system/diagnostics`：运行模式识别（`desktop` / `local_web` / `docker`）、自更新能力探测（`can_self_update`、`update_method`、`self_update_disabled_reason`、`install_dir`）、目录可写状态、无秘密配置备份/恢复与脱敏诊断摘要
- `GET/PUT /api/v1/system/web-config` 读写 WebUI 服务端安全设置。响应含 `config_path`、`writable`、生效中的 `config` 和逐字段 `locks`。`PUT` 接受 `trust_proxy`、`trusted_proxies`、`allowed_origins` 和 `clickjacking_protection`，跳过锁定字段。保存失败返回 HTTP `500`（`config_save_failed`）。
- `GET /api/v1/logs`、`POST /api/v1/logs/recording`、`PUT /api/v1/logs/level`、`DELETE /api/v1/logs`、`GET /api/v1/logs/download`：分级脱敏日志（内存 500 条环形缓冲 + 手动开启/暂停磁盘 5 MB × 3 轮转记录 + 导出）
- `POST /api/v1/desktop/open-dashboard`、`POST /api/v1/desktop/open-path`、`GET/PUT /api/v1/desktop/autostart`、`POST /api/v1/desktop/window`：桌面壳专用控制接口（含白名单本地目录/文件打开、窗口拖拽/8 向缩放、完整↔Mini 模式切换、置顶开关与快控拖出）。Windows 用 `tray_drag` 请求原生快控拖动，可附带抓取点 `anchor_x`、`anchor_y`。WebView 收到松手事件时，通过 `tray_drop` 提交位移 `dx`、`dy`。坐标及位移使用有符号整数 CSS 像素。
- `GET/PUT /api/v1/desktop/tray-mode` 供 Linux 桌面端读取和设置托盘快控方式。`PUT` 接收 `mode`，允许 `auto`、`main_window` 或 `popover`。响应包含 `available`、已保存的 `mode` 和生效的 `effective`（`main_window` 或 `popover`）。其他运行形态读取时返回 `available: false`，写入时返回 `unsupported`。

### 本地开发版

`dev` 和 `dev-*` 构建在设置页显示 `0.1.23-beta · dev · 短提交号`，无提交信息时省略最后一项。`GET /api/v1/auth/status` 返回显示用的 `dev_version` 和布尔值 `history_intro`。后者仅标记需要离线介绍的公开版本。开发版不自动查更新，手动检查视为最新，不显示安装入口。`GET /api/v1/update/check` 返回当前版本，无需联系发布服务。仍可主动查看发布日志，开发版不生成指向未发布版本的详情链接。CLI 和发布包的更新规则保持原样。

「设置与安全 → 开发调试」默认开启「启动时演示新版本体验」，沿用旧开关的关闭偏好。「首次安装」「老用户升级」「账单引导」是相互独立的模拟预览。`POST /api/v1/update/preview` 在鉴权后返回 `show`，窗口尚未显示可返回 `deferred`。桌面进程首次显示完整主窗口时演示一次，托盘、静默启动和 Mini 跳过。WebUI 每次加载完成并通过管理鉴权后演示一次。预览不读写正式已读状态，不请求发布服务。

开发版启动演示中的「前往设置」可以实际跳转。开发调试里的三个手动预览只展示界面，不发起校园网认证、不打开外链，也不切换到真实配置。正式版有任一未归档账号开启持久保存或自动同步时，更新说明隐藏绿色推荐卡。首次使用引导仍在「套餐与账单」单独展示。通过引导前往「账单与历史」后，界面会定位并高亮约 2 秒，保持设置页原顺序，不更改保存或同步授权。

## 本机凭据用途与后台授权

在「账号配置」新增或编辑 Profile 时，已有引用可以选择「使用时确认」「统一身份认证密码（CAS）」或「IPGW Key（网关密钥）」。也可以在首次授权时声明用途。共享同一配置的本机 GUI 与 WebUI 可以看到同一声明。更换机器需重新确认。

| 场景 | 可用操作 |
|---|---|
| 未声明用途 | 手动查询可选仅本次按密码使用，或记住 CAS 用途。也可以手输密码或用支持的扫码入口 |
| 已声明网关 Key | 允许手动 Key 登录。自助服务可改用本次输入或扫码，密码自动重连和账单同步都不能使用这个引用 |
| Windows 桌面 | 支持钥匙串、环境变量和受限文件中的 CAS 密码。重连、账单同步分别授权 |
| 其他桌面和独立 WebUI | 同步可用环境变量或受限文件。原有钥匙串离线重连可能需要交互，异账号在线时会暂停，保留原连接 |
| 共用桌面历史的独立 WebUI | 可查看、停止桌面同步、缩小保存范围或清空数据。重新授权、改频率或扩大桌面授权请回 Windows 桌面 |

自动补查首页、设备等信息时只使用已确认的密码和可静默读取的来源。其他情况由用户点击查询。临时登录勾选记住账号时，只有本次完成登录且最终在线账号匹配才会新建配置。同名、登录失败和已在线未验证都不会覆盖或写入凭据。

修改用户名、来源、用途、实际绑定目标或通过 UI 替换凭据后，请根据右下角提示到「管理规则」或「设置与安全 → 账单与历史」重新授权。配置有误可先编辑或添加同账号配置。明确的 CAS 拒绝会暂停同来源后台密码提交，修正后按任务分别重试。网络恢复和批量检查无法代替授权。

Windows 桌面静默读取最多等待 5 秒。只有钥匙串暂时不可用时，睡眠或休眠唤醒约 5 秒后可额外尝试一次。再次失败、缺失、拒绝访问或 CAS 拒绝均需手动处理。重启不恢复额度。通过外部工具原地替换同一引用的值，应用可能无法发现。升级期间请避免混跑旧版 UI。

### 恢复本机授权

当本机用途记录丢失或损坏时，可从设置页确认重置。重置影响使用同一配置文件的所有账号，保留配置、凭据、历史记录、任务开关与已取得的出口。重置后请逐项声明用途并重新授权同步和重连。遇到权限问题请检查访问权限后刷新，版本不兼容时请使用兼容的客户端。不要删除安装标记。

手动使用已保存密码登录时，明确的 CAS 拒绝同样会阻止该来源继续自动提交。手动输入其他密码、Key 登录和笼统认证失败不触发此暂停。自动换号预取成功后仍会复核来源。整次请求超时沿用网络退避，不消耗钥匙串的唤醒重试机会。

### 接口变更

- `GET /api/v1/profiles` 故障时附加 `data.auth_recovery`。`state` 为 `missing` 或 `corrupt` 时，用户确认后用 `POST /api/v1/profiles/purpose/reset` 提交该对象的 `revision` 和 `confirm=true`。成功返回 `data.reset=true`，过期返回 409。`unavailable` 无重置入口。详见 [ADR-0037](../architecture/decisions/ADR-0037-local-state-recovery.md)。
- `GET /api/v1/profiles` 增加 `purpose`（`unknown`、`password`、`key`）、`binding`、`keyring_sync` 和可选 `purpose_unavailable`。`binding` 是操作前核对用途与来源的标识。`POST /api/v1/profiles/purpose` 传 `name`、`binding` 和 `purpose`，来源过期时需刷新后重新确认。`prompt` 只允许未声明。
- 保存重连规则时用 `authorize=true` 与 `binding` 确认新授权。历史设置通过 `consent` 和当前 `binding` 确认，桌面钥匙串授权返回 `scope=windows_desktop`。两类任务均可返回 `pause_reason` 和 `wake_retry`。自动查询须传 `automatic=true`。
- 详细存储边界见 [ADR-0036](../architecture/decisions/ADR-0036-ui-background-authorization.md)。

## 自动重连与暂停

规则快照、操作响应和 SSE 共用可选的 `last_help_id`、`lock_reason`（`busy`、`unavailable`、`duplicate_rule`）、`conflict_rule_id`。只有超时和可恢复网络错误定时退避。`error` 与 `paused_*` 均计入暂停，暂停无下次检查时间。业务暂停仍保留锁，网络变化可唤醒。充值本身不会通知应用，处理欠费、重连、设备上限或账号配置问题后可手动重试。锁冲突须先释放占用再手动重试。

`POST /api/v1/keepalive/trigger` 只接受显式 `{"rule_id":"规则 ID"}` 或 `{"rule_id":""}`（全部启用规则）。遗漏、非法、重复字段或不存在及已关闭的单条返回 400。原先省略字段的脚本需要更新。操作会按规则登录，允许自动换号时可能中断已有连接，UI 手动触发前要求确认。收到快照仅表示已处理请求，受阻项不会登录，最终状态查看单条规则。

## 套餐与账单

流量按十进制显示，1 GB 等于 1,000,000,000 字节。旧版显示的数值可能不同，原始字节数不变。

进入页面先读取服务端本机数据。首次使用时点「刷新近期记录」或「拉取全部历史」，选择范围，核对配置和 CAS 密码来源后确认。IPGW Key 无法查询自助服务。扫码拉取仍用于总览和设备。切换标签、年份、图形、页长或本地筛选都不触发校园网认证。

- **刷新近期记录**从第 1 页开始合并，连续两页都已知且顺序可信时停止，每个分页类别最多读取 5 页。大量新增记录可用「拉取全部历史」补齐。找不到的旧记录继续保留。
- **拉取全部历史**按页读取官网仍可见的记录。每页 10 条，逐页提交。短页、空页或重复整页时停止。中断后可再次拉取，已保存且未完成的进度会核对首页和断点页，内容变化时从前面重新合并。官网不提供的数据无法还原。拉取可能重新取回清空过的记录。
- 同步范围选「全部类别」或「上网明细与每日流量」时，在同一个自助服务会话中先查一次每日流量，再读取分页明细。也可只选「每日流量」。按天接口没有翻页，完整拉取也只获取官网当前提供的日期。日统计格式变化时保留旧日值，继续读取其他明细并提示部分完成。认证失效或服务端限流时停止本次任务。
- 同步时点浮动进度可查看类别、页码、已处理条数或取消任务。一个账号的单次任务共用一次自助服务认证。取消不注销网关，前面已合并的页保留。「本次处理」是这个任务处理的各类分页记录与每日流量条数之和，可能含此前已保存或超出保留期的记录，不计套餐快照。重复刷新不会把处理量当作净新增量。多个任务并行时浮动条汇总运行中的任务，展开可按账号查看。
- 「当前显示」是当前类别匹配日期和搜索条件的本地记录总数，跨越所有分页。点条数旁的说明查看筛选和保存范围。「全部日期」只清除日期限制。例如在 12 月保存最近 3 个自然月，处理 29 条结算账单时可能只保留 10 至 12 月各一条。需要更早记录时先延长保存期限，再拉取全部历史。永久保存仍受官网可查询范围限制，未开启保存的类别仅留在当前窗口。
- 点「全部日期」或当前日期范围，选择「今天」「近 7 天」「近 30 天」「全部」，也可翻月点选起止日期。点「确定」应用，点「取消」或按 Esc 保留原范围。小窗口下日历会自动调整位置。高度不足时可滚动日历，底部按钮保持可见。
- 明细可按时间、数值排序，按日期、IP 或编号筛选，每页 10、20、50、100 条。搜索框内的 × 只清搜索，重置图标清空全部筛选。CSV 导出当前筛选范围，可选择隐藏 IP 和编号。金额、时间和使用量仍属私人信息。

同一账号在当前窗口内分别记住三页的折叠、年份、数据来源、图形、筛选、分页和横向位置。切回时先展示缓存，加载或失败都在同一图表位置处理。说明图标支持悬停和键盘聚焦，单击或点按可固定，再次点击、点外部或 Esc 关闭。可从时钟图标查看最近同步和重试。

| 页面 | 读数与范围 |
|---|---|
| 上网明细 | 年份固定为 1 月至 12 月，周日为首行、周六为末行，左侧只标「一、三、五」，窄屏横滑。日、周、月累计共用格位。灰格可表示零、未知或未来，选中查看读数。周柱用同色方格比较周小计，最高周占满七格。月累计每月 1 日重置，遇到缺日后停止累计。左上角显示所指月份最近连续可算的累计量和截至日期，浮窗显示当天用量。日和月累计可查看当天明细，周可查看周日至周六的明细，年首尾限定在所选年度 |
| 结算账单 | 每笔结算流量独立展示，支持精确到分钟和秒的日期。同月多笔不合并，无法可靠解析的日期仅保留明细 |
| 缴费记录 | 按校园自然月对人民币整数分求和，保留符号、笔数和零元月份。已查询覆盖范围截至实际查询所在的校园自然月。尚未覆盖的月份留在横轴，折线断开 |

上网热力图默认显示「综合」。每个校园自然日依次选取官方统计、明细小计、套餐快照估算、网关快照估算中的第一项可用读数。同日不相加。官方明确返回 0 时保留 0，缺少日期才回退。可以单独切换到「官方统计」「明细小计」或「快照估算」。图表说明中显示所选年份官方数据的覆盖范围和天数。

- 「官方统计」取自[按天流量统计](https://ipgw.neu.edu.cn:8800/statistic/index)，按十进制 kB 转成字节。官网可能只返回部分日期，当前日也可能尚未公布。再次获取同一日时采用最新值，保留其他已查询的日期。
- 「明细小计」按下线日汇总整段会话，受跨日、正在使用的连接和官网明细范围影响。「快照估算」只计算同日同来源的有效增量。周和月累计按所选读数计算，混用官方和其他来源时标注「含小计或估算」。

所有网络流量显示使用十进制单位，1 GB 等于 1,000,000,000 字节。

<a id="账单与历史"></a>

### 设置与安全 → 账单与历史

在默认收起的「持久保存」里，每个账号分别选择上网明细、结算账单、缴费记录、流量快照、每日流量。首次使用全部关闭。「全部」开关可批量选择或取消五项，已选择的保留期限不变。展开与折叠独立于选择。点击「应用更改」并确认后才写入，更新设置保留当前账号的展开状态。升级后原有保存和同步授权不包含每日流量。打开类别开关后选择最近 3、6、12、24、36、48 个自然月或永久，每日流量默认 12 个月，其他默认 24 个月，含当月。每日流量只保存账号下的官方日期、字节数和查询时间，周和月累计由本地计算。保存前查看本窗口待纳入条数并确认。缩短期限立即清理，关闭类别删除相应记录，清空保留开关。清空后普通增量查询跳过旧记录。官方日统计无法拆分清空当天的用量，增量只纳入次日起的日值。完整拉取或显式导入可以补回。

同一配置文件中用户名完全一致的 Profile 共享历史。设置页选择账号不影响网关、保活或套餐页的配置。删除正在使用的同步配置时，删除确认框会说明影响，右下角提示中的「前往设置」可定位到该账号。还有同账号配置时，保留历史并暂停同步，需选择同账号来源并点击「重新授权」。不会自行换用其他来源。最后一个关联配置删除后，已保存历史归档并关闭自动同步。删除配置时也可明确勾选永久删除该账号历史。可查看、导出、删除归档，从归档卡片添加同账号配置后，点击「重新关联」，再单独开启自动同步。恢复配置备份不包含历史数据库。

**自动同步**需要单独授权环境变量或受限文件中的 CAS 密码。Windows GUI 还支持系统钥匙串。尚未启用持久保存时也可直接点开关。确认窗推荐全部五类，列出各类期限和本窗口待纳入的记录数，可点「自定义保存项」调整。确认后一次应用保存和同步授权，取消时两者都不变。已保存部分类型时仅同步原来选择的类型。默认间隔 6 小时，可选 1–168 小时。应用或 WebUI 服务运行期间调度已启用类别，套餐和明细按间隔检查。官方每日流量、结算和缴费在校园自然日首次到期时检查，日统计有独立的成功时间。只有同时开启「保存每日流量」和「自动同步」才会在后台请求官方日值。退出后不唤醒应用。网络故障退避，限流参考服务端建议，认证失败或绑定发生变化时暂停。首次授权后立即执行一次增量同步作为验证。已有手动拉取时等待完成，本窗口已查和后续返回的已选类别按确认期限保存。首次验证失败仍保留保存设置。临时故障可点「重试同步」，来源变化请点「重新授权」。更改期限和清理数据不会恢复任务。若没有可用来源，可点击「重新授权」或「配置同步来源」添加同账号配置。关闭后也可点自动同步开关进入此引导。新配置不复制钥匙串内容，不覆盖已有配置。添加后须再次确认同步，网关 Key 不能用于自助服务。

首次单独开启持久保存也会纳入本窗口正在拉取的所选数据，按确认后的期限裁剪。其他窗口和进程的临时拉取不随之转存。

仅关闭自动同步会停止后台任务，保留记录和正在进行的手动拉取。已开启自动同步时，新增保存类别会在「应用更改」确认框中列出并加入后续同步。关闭最后一项保存会在确认后删除相应记录、停止自动同步并取消该账号仍在进行的拉取。清空、导入、导出与归档操作集中在「管理数据」。

#### 流量对比

从「账单与历史」打开工具，只读取本地数据。默认选套餐，切换网关可单独比较。读数是采样时的累计用量，同一天可有多次。历史按日期折叠，默认比较同来源最近两次可比读数，也可跨日跨页手选。只比较同一账号、同来源、同一校园计费月内的读数，跨月或区间内计数回退时拒绝比较。按 UTC+8 每月 1 日零点换月。相同读数显示「未观察到变化」，采样精度可能掩盖小额使用量。

「记录当前用量」使用设置页管理的账号，可选择同账号配置并沿用其出口。套餐需确认自助服务查询。网关只请求出口在线状态，离线、账号不符或无读数时不写入。已在线却无读数时可改用套餐。开启快照保存时显示「已保存」，否则为「仅本窗口」。手动记录不限 15 分钟。被动网关采样只复用已有状态，同账号每 15 分钟最多一次。两条路径均不登录、注销或切换网关账号。归档账号只可查看和比较。

数据在 GUI 或 WebUI 服务所在机器的配置目录 `history/<配置摘要>/history.db`，容器应持久挂载配置目录。开启后可能包含上下线时间、IP、账单号、费用、缴费金额、余额和设备数。数据库依赖文件系统权限，未加密。实例管理员可以直接读取。窗口临时数据只存在服务端内存，退出控制台或关闭页面会请求清理，未正常关闭的窗口记录在 24 小时后过期。数据库繁忙时可稍后重试，已有持久库继续使用。旧趋势文件清理失败只显示提醒。临时模式下请检查原文件、版本、权限和磁盘，修复后点击「重试存储」。临时模式仍支持在「设置与安全 → 账单与历史」中按账号导出当前窗口的 ZIP。恢复失败可继续临时查询。

恢复成功后，未完成的拉取会停止，已收到的临时记录保留在原窗口，沿用原到期时间。各窗口可查看和导出自己的记录。官方日流量冲突取较新的观测值，同一时刻优先采用持久库。恢复保留的记录不自动写回，也不计入持久同步的断点或保存预览。需要保留到重启后，请在启用对应类别后重新拉取或主动导入 ZIP。服务退出或内存连接丢失后无法找回临时记录。详见 [ADR-0038](../architecture/decisions/ADR-0038-history-window-recovery.md)。

无法识别结算日期的账单用原查询日按校园时区计算保存期限。明细与导出保留原日期，图表忽略该笔。

**导出 ZIP**包括本地与当前窗口中的完整记录。文件未经加密，请妥善保管。导入只接受同账号版本 1 的 ZIP 文件，先预览再确认，重复跳过，冲突保留本机版本，超期和未开启的类别跳过。压缩包上限 128 MiB，记录解压上限 512 MiB。导入不会复制凭据、设置或自动授权。

### 历史 API

管理鉴权和同源规则与现有接口相同。`/api/v1/account/history/` 下的请求带随机窗口标识 `X-History-Window`，长度 16–100。该标识仅区分临时数据。除归档和 CSV 下载外，沿用 JSON 信封。写操作使用账号索引中的 `account` 标识和 `revision`，冲突时重新读取。

| 方法与相对路径 | 用途 |
|---|---|
| `GET accounts` | 本地账号、关联配置、归档、策略、数量、最近套餐快照、磁盘占用、`storage`（`ready` 或 `temporary`）及存储警告 |
| `POST retry-storage` | 请求体 `{}`，在本地重新检查存储。成功返回 `data=true`。繁忙返回 503 `storage_busy`，其他存储故障返回 `state_error` |
| `POST records`、`POST statistics` | 输入 `filter.kind` 及可选日期、来源、筛选条件。明细返回 `records/total`，统计返回 `points/sources/coverage/skipped` |
| `POST capture` | `profile` 和 `source`（`package` 或 `gateway`）指定手动读数，套餐要求 `consent=true`。返回 `reading`、`saved`。持久读数通过 `history_changed` 事件通知窗口重新读取，事件不含读数 |
| `POST snapshots` | 按 `first`、`second` 的记录键比较，`filter.kind=snapshots`。`action=recent` 配合 `filter.source` 及可选日期返回最近一对可比读数或空数组 |
| `GET sync`、`POST sync` | 获取任务或发起查询。`profile` 指定来源，`full` 选择全量，`filter.kind` 为空表示全部，`action=cancel` 与 `first` 指定任务。SSE 事件 `history_sync` 推送持久任务进度 |
| `POST preview/settings/clear/link/delete` | 预览保存条数、更新策略、清空、重新关联或删除归档。`months` 按类别设置，缺项为关闭，0 为永久 |
| `POST export/import` | 导出 `archive`、`csv` 或 `redacted`。导入发送 ZIP，查询参数含 `account`、`revision`，确认时提交预览返回的摘要 `apply` |
| `POST release` | 释放当前窗口临时记录和临时任务 |

历史导入成功且新增记录时发布 `history_changed`。仅预览或没有新增时不发送通知。窗口释放只清理当前窗口临时数据。管理会话过期或重新登录时更换窗口标识。

`POST sync` 和 `POST capture` 拒绝通过非回环明文 HTTP 提交密码，返回 403 `insecure_transport`。自动同步遇到账号锁不可用时，`policy.pause_reason` 为 `lock_unavailable`，其他未分类启动失败为 `start_failed`。处理后使用「重试同步」。账号已有任务时等待，存储繁忙时退避。手动拉取失败后重试保留原范围和全量选择，需要重新确认凭据。

`POST settings` 的 `action=storage` 修改 `months` 并保留调度授权和暂停状态，已有自动同步时新增类别要求 `consent=true`。`action=schedule` 单独修改 `auto`、`profile`、`hours`，开启或恢复需要确认。调度变更保留手动拉取使用的记录版本 `data_revision`。请求仍须携带最新 `revision`。未传 `action` 时兼容原有整组设置，首次同时启用持久保存和自动同步时使用此方式，在一个事务内校验并应用。

每日流量的类别为 `daily`，适用于 `months`、清空、查询、传输和同步范围。`POST sync` 的 `filter.kind=usage` 也会查询每日流量。任务的 `daily_failed=true` 表示官方统计查询失败。进度中的条数包含收到的官方日值，按日期覆盖已有值时仍计入处理数。

`POST statistics` 使用 `filter.kind=usage` 时，`filter.source` 可选 `combined`（默认）、`official`、`usage` 或 `estimates`。`points` 是选择后的逐日结果，`sources` 提供同日的候选读数。来源标识分别为 `official`、`usage`、`package`、`gateway`。`coverage` 描述分页明细的范围，官方日值以实际返回的日期为准。

### 旧版精简结算接口

沿用 WebUI 的管理鉴权和同源要求，`profile` 查询参数指定配置，省略时解析默认配置。响应使用现有信封，禁止缓存。

| 请求 | 行为 |
|---|---|
| `GET /api/v1/account/bills/history` | 返回 `enabled`、`months`、`revision`、`points`，不打开自助服务会话 |
| `PUT /api/v1/account/bills/history` | 提交 `enabled`、`months`、读取时的 `revision` 和可选 `include`，后者仅接受本服务当前版本签发的查询点 |
| `DELETE /api/v1/account/bills/history?revision=…` | 清空当前账号趋势，保留开关和期限 |

`GET/POST /api/v1/account/bills` 保留 `page` 和 `records`，附加 `revision`、`queried_at`、`points` 及可选 `history_warning`。每个查询点包含 `key`、`date`、`traffic_bytes`、`queried_at` 及用于首次保存的临时 `proof`。旧版精简趋势排除 `proof`、明细、费用、时长、账单号、凭据和认证材料。设置冲突返回 409，请重新加载本地状态。存储失败不影响已成功的在线查询。

## 首次使用和凭据保存

没有配置时，首页可直接扫码，也可临时使用密码、IPGW Key 或短信。先确认学号或工号。可主动选用当前在线账号，页面不会自动套用该账号或旧浏览器缓存。配置读取失败时先处理故障。

| 使用方式 | 桌面版 | 独立 WebUI、Docker |
|---|---|---|
| 普通新增 | 系统钥匙串 | 每次输入 |
| 添加同步配置 | Windows 选系统钥匙串，其余选受限文件 | 受限文件 |
| 临时登录后明确记住 | 系统钥匙串 | 服务端受限文件 |

受限文件位于运行端配置目录的 `secrets` 下，内容未加密。每次输入只保存账号和偏好。输入新凭据时默认统一身份认证密码，已有引用默认使用时确认，编辑时可以保留当前引用。网关专用的 [IPGW Key](https://ipgw.neu.edu.cn/ipgw-key/) 无法查询账单或设备，可改用扫码或本次输入[统一身份认证密码](https://pass.neu.edu.cn/tpass/pwd)。服务管理页只接收部署者提供的 WebUI 管理令牌。

- 桌面用已鉴权的 `POST /api/v1/desktop/open-help` 打开系统浏览器。`target` 仅支持 `cas_reset`、`ipgw_key` 和 `website`。其中 `website` 固定打开 [IPGW-Meta 官网](https://ipgw-meta.unbalancedcat.cn/)，接口不接受自定义地址。独立 WebUI 在访问者浏览器中打开新标签页。
- 从 `ui-v0.2.2-beta` 起，官网入口和「复制网址」使用同一个内置地址，运行时不从 GitHub About 读取网址。`ui-v0.2.1-beta` 内置的 `https://ipgw.unbalancedcat.cn/` 通过 301 永久重定向到新官网，全程使用 HTTPS。
- 新增时传 `create_only=true` 和可选 `default_if_first=true`，仅在原配置为空时自动设为默认。添加同步配置不设置默认。删除默认项时可向 `DELETE /api/v1/profiles/{name}` 传 `successor`，省略则清空。删除与接替在同一次配置提交中完成。
- 更换凭据创建新的独立条目。旧文件由用户手动清理，旧钥匙串项在同一配置文件中仍有引用时保留，其他配置文件无法判断。`cleanup_warning` 表示需要核对旧项。发生 `purpose_save_failed` 或 `commit_uncertain` 时先重新读取配置，再决定是否需要重试。用途声明与授权仍按 [ADR-0036](../architecture/decisions/ADR-0036-ui-background-authorization.md) 分开处理。
- 正式安装首次进入首页时静默建立版本基线，首次进入「套餐与账单」可关闭引导卡片。有旧版本记录的升级用户看到「本次更新」，只有账号或历史的用户看到「本版新内容」。已配置保存或同步时隐藏设置推荐。

## 一次性补齐和记录范围

在自动同步由关转开时，可选「仅这次补齐所选历史」，默认关闭。仅限已选上网明细、结算账单和缴费记录，遵守各自保存期限，可能再次取得此前清空的记录。快照及每日统计沿用原有策略。正常增量每类最多 5 页。手动拉取优先，后台首次校验和补齐共用一次认证。

- `POST /api/v1/account/history/settings` 增加可选 `backfill_once=true`。必须同时开启同步、明确同意并包含分页类别。不能用于存储编辑、重试、重新授权或周期任务。原有 `full` 仅用于手动拉取。
- 进度可返回 `backfill_once`。`policy.backfill_status` 的 `waiting`、`incomplete` 只指示等待或未完成，不授权再次执行。撤销、换来源、变更范围或退出进程即丢弃尚未执行的意图。中断后在「最近同步」选择范围并手动继续。
- `POST /api/v1/account/history/records` 的 `coverage` 独立于图表，包含已知的 `from`、`to`、`updated`、`page`、`complete`。未查或无法确认范围时可省略。部分记录提示可直接发起当前类别的全量确认。`total` 为本地筛选结果数。
- ZIP 接受旧版单字母流量单位，合并前规范化新旧记录，保留原始字节和精度。无法识别的单位仍拒绝整包导入。

## Windows 目录恢复

`GET /api/v1/system/info` 的 `data_directory_state` 可为 `uninitialized`、`ready`、`invalid` 或未提供目录时的 `unavailable`。`data_writable` 只表示配置目录通过私有权限校验且可写。目录尚未初始化时该值为 `false`，界面显示中性提示。只读探测不会创建缺失目录。

1. 先退出使用该目录的客户端，保留原目录及文件。在「查看修复步骤」核实实际路径。不要公开上传目录、数据库或 ZIP。
2. 可指定新的 `--config` 路径启动，选择尚不存在的专用父目录，让程序创建私有目录。保留旧文件，确认新目录可用后再决定如何恢复所需配置。
3. 如需保留原路径，在目录属性的「安全 → 高级」检查所有者和继承，确认目录归当前用户所有，取消继承并仅给本人完全控制。先确认目标为自己的专用目录，遇到重解析点或受组织管理的路径请联系管理员。
4. 回到提示卡点击「重新检查」。若历史或用途记录初始化失败，修复后重新启动并复查。程序不会替用户改写异常目录权限、删除或迁移旧数据。
