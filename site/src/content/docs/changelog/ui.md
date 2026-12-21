---
title: 桌面端与 WebUI 更新日志
description: 桌面客户端、独立 WebUI 与 Docker 的版本历史、升级说明和下载入口。
---

## 桌面客户端与 WebUI

### ui-v0.2.3-beta

2026-12-21 · [发布说明与下载](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/ui-v0.2.3-beta) · [桌面安装](/getting-started/desktop-gui/) · [WebUI 与 Docker](/getting-started/web-docker/)

- [手机 WebUI](/getting-started/web-docker/#在手机上切换页面) 换用液态玻璃底栏。按住拖动可预览选项，松手后切换分组。顶部标题更大，当前标题会自动滚动到可见位置。
- 全屏浏览、从主屏幕启动或收起浏览器工具栏时，底栏会为系统手势留出空间。导航适配减少动态效果、降低透明度和高对比度设置。
- 修复部分浏览器强制深色模式时浅色主题的文字和图标看不清的问题。
- 修复连续打包时部分平台的独立 `ipgw-web` 误报源码有本地改动的问题。

内置协议内核更新到 `v1.9.6`。升级时请保留原配置和数据目录。使用 Docker 时请[拉取新镜像并重建容器](/getting-started/web-docker/#更新-docker-镜像)。

### ui-v0.2.2-beta

2026-12-20 · [发布说明与下载](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/ui-v0.2.2-beta) · [桌面安装](/getting-started/desktop-gui/) · [WebUI 与 Docker](/getting-started/web-docker/)

桌面端和 WebUI 的「IPGW-Meta 官网」入口及「复制网址」已改用 [ipgw-meta.unbalancedcat.cn](https://ipgw-meta.unbalancedcat.cn/)。旧版客户端和书签中的 `ipgw.unbalancedcat.cn` 会自动跳转到新地址。内置协议内核仍为 `v1.9.5`。

同时上线的搜索、终端演示和下载区改进见[官网早期更新](/changelog/site/#早期更新)。

### ui-v0.2.1-beta

[发布说明与下载](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/ui-v0.2.1-beta) · [桌面安装](/getting-started/desktop-gui/) · [WebUI 与 Docker](/getting-started/web-docker/)

- 在「设置与安全」的「版本与安全更新」卡片中可直接打开 [IPGW-Meta 官网](/)。手机上请前往「系统 → 关于」。
- [账单日期选择器](/guides/devices-and-billing/)会根据窗口位置调整展开方向。小窗口中也能查看最后一周并使用「取消」「确定」。常用范围保留今天、近 7 天、近 30 天和全部。
- 手机「关于」页与侧栏统一显示开发版（DEV）和测试版（BETA）标识。
- 修复日志达到 500 条后自动滚动停止的问题。开启自动滚动后，新日志只带动日志列表滚动。

本版内置协议内核仍为 `v1.9.5`。从 `ui-v0.2.0-beta` 升级时，保留原配置和数据目录。

### ui-v0.2.0-beta

2026-12-18 · [发布说明与下载](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/ui-v0.2.0-beta) · [桌面安装](/getting-started/desktop-gui/) · [WebUI 与 Docker](/getting-started/web-docker/)

- 「套餐与账单」新增[全年流量热力图、结算趋势和月度缴费统计](/guides/devices-and-billing/)。流量改用十进制 GB，原始字节数不变。
- 可按账号选择历史保存范围、期限和自动同步，支持 ZIP 导入导出。首次使用默认关闭持久保存和自动同步。
- 区分 CAS 密码与 IPGW Key 的用途。[自动重连](/guides/network-and-reconnect/)暂停时可查看原因、重新授权或手动恢复。
- 修复 Windows 首次启动权限异常、旧账单导入失败、设备下线后首页状态滞后和侧栏收起时图标移位。

本版内置协议内核 `v1.9.5`。从旧版升级时，先退出旧实例并保留原数据目录。使用脚本触发自动重连的用户请核对[接口变化与升级须知](/guides/upgrade-020/)。

### ui-v0.1.6-beta 至 ui-v0.1.16-beta

2026 年 12 月 · [ui-v0.1.16-beta 发布说明与下载](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/ui-v0.1.16-beta)

这一轮更新加入手机浏览器布局与横滑切页、桌面 Mini 模式、Linux 托盘快控选择和 Debian / Ubuntu 桌面安装包。账号与自动重连规则可直接编辑，注销时可指定本机出口。界面更新检查只跟随 UI 版本线。

### ui-v0.1.5-beta

2026-12-04 · [发布说明与下载](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/ui-v0.1.5-beta)

升级至 Go 1.27 和 Alpine 3.25，更新构建依赖，加固 Docker 镜像，并更新桌面端与 WebUI 截图。

### ui-v0.1.4-beta

2026-12-04 · [发布说明与下载](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/ui-v0.1.4-beta)

镜像支持用 `PUID` / `PGID` 指定运行身份，并在启动时修正数据目录权限后降权运行。同步 Docker Hub 发布说明，调整桌面端和 WebUI 的界面细节。

### ui-v0.1.0-beta.1 至 beta.3

2026-12-03

- [ui-v0.1.0-beta.3](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/ui-v0.1.0-beta.3) 加入应用内更新和跨平台卸载，完善界面文案与截图。
- [ui-v0.1.0-beta.2](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/ui-v0.1.0-beta.2) 增加轮转日志、目录与备份管理，以及独立的自动重连页。
- [ui-v0.1.0-beta.1](https://github.com/UnbalancedCat/ipgw-meta/releases/tag/ui-v0.1.0-beta.1) 首发基于 Wails v3 的桌面客户端与纯 Go 无头 WebUI，同时提供 Docker Compose 部署。
