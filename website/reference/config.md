# 配置文件参考（`config.json`）

默认配置文件路径为 `~/.rihha/config.json`。推荐由 `rihha init` 自动生成，也可以随时手动编辑。

---

## 完整示例

```json
{
  "device_name": "PC",
  "device_column": "PC",
  "backlog_column": "Backlog",
  "need_me_column": "Need Me",
  "done_column": "Done",
  "projects_root": "",
  "work_cwd": "~/.rihha/work",
  "protocol_prompt_path": "",
  "state_dir": "~/.rihha",
  "log_file": "",
  "session_dir": "",
  "project_ids": [],
  "dida_bin": "dida-cli",
  "pi_bin": "pi",
  "bot_name": "Rihha",
  "bot_username": "",
  "bot_user_id": 0,
  "human_name": "Human",
  "human_username": "",
  "human_user_id": 0,
  "poll_interval_seconds": 45,
  "run_timeout_minutes": 45,
  "max_parallel_runs": 1,
  "log_retention_days": 14,
  "log_max_files": 200,
  "pi_no_extensions": false,
  "pi_no_skills": false,
  "pi_approve": true,
  "auto_update": true,
  "auto_update_interval_hours": 24,
  "auto_update_notify_card": true
}
```

---

## 字段详解

### 看板与设备定位

| 字段 | 类型 | 默认值 | 说明 |
| :--- | :--- | :--- | :--- |
| `device_column` | `string` | Windows:`"PC"` / macOS:`"Mac"` / Linux:`"RPi"` | **必填**。本机监听的滴答看板列名，必须与画板中列名完全一致。 |
| `device_name` | `string` | 同 `device_column` | 设备友好名称，会注入唤醒提示词告知 Agent 当前身处哪台机器。 |
| `backlog_column` | `string` | `"Backlog"` | 草稿列名（注入协议提示词，告知 Agent 不要乱动该列）。 |
| `need_me_column` | `string` | `"Need Me"` | 交付验收与异常兜底退回的目标列名。 |
| `done_column` | `string` | `"Done"` | 完成列名说明（仅注入协议提示词）。 |
| `project_ids` | `string[]` | `[]`（监听全部未关闭画板） | 可选白名单。留空则通过 `dida-cli task filter` 全局拉取全账号未完成任务；填写后仅处理指定 `projectId` 内的卡片。 |

### 目录与外部二进制

| 字段 | 类型 | 默认值 | 说明 |
| :--- | :--- | :--- | :--- |
| `work_cwd` | `string` | `<state_dir>/work` | `pi` 启动时的固定工作目录（自动创建）。用于收敛所有后台任务会话，无需维护跨设备 Git 同步仓。 |

| `projects_root` | `string` | `""` | 可选。本机常见代码项目根目录（如 `D:\Projects` 或 `~/projects`），注入提示词帮助 Agent 更快定位仓库。 |
| `state_dir` | `string` | `"~/.rihha"` | 存放运行锁 `rihha.lock`、轻量运行态标记 `state.json`、渲染后协议 `protocol.rendered.md`、更新通知标记 `update-notice.json` 与 `logs/`。 |
| `log_file` | `string` | `""`（输出到标准输出） | 可选。将 Runner 运行日志追加写入指定文件，而非标准输出（支持 `~` 与相对路径）。Windows 后台计划任务没有标准输出，建议设为 `~/.rihha/service.log`。 |
| `session_dir` | `string` | `""`（使用 `pi` 默认位置） | 可选。显式透传给 `pi --session-dir`。 |
| `protocol_prompt_path` | `string` | `""`（使用内置嵌入模板） | 可选。留空使用编译进二进制的默认协作协议模板；填写路径则读取你的自定义 Go `text/template` 文件覆盖。 |
| `dida_bin` | `string` | `"dida-cli"` | `dida-cli` 可执行文件名或绝对路径。 |
| `pi_bin` | `string` | `"pi"` | `pi` 可执行文件名或绝对路径。 |

