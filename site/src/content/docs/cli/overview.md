---
title: 命令行概览
description: 如何选择入口、版本和输出方式。
---

已安装客户端时，建议先用 `ipgw-meta`。它直接进入现代命令行，无参数时只读，不会自动登录。`ipgw` 根据安装时的默认模式转发。`ipgw-legacy` 为原来的脚本保留，直接运行可能登录。

## 从任务开始

- 第一次使用先[安装命令行](/getting-started/cli/)，再按[快速上手](/cli/start/)核对网络和账号。
- 已经知道命令名可查[完整语法](/cli/commands/)。文中的账号、出口和结果都是虚构示意，示意结果仅说明含义。
- 管理服务器请先读[无人值守的条件](/guides/security/#无人值守)，再决定是否启用[保活](/cli/keepalive/)。

## 帮助和版本

```bash
ipgw-meta --version
ipgw-meta help login
ipgw-meta profile edit --help
```

第一条应显示 `IPGW-Meta v1.9.6`，后两条分别显示登录和编辑配置的可用选项。各层可用 `-h`，查看帮助与版本均无需联网。输出版本与预期不符时先检查调用路径。

## 查看横幅

```bash
ipgw-meta logo --style ascii
```

`-s` 可选 `pixel`、`shade`、`ascii` 或 `all`，省略时随机。宽度优先取正整数 `COLUMNS`，再读终端，最后按 100 列。空间较小时只保留字标或单行标题，禁用颜色时显示纯文本版本。
