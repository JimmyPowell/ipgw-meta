---
title: 换机与旧版迁移
description: 用 CLI 跨机导入导出 IPGW-Meta 账号配置，或从 neucn/ipgw 迁移旧配置。
---

已经使用 IPGW-Meta 时，可用 `v1.9.5` 的[导入导出功能](#把账号配置转到另一台电脑)换机。从原版 `neucn/ipgw` 升级，请直接看[旧配置迁移](#运行交互迁移)。

## 把账号配置转到另一台电脑

每份账号配置称为一个 Profile。以下示例将 `campus` 转移到新电脑，并将凭据方式设为每次登录时输入。

1. 在原电脑导出到一个尚不存在的文件。要导出全部配置，将 `--profile campus` 换成 `--all`。

   ```bash
   ipgw-meta profile export profiles.json --profile campus
   ```

2. 文件含账号信息，请通过私有渠道传到目标电脑。先运行预览，核对将要新增的配置和同名冲突。

   ```bash
   ipgw-meta profile import profiles.json
   ```

3. 为每个新增配置指定凭据方式，确认后再提交。目标机已有同名配置会阻止整批导入，可加 `--skip-existing` 跳过同名项。

   ```bash
   ipgw-meta profile import profiles.json --credential campus=prompt --yes
   ipgw-meta profile list
   ```

4. 在新电脑重新设置网卡绑定和凭据。要使用系统钥匙串，运行 `ipgw-meta profile edit campus --credential-provider keyring` 并按提示操作。

配置交换文件不含凭据、凭据引用、网卡地址和换号授权。导入后默认使用系统路由，拒绝自动换号。桌面端和 WebUI 的自动重连与账单同步需在目标机重新授权。账单历史请另行[导出和导入 ZIP](/guides/devices-and-billing/#保存和自动同步)。

## 运行交互迁移

1. 先[安装新版 CLI](/getting-started/cli/)，以保存旧 `~/.ipgw` 文件的同一系统用户打开终端。 运行 `ipgw -V` 和 `ipgw-meta -V` 确认版本。若仍指向旧程序，请先[调整终端的查找顺序](/getting-started/cli/#升级后仍显示旧版本)，保留原配置文件。
2. 运行迁移命令，查看脱敏预览，核对来源、配置名和冲突提示。

   ```bash
   ipgw-meta profile migrate
   ```

3. 按提示为每个待迁移账号选择下表的凭据方式，再核对最终预览并确认。在桌面上，如果来源中有可导入的旧密码，优先选择 `keyring`。
4. 用 `ipgw-meta profile list` 确认账号已导入。有多份配置时，可用 `ipgw-meta profile default campus` 设定默认项，把 `campus` 换成实际配置名。接入校园网后，按所选方式[登录](/guides/auth-methods/)，再运行 `ipgw-meta status` 确认在线账号。

## 选择凭据存储位置

| 方式 | 迁移时会做什么 |
| --- | --- |
| `keyring` | 确认后把可导入的旧密码写入新的系统凭据项，例如 macOS 钥匙串（Keychain）、Windows 凭据管理器（Credential Manager）或可访问的 Linux Secret Service。 |
| `file` | 只登记绝对文件路径。请单独准备凭据文件，Unix 权限设为 `0600`，Windows 用 ACL 限制为当前用户及必要系统主体。 |
| `env` | 只登记环境变量名，由运行客户端的环境提供变量值。 |
| `prompt` | 保存登录时再询问的设置，适合在交互终端每次手动输入。 |

:::note
NAS、容器和未解锁的系统会话可能无法访问凭据库，此时可选择 `file` 或 `env`。非交互迁移需要 `--yes`，并为每个待处理的 Profile 提供一个明确的 `env` 或绝对 `file` 映射。查看 [CLI 迁移参数](https://github.com/UnbalancedCat/ipgw-meta/blob/main/docs/reference/cli.md#迁移旧配置)。
:::

## 检查冲突与备份

迁移遇到同名配置冲突时，先根据预览核对现有配置，再处理冲突并重跑。成功后，终端会报告受限备份的位置，通常在新配置目录的 `migration-backups/` 下。

:::caution
旧配置及其完整备份可能仍含可还原的密码。请保存在只有自己可访问的位置，确认新版可用且无需回退后再清理。新版 `config.yaml` 记录的是凭据引用。查看[配置迁移手册](https://github.com/UnbalancedCat/ipgw-meta/blob/main/docs/operations/config-migration.md)。
:::
