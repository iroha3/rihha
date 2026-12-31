# 安装与构建

Rihha 是零第三方依赖的 Go 单二进制，官方为以下平台提供预编译产物：

| 平台 | 产物名 |
| :--- | :--- |
| Linux (amd64) | `rihha-linux-amd64` |
| Linux (arm64) | `rihha-linux-arm64` |
| Windows (amd64) | `rihha-windows-amd64.exe` |
| macOS (amd64) | `rihha-darwin-amd64` |
| macOS (arm64) | `rihha-darwin-arm64` |

---

## 一、下载预编译二进制（推荐）

从 [GitHub Releases](https://github.com/iroha3/rihha/releases) 下载对应平台的文件，赋予可执行权限后放入 `PATH`：

```bash
# Linux / macOS 示例（arm64）
chmod +x rihha-linux-arm64
sudo mv rihha-linux-arm64 /usr/local/bin/rihha

# 确认版本
rihha version
```

### 自动更新（默认开启）

`rihha run`（以及 `rihha service` 安装的后台服务）默认会自动检查并安装新版本：启动 1 分钟后检查一次，之后默认每 24 小时检查一次。检查走 GitHub 的 `releases/latest` 跳转地址，不消耗有频率限制的 GitHub REST API 配额。

发现新版本后会下载对应平台二进制并用 `checksums.txt` 校验 SHA-256；随后暂停领取新卡片，等当前卡片全部跑完，再替换二进制并自动重启（Linux/macOS 原地 `exec`，Windows 启动新进程并退出旧进程）。重启到新版本后，会在首个项目的 `Need Me` 列创建一张更新通知卡片，双账号模式会自动指派给人类账号。

不需要时可关闭自动更新：

```json
"auto_update": false
```

相关配置项：`auto_update`、`auto_update_interval_hours`、`auto_update_notify_card`（详见 [配置文件参考](/reference/config)）。

### 手动更新

也可以随时手动执行内置自更新（同样会校验 `checksums.txt` 中的 SHA-256）：

```bash
rihha update           # 下载并替换自身
rihha update --check   # 仅检查是否有新版本
```

---

## 二、从源码构建

需要 Go 1.24+。

### 最简构建

```bash
go build -o bin/rihha ./cmd/rihha
```

这样构建出的 `rihha version` 显示为 `dev`，适合本地开发调试。

### 使用构建脚本（推荐）

仓库内的 `scripts/build.sh` 会自动读取根目录 `VERSION`，并注入版本号、commit、构建时间与默认更新仓库：

```bash
bash scripts/build.sh                # 输出 bin/rihha（Windows 上为 bin/rihha.exe）
```

交叉编译只需通过 `GOOS` / `GOARCH` 指定目标平台：

```bash
GOOS=linux GOARCH=amd64 bash scripts/build.sh bin/rihha-linux-amd64
GOOS=linux GOARCH=arm64 bash scripts/build.sh bin/rihha-linux-arm64
GOOS=windows GOARCH=amd64 bash scripts/build.sh bin/rihha-windows-amd64.exe
GOOS=darwin GOARCH=arm64 bash scripts/build.sh bin/rihha-darwin-arm64
```

可通过 `REPO` 环境变量覆盖自更新默认仓库（默认 `iroha3/rihha`）：

```bash
REPO=your-org/rihha bash scripts/build.sh
```

也可以直接 `go build` 并使用 `-ldflags` 手动注入（与脚本等价）：

```bash
VERSION="$(tr -d '[:space:]' < VERSION)"
go build -trimpath \
  -ldflags "-s -w -X rihha/internal/version.Version=v${VERSION} -X rihha/internal/version.Commit=$(git rev-parse --short HEAD) -X rihha/internal/version.BuildDate=$(date -u +%Y-%m-%dT%H:%M:%SZ) -X rihha/internal/version.DefaultRepo=iroha3/rihha" \
  -o bin/rihha ./cmd/rihha
```

---

## 三、版本号与自动发布

- 版本号唯一来源是仓库根目录的 `VERSION` 文件（如 `0.1.0`，不带 `v` 前缀）。
- 每次向 `main` 推送且 `VERSION` 发生变化时，`Release` workflow 会自动运行测试、交叉编译全部平台产物、生成 `checksums.txt`，并创建对应的 `vX.Y.Z` GitHub Release 与 tag——无需手动打 tag。
- 若该版本 tag 已存在，workflow 会跳过发布。
- 文档站由 `Deploy Docs` workflow 自动构建并部署到 GitHub Pages（默认 `base=/rihha/`）；迁移自定义域名或 Cloudflare Pages 时，可通过环境变量 `BASE_PATH=/` 覆盖。

---

## 四、开发者检查清单

提交前建议本地执行与 CI 相同的检查：

```bash
go vet ./...
go test ./...
cd website && bun install --frozen-lockfile && bun run build
```