### 账号与协作者身份

| 字段 | 类型 | 默认值 | 说明 |
| :--- | :--- | :--- | :--- |
| `bot_name` | `string` | `"Rihha"` | Bot 显示名称。单账号模式下用作评论前缀 `[Rihha] `。 |
| `bot_username` | `string` | `""` | Bot 滴答账号 username（见 `dida-cli project members`）。留空或与 `human_username` 相同即进入单账号模式。 |
| `bot_user_id` | `int64` | `0` | 可选。Bot 在滴答评论接口中的数字 `userId`，双账号模式下注入提示词便于 Agent 区分发言人。 |
| `human_name` | `string` | `"Human"` | 人类协作者显示名称。 |
| `human_username` | `string` | `""` | 人类滴答账号 username。双账号模式下在 `Need Me` 交接或兜底时自动指派给该账号以触发推送。 |
| `human_user_id` | `int64` | `0` | 可选。人类协作者的数字 `userId`。 |

::: info 单账号与双账号的判定规则
- 当 `bot_username` 与 `human_username` 均非空且不相等（忽略大小写）→ **双账号模式**：领卡前指派给 Bot、`Need Me` 兜底补指派给 Human、跨列静默转单自动取消指派。
- 任一为空或两者相同 → **单账号模式**：跳过 Bot 领卡指派，兜底评论自动附加 `[<bot_name>] ` 前缀。

:::

### 运行周期、日志与 `pi` 行为

| 字段 | 类型 | 默认值 | 说明 |
| :--- | :--- | :--- | :--- |
| `poll_interval_seconds` | `int` | `45` | 空闲时的轮询间隔（秒）。每轮仅 1 次 `dida-cli task filter` 调用，零 Token 消耗。 |
| `run_timeout_minutes` | `int` | `45` | 单张卡片硬超时保险丝（分钟）。超时后强杀 `pi` 进程树并触发兜底退回 `Need Me`。 |
| `max_parallel_runs` | `int` | `1` | 同时运行的 `pi` 上限。默认 `1`（串行）；设为 `N` 后同一设备列最多可同时跑 `N` 张卡，按优先级与创建时间依次领卡。注意：当前版本多张卡共用同一个 `work_cwd`，同时跑多张时请避免让它们写同一文件/仓库。 |
| `log_retention_days` | `int` | `14` | 启动时自动清理超过该天数的 `state_dir/logs/*.log`（设为 `0` 禁用按天数清理）。 |
| `log_max_files` | `int` | `200` | 启动时最多保留的日志文件数，超出后删除最旧文件（设为 `0` 禁用按数量清理）。 |
| `pi_no_extensions` | `bool` | `false` | 是否向 `pi` 透传 `--no-extensions`。默认 `false` 以允许使用扩展工具。 |
| `pi_no_skills` | `bool` | `false` | 是否向 `pi` 透传 `--no-skills`。默认 `false` 以允许加载如 `feishu-cli` 等 skills。 |
| `pi_approve` | `bool` | `true` | 是否向 `pi` 透传 `--approve`（无头模式下自动信任项目本地 `.pi/` 资源）。 |
| `auto_update` | `bool` | `true` | 后台自动检查并更新到 GitHub Releases 最新版本（仅正式版本；`dev` 构建跳过）。发现更新后会暂停领取新卡片，等当前卡片全部完成后替换二进制并自动重启。 |
| `auto_update_interval_hours` | `int` | `24` | 自动检查更新的间隔（小时），实际间隔会带 ±10% 随机抖动。 |
| `auto_update_notify_card` | `bool` | `true` | 自动更新重启后，在首个配置项目的 `Need Me` 列创建一张更新通知卡片（双账号模式自动指派人类账号触发推送）。 |

::: tip 路径展开规则
配置文件中所有路径字段均支持 `~`（用户主目录）与相对路径（相对于 `config.json` 所在目录自动解析为绝对路径）。
:::
