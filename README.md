<div align="center">
<img src="website/public/avatar-circle.png" width="96" alt="Rihha avatar">

<h1>Rihha</h1>

[![License: AGPL-3.0-only](https://img.shields.io/badge/License-AGPL--3.0--only-blue.svg)](LICENSE)
[![Latest Release](https://img.shields.io/github/v/release/iroha3/rihha)](https://github.com/iroha3/rihha/releases)
[![Docs](https://img.shields.io/badge/docs-iroha3.github.io%2Frihha-e8634c)](https://iroha3.github.io/rihha/)

[使用指南](https://iroha3.github.io/rihha/) · [更新日志](https://github.com/iroha3/rihha/releases) · [问题反馈](https://github.com/iroha3/rihha/issues) · [English](README_en.md)

</div>

**极简的滴答清单（`dida-cli`）× `pi` 异步人机协作系统。**

以 [滴答清单](https://dida365.com) 作为跨端人机控制面，以 [`Pi Agent`](https://pi.dev) 作为带持久化会话的自治执行体，通过零依赖的单二进制进程 [Rihha](https://iroha3.github.io/rihha/) 连接两者：**把任务卡片拖进看板，智能体自动推进任务。**

![Rihha demo](website/public/demo.gif)

## 快速开始

### 1. 前置依赖
1. 安装 [`Pi Agent`](https://pi.dev) 并确认 `pi --version` 可用。
2. 安装 [`dida-cli`](https://help.dida365.com/articles/7464976698707017728) 并通过 `dida-cli auth login` 登录。你可以把 `dida-cli` 登录到专门的 Bot 账号，并在滴答清单 App 里把它拉进你的看板，解锁 Bot 头像运行态与原生人类推送通知。

### 2. 安装 / 构建

从 [GitHub Releases](https://github.com/iroha3/rihha/releases) 下载预编译二进制，或参见 [安装与构建](https://iroha3.github.io/rihha/guide/build) 从源码构建。

### 3. 初始化并运行

```bash
rihha init    # 交互式向导
rihha run     # 启动常驻轮询循环（OS 文件锁防双开）
```

完整命令见 [命令行参考](https://iroha3.github.io/rihha/reference/cli)，看板列语义与日常用法见 [看板协议与日常用法](https://iroha3.github.io/rihha/guide/kanban-workflow)。

## License

本项目基于 [AGPLv3](LICENSE) 协议开源。

© 2026 iroha3. All rights reserved.
