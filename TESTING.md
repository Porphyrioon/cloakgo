# cloakgo 独立自检与复测手册

## 背景

cloakgo 是情报层 Go 抓取控制器（`go-rod/rod` 驱动 Chromium），设计为引擎可换。
干净环境通常不包含专有的 CloakBrowser 146 补丁二进制（许可原因不随本仓库分发），直接使用本机任意 Chromium/Chrome（或 Playwright 下载的 Chromium）即可完成全部控制器自检；stock 引擎下 `navigator.webdriver` 为 `true` 属预期差异，不算控制器失败。

## 仓库目录结构

`git clone` 后目录结构如下（不含预编译二进制，需本地从源码构建）：

```text
cloakgo/
├── main.go                 # CLI 入口：fetch / probe / humantest
├── config.example.json     # 配置示例（stock Chromium + 直连）
├── go.mod / go.sum         # Go 1.27.5 模块与锁定依赖
├── README.md               # 使用说明、双方案配置示例与字段表
├── TESTING.md              # 本自检手册
├── LICENSE / ATTRIBUTION.md
└── internal/
    ├── browser/            # 启动器、导航/超时/部分结果、屏幕对齐、human 适配器
    ├── config/             # 可移植配置加载
    ├── human/              # 鼠标轨迹与拟人打字模型
    └── relay/              # 可选本地出口中继保活
```

## 环境准备（从零步骤）

### 1. 克隆仓库

```bash
git clone https://github.com/Porphyrioon/cloakgo.git
cd cloakgo
```

### 2. 安装 Go 1.27.5 工具链

`go.mod` 要求 Go `1.27.5`。若本机未安装，可从官方下载页（`https://go.dev/dl/`）下载对应平台的官方 tarball 并做 SHA256 校验，解压到用户目录（如 `~/tools/go-sdk`）后加入 `PATH`：

```bash
export PATH="$HOME/tools/go-sdk/bin:$PATH"
go version
```

### 3. 从源码构建

```bash
go build -o cloakgo .
```

### 4. 按示例准备配置文件

复制 [config.example.json](config.example.json) 为 `config.json`：

```bash
cp config.example.json config.json
```

编辑 `config.json`，把 `browser_bin` 改为你本机实际的 Chromium/Chrome 路径，例如：
- 系统 Chromium / Chrome：`/usr/bin/chromium` 或 `/usr/bin/google-chrome`
- Playwright Chromium：`~/.cache/ms-playwright/chromium-*/chrome-linux*/chrome`
- CloakBrowser 146（按架构区分）：
  - `linux/amd64`：`~/.cloakbrowser/chromium-146.0.7680.177.5/chrome`（`chromium-v146.0.7680.177.5`）
  - `linux/arm64`：`~/.cloakbrowser/chromium-146.0.7680.177.4/chrome`（`chromium-v146.0.7680.177.4`，因 `.177.5` 无 `linux-arm64` 资产）
  - 若留空/不传 `-config`，`Default()` 会自动探测 `~/.cloakbrowser/chromium-*/chrome` 并按架构回退到上述默认版本。

直连环境保持 `"proxy": ""` 与 `"relay_script": ""` 即可；如需走代理或本地中继，请参考 [README.md](README.md) 中的「方案 B」与字段说明。另请注意：切换不同 Chromium 大版本（例如 131 与 146/157）时不要共用同一 `profile_dir`，否则可能出现 `connect rod: EOF`。

## 自检清单（逐项验证）

以下命令假设当前目录为仓库根目录，配置文件为 `config.json`（若机器内存 ≤2GB，请串行执行，避免同时拉起多个 Chromium）：

1. **build_clean**：从源码构建一次通过，无报错。
   ```bash
   go build -o cloakgo .
   go test ./...
   ```
2. **fetch_example**：抓取 `https://example.com` 返回 `status: 200`、`partial: false` 且拿到正文。
   ```bash
   ./cloakgo fetch -config config.json https://example.com
   ```
3. **probe_webdriver**：查看 `probe` 输出的 `webdriver` 字段（stock Chromium 预期为 `true`，补丁 146 预期为 `false`；如实记录引擎类型）。
   ```bash
   ./cloakgo probe -config config.json
   ```
4. **fingerprint_selfcheck**：核对 `probe` 输出的 `userAgent` / `platform` / `webgl` / `hardwareConcurrency` / `screen` / `window` 是否互相自洽；`window.outerWidth/outerHeight` 应等于配置 `window_size`（默认 `1280x800`），且 `screen >= window`、`innerHeight <= outerHeight`。其中 stock Chromium / CDP 路径下 `screen` 与 `avail` 应与 `window.outer` 对齐（`1280x800`）；CloakBrowser 146 补丁路径下 `screen` / `avail` 为种子派生桌面分辨率（如 `1920x1080` / `1920x1032`），会覆盖 `--screen-info`，属预期行为。
5. **humantest_mouse**：运行 `humantest`，确认鼠标轨迹完成、末点命中 `target`、`clicks=1`。
   ```bash
   ./cloakgo humantest -config config.json
   ```
6. **humantest_type**：同一次 `humantest` 输出中，`type(exact)` 的 `match=true`；记录 `key gaps(ms)` 中位数与 `rollovers` 次数。
7. **real_target**：抓取真实公开页（如 `https://polymarket.com`、`https://en.wikipedia.org/wiki/Go_(programming_language)`），验证在 `navigate_timeout_sec` 内返回 `status`、`title`、正文及 `partial` 标记（即使遇到慢速第三方资源导致 `load` 超时，也应返回 `partial: true` 与已渲染内容，而非零输出退出）。
   ```bash
   ./cloakgo fetch -config config.json https://en.wikipedia.org/wiki/Go_\(programming_language\)
   ./cloakgo fetch -config config.json https://polymarket.com
   ```
8. **docs_clarity**：确认仅凭 [README.md](README.md)、[config.example.json](config.example.json) 与本文件即可独立完成全部准备与自检步骤，无需读源码猜默认值。
