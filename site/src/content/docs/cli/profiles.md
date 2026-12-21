---
title: 账号与配置
description: 创建、编辑、迁移或导出配置，避免把秘密带到新机器。
---

## 查看与选择

```bash
ipgw-meta profile list
ipgw-meta profile show campus
ipgw-meta profile default campus
```

依次列出名称、查看指定配置、写入默认选择。`show` 不传名称时查看默认项。示意结果为列表中有 `campus` 和 `server`，切换后默认项为 `campus`。选择配置不会改变当前网关会话。

## 新建与编辑

```bash
ipgw-meta profile add campus --username 20260001 --credential-provider prompt
ipgw-meta profile edit campus --qr-provider wechat --switch refuse
```

第一条建立交互询问的配置。桌面省略 provider 时默认尝试系统密钥库，需要真实终端。`env` 和 `file` 通过 `--credential-ref` 引用变量名或受限文件的绝对路径。不要把凭据值放在命令中。

第二条把默认扫码渠道改为微信，换号策略设为拒绝。`--network-bind-ip` 固定出口，`--clear-bind-ip` 清除绑定。`--clear-qr-provider` 清空扫码偏好。设置和清空同一字段不能并用。`--default` 可同时设为默认项。凭据轮换使用 `--rotate-credential`，先查 `profile edit --help` 确认当前存储方式支持。

`profile remove NAME` 删除指定配置，原系统密钥库项、环境变量或凭据文件需另行管理。删除前请停止使用该配置的保活任务。

## 迁移旧配置

```bash
ipgw-meta profile migrate
```

先核对来源和目标名称，再按交互提示选择凭据存储和确认。非交互迁移需 `--yes` 并逐项传 `--credential PROFILE=PROVIDER`，选择环境变量或受限文件。成功后应能看到备份位置。冲突时先看[备份和恢复](/getting-started/migration/#检查冲突与备份)。

## 跨机导入导出

```bash
ipgw-meta profile export profiles.json --profile campus
ipgw-meta profile import profiles.json
```

第一条在源机器导出单项，改用 `--all` 则导出全部。第二条在目标机只预览，例如新增 1 项、跳过 0 项。`--skip-existing` 跳过重名项，逐项用 `--credential campus=prompt` 重新绑定，核对后加 `--yes` 提交。不要通过聊天转发导出文件。
