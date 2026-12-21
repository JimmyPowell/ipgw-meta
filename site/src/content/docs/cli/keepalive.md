---
title: 保活与无人值守
description: 选择可信凭据来源，设置查询间隔和用户服务。
---

## 前台运行

仅在你有权管理的机器和账号上使用。先按[无人值守指南](/guides/security/#无人值守)准备 `server` 配置，确认其绑定的是 Gateway Key 引用。使用校园密码时改选 `--method password`。只接受 `env` 或受限 `file` 引用。

```bash
ipgw-meta keepalive run --profile server --method key --interval 60
```

启动时立即检查，目标已在线就继续观察，离线才登录。每轮完成后等待 15 至 3600 秒的整数间隔，默认 60 秒。网络故障时逐渐延长等待，默认上限 300 秒。示意过程为离线、登录、在线、等待。Ctrl-C 返回 130，保留当前会话。

## 生成 Linux 用户服务

```bash
ipgw-meta keepalive systemd --profile server --method key --interval 60
```

这条命令只生成用户服务文本。先核对输出里的程序路径、运行用户和凭据来源，再按自己的服务管理流程安装。非 Linux 返回 2。默认 `Restart=no`，需要先处理失败原因。

## 为什么停止

同一出口被占用、配置目标改变或锁不可用时返回 2。认证拒绝返回 4，其他账号在线返回 5，即使配置允许换号也不会替换它。`--json` 只在结束时写一个对象，运行提示走标准错误。
