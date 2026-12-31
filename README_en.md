<div align="center">
<img src="website/public/avatar-circle.png" width="96" alt="Rihha avatar">

<h1>Rihha</h1>

[![License: AGPL-3.0-only](https://img.shields.io/badge/License-AGPL--3.0--only-blue.svg)](LICENSE)
[![Latest Release](https://img.shields.io/github/v/release/iroha3/rihha)](https://github.com/iroha3/rihha/releases)
[![Docs](https://img.shields.io/badge/docs-iroha3.github.io%2Frihha-e8634c)](https://iroha3.github.io/rihha/)

[Docs](https://iroha3.github.io/rihha/) · [Changelog](https://github.com/iroha3/rihha/releases) · [Issues](https://github.com/iroha3/rihha/issues) · [中文](README.md)

</div>

**Minimalist async human-agent collaboration built on Dida365 (`dida-cli`) + `pi`.**  

Built on [Dida365](https://dida365.com) as the cross-device human-agent control plane and [`Pi Agent`](https://pi.dev) as the autonomous executor with persistent sessions, the zero-dependency single-binary process [Rihha](https://iroha3.github.io/rihha/) connects the two: **drag a task card into the board and the agent moves the task forward automatically.**

![Rihha demo](website/public/demo.gif)

## Quick Start

### 1. Prerequisites
1. Install [`Pi Agent`](https://pi.dev) and verify `pi --version`.
2. Install [`dida-cli`](https://help.dida365.com/articles/7464976698707017728) and authenticate via `dida-cli auth login`. You can log `dida-cli` into a dedicated Bot account and invite it to your Kanban board in the Dida365 app to unlock live Bot-avatar execution status and native human push notifications.

### 2. Install / Build

Download a prebuilt binary from [GitHub Releases](https://github.com/iroha3/rihha/releases), or see [Install & Build](https://iroha3.github.io/rihha/guide/build) to build from source.

### 3. Initialize & Run

```bash
rihha init    # Interactive wizard
rihha run     # Start the polling loop (OS file-locked against duplicate instances)
```

See [CLI Reference](https://iroha3.github.io/rihha/reference/cli) for all commands, and [Kanban Workflow](https://iroha3.github.io/rihha/guide/kanban-workflow) for column semantics and daily usage.

## License

This project is open source under the [AGPLv3](LICENSE) license.

© 2026 iroha3. All rights reserved.
