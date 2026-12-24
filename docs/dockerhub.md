# IPGW-Meta WebUI (`ipgw-web`)

东北大学（NEU）非官方校园网认证无头 WebUI 与多网卡自动重连服务，面向 NAS（极空间 / 群晖 / 威联通）、软路由与 Linux 服务器。

- **多架构镜像**：原生支持 `linux/amd64` 与 `linux/arm64`
- **镜像源**：
  - Docker Hub：`unbalancedcat/ipgw-meta`
  - GHCR：`ghcr.io/unbalancedcat/ipgw-meta/ipgw-web`
- **核心能力**　使用统一身份认证密码、扫码、短信或 [IPGW Key](https://ipgw.neu.edu.cn/ipgw-key/) 登录校园网。按出口查看状态、配置自动重连或管理在线设备。IPGW Key 仅可用于网关登录。
- **流量与账单**　支持全年热力图、结算趋势、月度缴费和按账号保存历史。流量按十进制 GB 显示，原始字节数不变。查看[示例界面](https://github.com/UnbalancedCat/ipgw-meta/blob/main/docs/reference/webui.md#界面一览)。
- **版本核对**　在「设置与安全 → 版本与安全更新」查看 WebUI 和内置内核版本，手机端从「系统 → 关于」进入。[官网](https://ipgw-meta.unbalancedcat.cn/)提供在线体验和部署指南。

---

## 快速开始（Docker Compose 推荐）

新建 `docker-compose.yml`：

```yaml
services:
  ipgw-web:
    image: unbalancedcat/ipgw-meta:${IPGW_IMAGE_TAG:-beta}
    container_name: ipgw-web
    restart: unless-stopped
    # 推荐 host 网络模式：容器可直接枚举宿主机真实网卡并完成校园网认证
    network_mode: host
    environment:
      TZ: ${TZ:-Asia/Shanghai}
      PUID: ${PUID:-1000}
      PGID: ${PGID:-1000}
      IPGW_WEB_PORT: ${IPGW_WEB_PORT:-19234}
      IPGW_WEB_LISTEN: "0.0.0.0:${IPGW_WEB_PORT:-19234}"
      # 必填：请填入至少 12 位的真实随机字符串（不要直接填 $(openssl rand -hex 24)）
      IPGW_WEB_TOKEN: "${IPGW_WEB_TOKEN:?Please set a strong random IPGW_WEB_TOKEN in .env}"
      # 置于 HTTPS 反向代理后时启用，并填写反向代理实际连接容器的 IP 或 CIDR
      # IPGW_WEB_TRUST_PROXY: "true"
      # IPGW_WEB_TRUSTED_PROXIES: "127.0.0.1"
      # 可选：采用 env 凭据托管模式时取消注释：
      # IPGW_PASSWORD: "${IPGW_PASSWORD:-}"
    volumes:
      - ./data:/data
    command: ["--keepalive"]
```

在同目录创建 `.env`（命令行先运行 `openssl rand -hex 24` 生成随机 Token）：

```env
IPGW_IMAGE_TAG=beta
IPGW_WEB_PORT=19234
TZ=Asia/Shanghai
PUID=1000
PGID=1000
IPGW_WEB_TOKEN=替换为真实随机字符串
```

这是部署者设置的 **WebUI 管理令牌**，请勿填写学校密码或 IPGW Key。保护好 `.env`，不要将其提交到仓库。示例使用宿主机网络并监听所有 IPv4 接口，请限制端口访问范围，通过 HTTPS 反向代理远程访问。

示例的 `command: ["--keepalive"]` 显式启用后台重连。独立运行 `ipgw-web` 时该参数默认关闭。已有保存的规则优先，升级前请核对其账号和出口。保活与账单自动同步分别控制。

```bash
docker compose up -d
```

---

## 镜像标签策略与升级

| 标签 | 说明 |
|---|---|
| `beta` | 预发布浮动标签，自动指向最新 `ui-v*` 预发布版本（正式版发布时不会更新 `beta`） |
| `latest` / `X.Y` | 正式版浮动标签（正式版发布后启用） |
| `0.2.3-beta` | 固定版本示例，对应 `ui-v0.2.3-beta` 和内核 `v1.9.6`。请在所选仓库的标签列表中确认镜像已经发布后再使用 |
| `sha-<7位提交>` | 按 Git 提交精确锚定的不可变标签 |

从 [Docker Hub 的标签列表](https://hub.docker.com/r/unbalancedcat/ipgw-meta/tags) 选择已发布标签，写入 `.env` 的 `IPGW_IMAGE_TAG`。若使用浮动标签，升级时手动拉取并重建容器。保留原来的数据卷。

```bash
docker compose pull && docker compose up -d
```

---

## 环境变量一览

| 变量名 | 默认值 | 说明 |
|---|---|---|
| `IPGW_WEB_TOKEN` | **必填** | WebUI 管理员访问令牌（绑定非回环地址时至少 12 位） |
| `IPGW_WEB_PORT` | `19234` | 服务监听端口（同时用于容器健康检查） |
| `IPGW_WEB_LISTEN` | `0.0.0.0:19234` | 监听地址与端口 |
| `IPGW_WEB_TRUST_PROXY` | `false` | 启用反代支持，识别 `X-Forwarded-Host`、`X-Forwarded-Proto` / `X-Forwarded-Scheme` 和标准 `Forwarded`。`IPGW_WEB_TRUST_PROXY_HTTPS` 是兼容别名，优先使用 `IPGW_WEB_TRUST_PROXY`。 |
| `IPGW_WEB_TRUSTED_PROXIES` | 空 | 逗号分隔的代理 IP 或 CIDR，按直接连接的来源地址匹配。启用反代支持时，留空会信任任意直接连接发送的代理头。 |
| `IPGW_WEB_ALLOWED_ORIGINS` | 空 | 用于写入请求的来源或域名白名单。支持逗号分隔，可指定协议、端口或子域通配（如 `https://*.zspace.cn`）。禁止裸 `*`。 |
| `IPGW_WEB_CLICKJACKING_PROTECTION` | `true` | 发送 `X-Frame-Options: DENY` 和 CSP `frame-ancestors 'none'`。确需通过 NAS 门户的 iframe 嵌入时可设为 `false`。 |
| `IPGW_WEB_CONFIG` | `/data/ipgw-web.yaml` | WebUI 非秘密服务端配置路径。 |
| `PUID` / `PGID` | `1000` / `1000` | 主进程运行 UID/GID（禁止设为 `0`）；启动时自动收紧 `/data` 属主与 `0700` 权限后降权运行 |
| `XDG_CONFIG_HOME` | `/data/.config` | 当前用户的配置根目录，自动重连的保活锁位于其下的 `ipgw-meta-locks`。改到其他位置时须可由运行用户写入，并支持文件锁 |
| `IPGW_PASSWORD` | 无 | 可选，用于 `env` 凭据托管模式（也可自定义其他变量名） |
| `TZ` | `Asia/Shanghai` | 容器时区 |

---

## NAS 图形化部署与常见问题

### 1. 极空间 / 群晖等图形化 Compose 填 `IPGW_WEB_TOKEN`
先在终端运行 `openssl rand -hex 24` 生成随机串，再填入环境变量并重建容器。图形化 Compose 界面会将 `$(openssl rand -hex 24)` 原样保存为 Token。

### 2. `/data` 目录权限与 `config directory is not owned by the current user`
`ipgw-web` 严格校验配置目录属主必须为当前运行用户且其他用户不可写（`0700`）：
- **新版镜像**：入口脚本默认按 `PUID`/`PGID`（默认 `1000:1000`）自动执行 `chown` + `chmod 700 /data` 并以非 root 降权启动，无需手动处理。
- **手动兜底（如旧版镜像或显式 `--user` 启动）**：进入容器 `root` 终端执行：
  ```sh
  chown -R 1000:1000 /data && chmod 700 /data
  ```
  （旧版 `0.1.0-beta.3` 可执行 `chown -R ipgw:ipgw /data && chmod 700 /data`。）

### 3. 自动重连规则显示「无法取得保活锁」
`0.2.0-beta` 至 `0.2.3-beta` 镜像未设置可写的锁目录，降权运行后规则会全部暂停。可更新到包含修复的镜像，或在 Compose 的 `environment` 中加入 `XDG_CONFIG_HOME: /data/.config` 并重建容器。仍有提示时，检查 `/data` 所在文件系统是否支持文件锁。

### 4. Docker 容器无系统钥匙串（`keyring`）
容器新增账号默认使用「每次输入」，仅保存账号及偏好。需要自动重连或自动同步时，另选以下来源并明确选择统一身份认证密码（CAS）。

- **受限文件**（`file`）保存在服务端 `/data/secrets/`，权限为 `0600`，内容未加密。
- **环境变量**（`env`）由部署者提供。重建容器前配置对应变量，在界面中只填变量名，切勿将真实值写入共享示例或日志。

在「设置与安全 → 账单与历史」中按账号选择持久保存类别和期限，再按需授权自动同步。两项默认关闭。仅关闭同步会保留历史。历史保存在服务端的 `/data` 数据卷中，未加密，同一实例的管理员可以查看。请限制目录访问权限并妥善保管导出的 ZIP。容器停止期间不会同步。

### 5. 局域网明文 HTTP 凭据写保护
通过 HTTPS 反向代理访问远程 WebUI。对于非回环明文 HTTP，服务会拒绝通过网页表单写入凭据。

---

## 反向代理与访问安全

WebUI「设置与安全 → 反向代理与访问安全」可热修改反代支持、受信任代理、来源白名单和点击劫持保护，保存时写入数据卷中的 `/data/ipgw-web.yaml`。启动时命令行参数优先于环境变量，其次是 YAML 和默认值。由启动参数或环境变量覆盖的安全项在界面中锁定。手动改 YAML 或监听参数需重启服务，修改 Compose 环境变量需重建容器。WebUI 管理令牌通过环境变量或 `--token-file` 提供。

### Nginx Proxy Manager

1. 确保代理对浏览器提供 HTTPS。在 Compose 的 `environment` 中设置 `IPGW_WEB_TRUST_PROXY: "true"`，将 `IPGW_WEB_TRUSTED_PROXIES` 设为代理连接容器所用的 IP 或 CIDR，再重建容器。也可在未被启动参数或环境变量覆盖时通过 WebUI 保存。
2. 若 NPM 与 `ipgw-web` 位于同一台 NAS，转发目标建议填 **NAS 内网 IP + `19234`**，避免 DDNS 回环问题。如果代理改写 Host 且不透传 `X-Forwarded-Host`，在 `IPGW_WEB_ALLOWED_ORIGINS` 或 WebUI 中添加浏览器使用的 HTTPS 来源。
3. **NPM 非标准 HTTPS 端口（如 `:8443`）与 SSE 必配**：
   - NPM 默认 `proxy_set_header Host $host;` 会丢弃端口号，导致浏览器 `Origin`（含 `:8443`）与 `Host` 不一致，触发 `cross-origin mutating request rejected`。
   - **正确做法**：保持 NPM **「自定义位置」为空**，在 **「高级（Advanced）」** 标签页粘贴以下配置并保存：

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

   - **避坑提示**：
     - `proxy_pass` 末尾**不要加 `/`**；
     - 不要在 NPM「高级」裸写 `proxy_set_header`（会被默认 `location /` 覆盖）；
     - 不要在 NPM「自定义位置 `/`」里添加 `proxy_set_header Host $http_host;`（会与模板自带的 `Host $host` 冲突，发送两个 `Host` 头导致后端返回 `400 Bad Request`）；
     - 不要写 `location ^~ /`（会触发 Nginx `duplicate location "/"` 导致站点离线）；
     - `proxy_buffering off;` 用于保证 `/api/v1/events` SSE 实时状态推送不被缓冲。

---

## 文档与源码

- GitHub 仓库：<https://github.com/UnbalancedCat/ipgw-meta>
- WebUI 与桌面端完整参考：<https://github.com/UnbalancedCat/ipgw-meta/blob/main/docs/reference/webui.md>
- 无头服务器与网络排障手册（含 Clash/Mihomo TUN 代理配置）：<https://github.com/UnbalancedCat/ipgw-meta/blob/main/docs/runbooks/headless-auth.md>
- 安全边界规范：<https://github.com/UnbalancedCat/ipgw-meta/blob/main/docs/architecture/security.md>
