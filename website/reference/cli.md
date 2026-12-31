# 命令行参考（CLI）

Rihha 提供 9 个职责单一、互相独立的子命令。所有依赖配置文件的命令都默认读取 `~/.rihha/config.json`，并支持 `--config <path>` 覆盖。

---

## 命令一览

```text
rihha init     [--config <path>]                    60 秒交互式初始化向导
rihha doctor   [--config <path>]                    只读环境与画板健康体检
rihha run      [--config <path>]                   启动常驻轮询守护循环
rihha once     [--config <path>]                    启动对账 + 执行单轮轮询后退出
rihha status   [--config <path>]                    查看本机锁、运行态与排队卡片
rihha takeover [--config <path>] <taskId>           在本地终端交互接管任务的 pi 会话
rihha service  install|uninstall [--config <path>]  注册或移除用户级开机自启
rihha update   [--repo <owner/repo>] [--check]      从 GitHub Releases 校验并自更新
rihha version                                       打印构建版本信息
```

---

## `rihha init`

交互式初始化向导，适用于**首次上手的新用户**以及**接入新设备（如树莓派、Mac）**。

```bash
rihha init [--config <path>]
```

它会依次完成 5 件事：
1. 检查 `pi` 和 `dida-cli` 是否在 `PATH` 中且已登录（缺失时给出精确指引后退出，绝不越界安装外部工具）；
2. 调用 `dida-cli project list --json` 列出你的画板，交互选择监听范围；
3. 调用 `dida-cli project members` 自动识别 `self: true`（Bot）与协作成员（Human），支持一键启用双账号或平滑走单账号模式；
4. 询问极少本机项（设备列名、可选 `projects_root`），检测并一键补建缺失的标准列（`Backlog`、`Need Me`、设备列）；
5. 自动创建 `work_cwd`、写入 `config.json`，并可选发一张 **“Hello Rihha”** 破冰卡立即执行 `once` 走通全链路。

---

## `rihha doctor`

只读健康体检命令，不会修改任何文件或滴答数据，随时可以安全运行。

```bash
rihha doctor [--config <path>]
```

检查项包括：
- 配置文件存在性与合法性、单/双账号模式识别；
- `pi` 与 `dida-cli` 版本及 `dida-cli auth status` 登录状态；
- 是否检测到可选扩展文档 CLI（如 `feishu-cli`，纯 `[INFO]` 提示）；
- `work_cwd`、自定义/内置协议模板、本机进程锁状态；
- 目标画板连通性、标准列完整性，以及双账号模式下 Bot/Human 是否均为画板协作成员。

任意 `[FAIL]` 项都会使进程返回非 0 退出码，方便放进脚本或 CI 校验。

---

## `rihha run`

启动常驻轮询守护循环（`Ctrl+C` 或 `SIGTERM` 优雅停止）。

```bash
rihha run [--config <path>]
```

- 日志输出由 `config.json` 的 `log_file` 决定：留空输出到标准输出；填写路径则追加写入该文件（支持 `~` 与相对路径）。
- **OS 级防双开锁**：启动前会独占 `state_dir/rihha.lock`（Unix `flock` / Windows `LockFileEx`）。如果本机已有另一个 `rihha` 在运行，会直接报错退出，防止并发误杀。
- **启动自检**：依次执行旧日志清理（`CleanupLogs`）和上次异常中断的崩溃对账（`Reconcile`）。
- **故障退避**：遇到网络错误或兜底失败（`fallback_failed` / `unknown`）时自动按轮询间隔倍数退避（上限 5×），绝不 0 间隔热循环。

---

## `rihha once`

执行一次启动对账与单轮轮询，最多消费 1 张就绪卡片后退出。

```bash
rihha once [--config <path>]
```

非常适合：
- 刚配置好新设备时做单次联调；
- 配合外部定时触发器运行；
- 同样受 `rihha.lock` 保护——如果后台 `rihha run` 正在运行，误敲 `rihha once` 会安全拒绝，绝不会干扰后台任务。

---

## `rihha status`

只读查看当前设备的本地状态与滴答队列快照：

```bash
rihha status [--config <path>]
```

输出包括：设备名与监听列、单/双账号模式、`work_cwd`、进程锁状态（`active (pid=...)` 或 `idle`）、当前正在执行的任务列表，以及本设备列中所有未完成卡片（标明 `ready` 或 `scheduled:<startDate>` 及当前指派人）。

---

## `rihha takeover`

在本地终端交互式接管某张任务卡片对应的持久化 `pi` 会话：

```bash
rihha takeover [--config <path>] <taskId>
```

- 如果该任务当前正由后台 Runner 执行，会拒绝接管并提示等待结束或停止 Runner，避免并发写坏同一个 session。
- 自动查询该任务是否属于周期重复任务，并按无状态确定性公式（`dida-<taskId>` 或 `dida-<taskId>-<YYYYMMDD>`）恢复对应的 `pi` 会话，同时切换到 `work_cwd`。

---

## `rihha service`

注册或卸载当前用户级后台自启动服务（Linux / macOS 无需管理员/root 权限；Windows 首次注册需要管理员权限一次）：

```bash
rihha service install   [--config <path>]
rihha service uninstall [--config <path>]
```

详见 [后台常驻与跨平台自启动](/reference/service)。

---

## `rihha update`

从 GitHub Releases 自动拉取当前 `GOOS/GOARCH` 对应的最新二进制，强制核验 `checksums.txt`（或 `SHA256SUMS`）中的 SHA-256 哈希后安全自替换。

```bash
rihha update           # 下载校验并替换自身
rihha update --check   # 仅检查是否有新版本，不下载
```

- 官方发布的二进制已内置默认更新仓库，可直接运行 `rihha update`；也可用 `--repo <owner/repo>` 指向其他仓库。
- Windows 上采用“将当前 `.exe` 重命名为 `.exe.old` → 新文件落位 → 下次启动自动清理 `.exe.old`”策略，避免运行中文件被锁导致更新失败。

---

## `rihha version`

```bash
rihha version
# 输出示例：rihha v0.1.0 (commit=a1b2c3d, built=2026-12-24T10:00:00Z, windows/amd64)
```
