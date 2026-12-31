# 进阶：外部文档与协议定制

这一页适合已经跑通日常闭环、想进一步提升长交付物阅读体验或微调协作风格的用户。

---

## 一、1024 字符评论上限：为什么这是个“好限制”？

滴答清单的单条任务评论存在 **1024 字符硬上限**。

在 Rihha 的设计里，我们刻意**拥抱**而不是强行对抗这个限制：
- 在手机上收到一条 3000 字的 Markdown 墙，本身就是极高的注意力税；
- 1024 字符天然倒逼 Agent 讲重点：**3 句人话结论 + 可感结果 + 1 句客观验证证据**。

为了避免任何意外截断失败，Rihha 设了双层防线：
1. **协议层（主防线）**：内置系统提示词明确告知 Agent 滴答评论有 1024 字硬上限，单条交付评论务必控制在 **800 字以内**；遇到高密度长报告或跨设备共享知识，优先写入外部文档并在评论区贴链接 + 摘要。
2. **胶水层（次防线）**：`rihha` 自己发出的超时 / 崩溃 / 重启对账兜底评论，统一经 `SafeComment` 安全截断至 **≤ 950 字符**，保证兜底写入必然成功。

---

## 二、Level 2：零耦合接入外部在线文档（如 `feishu-cli`）

当你需要 Agent 产出长调研报告、架构对比表，或维护一份多台设备都能查到的共享知识库时，只需给你的 `pi` 环境装上趁手的文档工具（例如 `feishu-cli`、Notion CLI 或任意对应 skill）：

1. 在本机安装并登录你喜欢的文档 CLI（比如 `feishu-cli`）；
2. 确认 `~/.rihha/config.json` 中的 `pi_no_skills` 和 `pi_no_extensions` 为 `false`（默认即为 `false`）；
3. 运行 `rihha doctor` 时，会在 `[INFO]` 中顺带提示检测到的扩展文档工具（纯只读提示，`rihha` 的 Go 代码对任何文档平台保持零依赖、零耦合）。

之后当你发出“帮我调研 A/B/C 三个方案并写份对比报告”这类卡片时，Agent 会自动把详尽内容写进外部在线文档，只在滴答评论区留下：
- 3 句核心结论与推荐选项；
- 文档直达链接（手机点开排版舒适得多）。

---

## 三、自定义协作协议模板

Rihha 通过 Go `//go:embed` 把默认协作协议直接编译进了单二进制里——开箱即用，不需要额外部署提示词文件。每次启动任务前，它会自动渲染到 `~/.rihha/protocol.rendered.md` 并通过 `--append-system-prompt` 交给 `pi`。

如果你想注入团队规范、个人偏好或特定的工具说明，只需两步：

1. 复制一份模板（可以从仓库的 `prompts/board-protocol.md` 或已生成的 `~/.rihha/protocol.rendered.md` 起步）到任意路径，例如 `~/.rihha/my-protocol.md`；
2. 在 `~/.rihha/config.json` 中设置：

```json
{
  "protocol_prompt_path": "~/.rihha/my-protocol.md"
}
```

### 支持的 Go `text/template` 变量

你的自定义文件既可以是纯 Markdown，也可以直接使用以下全部模板变量：

::: v-pre

| 模板变量 | 类型 | 说明 |
| :--- | :--- | :--- |
| `{{.BotName}}` | `string` | Bot 显示名称（默认 `Rihha`） |
| `{{.BotUsername}}` | `string` | Bot 滴答账号 username（单账号为空） |
| `{{.BotUserID}}` | `int64` | Bot 数字 `userId`（可选，用于区分评论作者） |
| `{{.HumanName}}` | `string` | 人类协作者显示名称（默认 `Human`） |
| `{{.HumanUsername}}` | `string` | 人类滴答账号 username |
| `{{.HumanUserID}}` | `int64` | 人类数字 `userId`（可选） |
| `{{.DualAccount}}` | `bool` | 当前是否处于双账号模式 |
| `{{.DeviceName}}` | `string` | 本机设备名称（如 `PC` / `RPi`） |
| `{{.DeviceColumn}}` | `string` | 本机监听的队列列名 |
| `{{.BacklogColumn}}` | `string` | 草稿列名（默认 `Backlog`） |
| `{{.NeedMeColumn}}` | `string` | 待人工验收列名（默认 `Need Me`） |
| `{{.DoneColumn}}` | `string` | 已完成列名（默认 `Done`） |
| `{{.WorkCWD}}` | `string` | `pi` 启动时的固定工作目录 |
| `{{.ProjectsRoot}}` | `string` | 本机常见项目根目录（可能为空） |

:::

::: tip 随时查看实际传给 `pi` 的最终提示词
每次运行任务后，打开 `~/.rihha/protocol.rendered.md`，里面就是渲染完毕、真实注入给 `pi` 的完整系统提示词，调试自定义模板非常方便。
:::
