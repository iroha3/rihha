# 60 秒快速开始

你好呀～这篇指南会带你用最短的路径，在自己的设备上跑通第一张 Rihha 卡片，亲眼看着它从设备列自动飞进 `Need Me`。

::: tip 单账号就能直接玩！
如果你只是想先体验一下，**不需要**专门注册第二个滴答账号。Rihha 原生兼容**单账号模式**与**双账号模式**——先用自己的滴答账号跑通闭环，觉得顺手了再随时升级双账号解锁“Bot 运行中头像 + 原生跨人推送”。
:::

---

## 第一步：确认两个前置工具

Rihha 是极薄胶水，它不会越界替你安装第三方 CLI，你需要先确保本机已经就绪这两个伙伴：

### 1. `pi`（自治执行体）

前往 [pi.dev](https://pi.dev) 安装 `pi` 并配置好你的模型提供商凭据，完成后确认：

```bash
pi --version
```

### 2. `dida-cli`（滴答清单 CLI）

安装 `dida-cli` 并完成登录：

```bash
dida-cli auth login
dida-cli auth status
```

看到 `✓ 已登录` 就大功告成。

:::: details 单账号 vs 双账号怎么选？

| 模式 | 准备成本 | 适用场景 | 区别 |
| :--- | :--- | :--- | :--- |
| **单账号模式** | 零门槛（直接登录你自己的滴答账号） | 个人快速尝鲜、单机使用 | 跳过跨人指派；Bot 评论自动带 `[Rihha] ` 前缀区分发言人 |
| **双账号模式（推荐）** | 注册一个免费滴答小号当 Bot，把小号拉进你的看板项目 | 多设备日常主力使用 | 领卡时自动挂上 **Bot 头像**表示执行中；交付到 `Need Me` 自动指派给你触发**滴答原生推送** |

::: warning 小提醒
滴答 API 不支持 CLI 邀请协作成员——如果启用双账号，请先在滴答清单客户端里新建一个**看板视图**项目，并把 Bot 账号邀请为协作成员（只需操作一次）。
:::

::::

---

## 第二步：获取 `rihha` 二进制

推荐直接从 [GitHub Releases](https://github.com/iroha3/rihha/releases) 下载对应平台的预编译单文件，放入 `PATH` 即可。

需要从源码构建或交叉编译？完整步骤见 [安装与构建](/guide/build)。

放入 `PATH` 后确认能运行：

```bash
rihha version
```

---

## 第三步：运行 60 秒初始化向导

直接运行 `rihha init`，它会替你搞定所有繁琐配置——不用手抄项目 ID，也不用手动建看板列：

```bash
rihha init
```

整个过程大概像这样：

<pre class="rihha-terminal"><code><span style="color:#e8634c;font-weight:bold;">❯</span> rihha init
=== Rihha Interactive Setup ===

[1/5] Checking dependencies (pi &amp; dida-cli)...
  <span style="color:#2ea043;">[OK]</span> pi 1.8.0
  <span style="color:#2ea043;">[OK]</span> dida-cli 0.1.16
  <span style="color:#2ea043;">[OK]</span> dida-cli authenticated

[2/5] Discovering Dida365 boards...
  [1] 🍎Rihha (id=6a1b2c3d4e5f6a7b8c9d0e1f, view=kanban)
  [0] Watch ALL open boards (no project filter)
Select board number(s) (e.g. 1, or 1,2, or 0 for all) [1]: 1

[3/5] Detecting account mode on board "🍎Rihha"...
  Collaborators found:
  [1] Alice &lt;alice@example.com&gt;
  [2] RihhaBot &lt;bot@example.com&gt; (current dida-cli login -&gt; Bot)
Enable dual-account mode (Bot avatar while running + auto-assign Human on Need Me)? [Y/n]: Y

[4/5] Configuring this device...
Device queue column name for this machine [PC]: PC
Local projects root directory (optional, Enter to skip): ~/Projects
Max parallel runs (1 = serial, safest; &gt;1 = concurrent, no file locks) [1]: 1
  <span style="color:#2ea043;">[OK]</span> Board "🍎Rihha" already has standard columns (Backlog, PC, Need Me).

[5/5] Writing configuration...
  Created workspace: ~/.rihha/work
  Saved config:      ~/.rihha/config.json

Send a "Hello Rihha" test card to "🍎Rihha" -&gt; "PC" now? [y/N]: y
  Created card "Hello Rihha" in column "PC".
  Running `rihha once` to complete the live end-to-end loop...
Enable auto-start on boot/login now (runs `rihha service install`)? [y/N]: N</code></pre>

如果最后一步选了 `y`，打开手机上的滴答清单：你会亲眼看到一张 **“Hello Rihha”** 卡片出现在 `PC` 列，几秒钟后亮起 Bot 头像，接着自动写好一句问候评论、飞进 `Need Me` 并推送通知给你！

---

## 第四步：体检 & 启动常驻

随时可以跑一次只读体检，确认本机依赖、配置、看板列与协作成员全绿：

```bash
rihha doctor
```

确认无误后，你就可以让它常驻跑起来了：

```bash
# 方式 A：前台运行（适合先观察几天，Ctrl+C 退出）
rihha run

# 方式 B：一键注册用户级开机自启（Linux systemd --user / Windows 计划任务 / macOS LaunchAgent）
rihha service install
```

::: tip 下一步看什么？
- 想彻底搞懂怎么用看板发任务、打回返工、设周期定时任务 → [看板协议与日常用法](/guide/kanban-workflow)
- 想把家里的树莓派、主力 PC、Mac 串成协作小队 → [多设备协作与子卡通信](/guide/multi-device)
- 想了解所有命令和配置项 → [命令行参考](/reference/cli) / [配置文件参考](/reference/config)
:::
