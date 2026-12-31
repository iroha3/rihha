---
layout: home

hero:
  name: Rihha
  text: "把异步杂活交给看板<br>把注意力还给生活"
  tagline: "把查资料、改代码、跑脚本这些杂活<br>丢进滴答看板的一个列，<br>家里的电脑或树莓派上的 Pi Agent 自己干完，<br>结果放回看板，你来抽空验收就行。"
  actions:
    - theme: brand
      text: 60 秒快速开始
      link: /guide/quick-start
    - theme: alt
      text: 为什么做 Rihha？
      link: /guide/why-rihha
    - theme: alt
      text: 命令行参考
      link: /reference/cli

features:
  - icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="7.5"/><circle cx="12" cy="12" r="2.4"/><path d="M12 2v3M12 19v3M2 12h3M19 12h3"/></svg>'
    title: 解放注意力
    details: Rihha 不争抢你的注意力。不需要盯着任务，只在需要你验收时看一眼。
  - icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M19.44 7.85c-.05.32.06.65.29.88l1.57 1.57c.47.47.7 1.08.7 1.7s-.23 1.23-.7 1.7l-1.61 1.61a.98.98 0 0 1-.84.28c-.47-.07-.8-.48-.97-.93a2.5 2.5 0 1 0-3.21 3.22c.44.16.85.5.92.97a.98.98 0 0 1-.27.83l-1.61 1.61a2.4 2.4 0 0 1-3.41 0l-1.57-1.57a1.03 1.03 0 0 0-.88-.28c-.49.07-.84.5-1.02.97a2.5 2.5 0 1 1-3.24-3.24c.46-.18.9-.53.97-1.02a1.03 1.03 0 0 0-.29-.88l-1.57-1.57a2.4 2.4 0 0 1 0-3.4l1.53-1.53c.24-.24.58-.35.92-.3.51.08.88.53 1.07 1.01a2.5 2.5 0 1 0 3.26-3.26c-.48-.2-.93-.56-1.01-1.07-.05-.34.06-.68.3-.92l1.53-1.53a2.4 2.4 0 0 1 3.4 0l1.57 1.57c.23.23.56.34.88.29.49-.07.84-.5 1.02-.97a2.5 2.5 0 1 1 3.24 3.24c-.47.18-.9.53-.97 1.02Z"/></svg>'
    title: 零依赖借壳
    details: 滴答清单负责交互，Pi 负责自治执行。任务自己在推进！
  - icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="2.5" y="4.5" width="13" height="9.5" rx="2"/><path d="M6 17.5h6M9 14v3.5"/><rect x="17" y="8" width="4.5" height="9.5" rx="1.5"/><path d="M18.3 14.8h1.9"/></svg>'
    title: 多设备协作
    details: PC / RPi / Mac 各守看板一列；手机、手表也能操作滴答清单！
  - icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M13 2.5 4.5 13.5h6.2L10.5 21.5 19.5 10.5h-6.2L13 2.5Z"/></svg>'
    title: 开箱即用
    details: 纯 Go 标准库单二进制，无数据库、无自建 Web UI，内置交互式 rihha init 向导。
---

## 下载

从 [GitHub Releases](https://github.com/iroha3/rihha/releases) 下载对应平台的预编译单文件，放入 `PATH` 后即可运行：

<DownloadTabs />

## 使用

```bash
rihha init   # 交互式向导：检查依赖、发现看板、生成 config.json
rihha run    # 启动常驻轮询循环
```

后续可用 `rihha update` 自更新，或用 `rihha service install` 注册后台服务。完整步骤见 [60 秒快速开始](/guide/quick-start)、[安装与构建](/guide/build) 与 [命令行参考](/reference/cli)。

---

::: tip 对人类友好，也对 AI Agent 友好
本站构建时会自动生成 [`/llms.txt`](/llms.txt) 与 [`/llms-full.txt`](/llms-full.txt)。如果你想让自己的 Coding Agent 帮你配置或排查 Rihha，直接把文档地址丢给它就行。
:::
