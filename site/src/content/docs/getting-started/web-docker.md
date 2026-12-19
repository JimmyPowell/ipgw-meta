---
title: NAS 与 Docker WebUI
description: 用 Docker Compose 在 NAS 或软路由部署 WebUI，或在本机直接运行 ipgw-web，并配置 HTTPS 访问。
---

`ipgw-web` 在接入校园网的 NAS、软路由或服务器上运行，用电脑或手机浏览器管理**服务所在机器**的校园网连接、[自动重连](/guides/network-and-reconnect/)和[账单历史](/guides/devices-and-billing/)。Docker 镜像支持 Linux amd64 和 arm64。也可单独安装内嵌网页的纯 Go 程序。

<a href="/#demo" data-demo-scene="mobile">体验移动 WebUI</a>

## 用 Docker Compose 部署

首页[下载与安装](/#install)中的「Docker」命令只拉取镜像。启动服务时请在 `.env` 中使用同一镜像标签。以下以 `0.2.0-beta` 为例，其他版本请选对应的 Compose 模板和标签。

1. 将仓库的 [docker-compose.yml](https://raw.githubusercontent.com/UnbalancedCat/ipgw-meta/ui-v0.2.0-beta/docker-compose.yml) 和 [.env.example](https://raw.githubusercontent.com/UnbalancedCat/ipgw-meta/ui-v0.2.0-beta/.env.example) 下载到 NAS 上的独立目录。
2. 将 `.env.example` 复制为 `.env`，限制为部署者可读写。要固定到 `ui-v0.2.0-beta` 对应的镜像，设置 `IPGW_IMAGE_TAG=0.2.0-beta`。保留 `beta` 会在拉取时跟随最新测试版。用密码管理器生成至少 12 个字符的强随机令牌，在 `.env` 中设置为 `IPGW_WEB_TOKEN`。这是 WebUI 管理令牌，请勿填写学校密码或 IPGW Key。
3. 模板使用 `network_mode: host`，容器可枚举宿主机网卡，默认在所有接口监听 `19234`。启动前限制端口访问范围，按下文配置 HTTPS 反向代理。模板显式开启 `--keepalive`，已有重连规则优先，升级时请先核对规则。
4. 启动服务，再用配置好的 HTTPS 地址打开 WebUI，输入管理员令牌登录控制台。

   ```bash
   docker compose up -d
   ```

默认使用 Docker Hub 的 `unbalancedcat/ipgw-meta:beta`。如需改用 GHCR，把 Compose 的 `image` 改为 `ghcr.io/unbalancedcat/ipgw-meta/ipgw-web:${IPGW_IMAGE_TAG:-beta}`。默认端口为 `19234`，用 `IPGW_WEB_PORT` 可一起调整监听端口和容器健康检查端口。

:::note
模板把宿主机的 `./data` 挂载到容器的 `/data`，用于保留配置和运行数据。镜像启动时按 `PUID` / `PGID` 调整目录属主和 `0700` 权限，再以非 root 用户运行。两项默认都是 `1000`，按 NAS 用户的 ID 调整时请选择非零值。容器内新增配置默认每次输入。需要自动重连时，可用受限文件或环境变量中的 CAS 密码，单独授权。
:::

## 为跨设备访问配置 HTTPS

- 用 Caddy、Nginx 或 Nginx Proxy Manager 提供 HTTPS，再转发到 WebUI 的 `19234` 端口。让后端端口只对代理可达，浏览器从 HTTPS 入口提交令牌或校园网凭据。
- 将 `.env` 中的 `IPGW_WEB_TRUST_PROXY` 设为 `true`，并将 `IPGW_WEB_TRUSTED_PROXIES` 限定为代理实际连接服务时使用的来源 IP 或 CIDR。启用代理支持却留空地址范围会信任任意来源的代理头。
- 代理需要覆盖 `X-Forwarded-Proto` 为 `https`，并保留浏览器访问的完整主机名和端口。修改后重建容器。命令行或环境变量覆盖的设置会在「设置与安全 → 反向代理与访问安全」中锁定。详见[反向代理与访问安全](https://github.com/UnbalancedCat/ipgw-meta/blob/ui-v0.2.0-beta/docs/dockerhub.md#反向代理与访问安全)。

:::caution
请勿通过明文 HTTP 提交管理令牌、账号密码或 IPGW Key。实例管理员可以读取服务端保存的账单历史和未加密的受限文件。共享 WebUI 前请核对访问范围。
:::

## 直接安装纯 Go WebUI

在首页[下载与安装](/#install)选择「独立 WebUI」和运行服务的平台。支持 Windows x64、macOS Apple Silicon、Linux x64 和 Linux ARM64。复制在线安装命令到目标设备的 PowerShell 或 Bash，确认来源后执行。命令会下载并运行所示版本的安装脚本，已指定只安装 WebUI。

[离线安装](/faq/#无法访问-github-时如何离线安装)可直接下载对应压缩包和同版本的 `SHA256SUMS`，核对压缩包的 SHA-256，匹配后解压。Windows 运行 `ipgw-web.exe`，Linux 和 macOS 运行 `ipgw-web`。

如需先检查脚本，再由脚本联网下载并校验压缩包，请下载对应系统的安装脚本和同版本的 `SHA256SUMS`，按[安装说明](/getting-started/desktop-gui/#使用安装脚本)核对脚本的 SHA-256。以下以 [ui-v0.2.0-beta](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/ui-v0.2.0-beta) 为例，使用其他版本时同步替换版本参数。

**Windows PowerShell**

```powershell
.\install-ui.ps1 -Version ui-v0.2.0-beta -Component web
```

**Linux 与 macOS**

```bash
bash ./install-ui.sh --version ui-v0.2.0-beta --component web
```

通过脚本安装后，运行下方命令启动服务。Windows 用户请先重新打开终端。Linux 或 macOS 上如果 `~/.local/bin` 还没加入 `PATH`，可用 `~/.local/bin/ipgw-web` 启动。

```bash
ipgw-web
```

在本机浏览器里可打开 `localhost:19234` 查看界面。服务默认只监听本机回环地址。直接运行时默认不启用 `--keepalive`，已保存的规则仍会生效。跨设备访问前配置管理令牌和 HTTPS 入口。如需改监听地址或从文件读取管理员令牌，见 [WebUI 启动参数](https://github.com/UnbalancedCat/ipgw-meta/blob/ui-v0.2.0-beta/docs/reference/webui.md#启动参数与环境变量)和 [WebUI 安全边界](https://github.com/UnbalancedCat/ipgw-meta/blob/ui-v0.2.0-beta/docs/architecture/security.md#sec-webui-001webui-与保活安全边界)。

## 更新 Docker 镜像

使用浮动标签 `beta` 时，拉取新镜像并重建容器。需要固定版本时，在 `.env` 中给 `IPGW_IMAGE_TAG` 填入具体标签，例如 `0.2.0-beta`。升级前保留 `./data` 挂载和原有 `.env` 配置。

```bash
docker compose pull && docker compose up -d
```
