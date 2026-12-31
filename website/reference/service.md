# 后台常驻与跨平台自启动

`rihha service install` 针对 Linux、Windows 和 macOS 分别采用最贴合当前场景的原生自启动机制。Linux / macOS 全程无需特权；Windows 注册开机任务需要**管理员权限一次**（会弹 UAC），装完即不再需要。

---

## 一键安装与卸载

```bash
# 安装并启用自启动（确保已先跑通 rihha init 与 rihha doctor）
rihha service install

# 停止并移除自启动
rihha service uninstall
```

---

## 各平台实现细节与日常运维

::: code-group

```bash [Linux / 树莓派 (systemd --user)]
# 1. 安装用户级 unit 到 ~/.config/systemd/user/rihha.service
#    并自动固化当前终端的 PATH 环境变量，立即 enable --now
rihha service install

# 2. 【树莓派 / 无头服务器强烈推荐】开启 linger，
#    确保退出 SSH 或机器重启未登录时服务也会自动拉起：
sudo loginctl enable-linger $USER

# 3. 常用运维命令
systemctl --user status rihha.service
systemctl --user restart rihha.service
journalctl --user -u rihha.service -f
```

```powershell [Windows (S4U 开机计划任务)]
# 1. 注册开机计划任务 RihhaRunner（BootTrigger / S4U / LeastPrivilege）
#    直接以 rihha.exe 启动，无 wscript、无 vbs、无窗口；
#    首次安装需要管理员权限（rihha 会自动弹 UAC），之后不再需要
rihha service install

# 2. 无需重启，立即后台拉起
schtasks /Run /TN RihhaRunner

# 3. 查看后台服务日志（先确保 config.json 中 log_file 设为 ~/.rihha/service.log）
Get-Content ~\.rihha\service.log -Wait -Tail 50

# 4. 停止当前后台运行
schtasks /End /TN RihhaRunner
```

```bash [macOS (LaunchAgent)]
# 1. 生成并加载 ~/Library/LaunchAgents/com.rihha.runner.plist
#    自动写入当前 PATH，登录即启动，异常退出自动保活
rihha service install

# 2. 查看服务日志
tail -f ~/.rihha/service.log
```

:::

::: warning 为什么是 S4U 计划任务，而不是传统 Windows Service 或登录任务？
传统 Windows Service 以 SYSTEM 运行在 Session 0：预登录可用的代价是拿到机器最高权限，且读不到用户级 `PATH`。而登录触发任务又必须有人解锁才启动。

S4U 计划任务（BootTrigger + S4U + LeastPrivilege）是两边的最优解：开机即运行（不需要任何人登录），但以**当前用户的普通权限令牌**运行——被拉起的 `pi` 与你桌面会话的权限完全一致，且 Session 0 里没有桌面，UAC 无法弹出，任何特权操作都会直接失败，不存在静默提权。

已知边界：S4U 登录不参与 DPAPI 密钥派生，依赖 Windows 凭据管理器/DPAPI 解密的功能在预登录阶段不可用（rihha 与 pi 均不依赖）。

:::

---

## 崩溃恢复、防双开与磁盘保护

把 `rihha` 长期丢在树莓派或家里的 PC 上跑，你会关心这三件事：

### 1. 断电 / 重启时正在跑的卡片怎么办？
每当领卡启动 `pi` 时，`rihha` 会在本地 `state.json` 的 `runs` 列表里记录一条极轻的运行标记（taskId / sessionId / pid / 日志路径等；默认串行时最多 1 条，调大 `max_parallel_runs` 后可同时多条）。  
机器重启后 `rihha` 再次启动时，会自动执行 **Reconcile（启动对账）**，逐条复查残留卡片是否还停留在设备列：
- 如果还在，补发一条“上次运行意外中断”评论（附带日志路径与 session ID）并将其移至 `Need Me`，绝不静默丢单；
- 仍属于当前进程存活 run 的标记会跳过，不会被误对账。

### 2. 后台已经在跑，我又手滑敲了 `rihha once` 会怎样？
绝对安全！`rihha` 在执行任何对账与轮询之前，都会先申请 OS 级独占文件锁（`~/.rihha/rihha.lock`）。后台实例持锁期间，第二个实例会立刻报错退出：

```text
error: rihha lock already held by another process (pid=12345, lock=~/.rihha/rihha.lock)
```

彻底杜绝“第二个进程把正在跑的任务误判成崩溃并踢回 `Need Me`”的并发事故。

### 3. 长期跑会不会把树莓派 SD 卡写满？
不会。每次任务产生的 `pi` JSONL 原始日志存在 `~/.rihha/logs/<taskId>_<timestamp>.log`，默认在启动时自动清理超过 **14 天** 或超出 **200 个** 的旧日志（均可在 `config.json` 中按需调整）。
