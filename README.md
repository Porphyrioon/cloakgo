# cloakgo

## 来源 / Origin

本项目衍生自 [CloakHQ/CloakBrowser](https://github.com/CloakHQ/CloakBrowser)（包装层代码 MIT 授权）：
拟人引擎算法与指纹档案规格由其 `human/` 等源码对译移植，详见 [ATTRIBUTION.md](ATTRIBUTION.md)。
CloakBrowser 的 Chromium 二进制为闭源专有（其 BINARY-LICENSE），**不在本仓库内、亦不随本项目分发**；
cloakgo 可驱动任意 Chromium/Chrome 二进制。

情报层 Go 抓取控制器（一期）。定位是控制器不是浏览器本体：拉起可换的
Chromium 引擎、按种子整套派生指纹身份、执行拟人抓取。

## 快速开始

需要 Go 1.27.5（详见 `go.mod`）以及任意可用的 Chromium/Chrome 二进制：

```bash
git clone https://github.com/Porphyrioon/cloakgo.git
cd cloakgo
go build -o cloakgo .
cp config.example.json config.json
# 编辑 config.json，将 browser_bin 指向本机 Chromium/Chrome 路径
./cloakgo fetch -config config.json https://example.com
```

## 用法

```text
cloakgo fetch <url> [--html]   # 抓页：status/title/partial/webdriver/ua/seed/正文
cloakgo probe [url]            # 指纹自检 JSON（webdriver/UA/平台/GPU/屏幕/窗口/时区…）
cloakgo humantest              # 拟人引擎自检（本地埋点页：轨迹＋打字统计）
```

通用旗标：`-config <json>`、`-bin <path>`、`-seed <n>`、`-preset default|careful`。

- `fetch` 输出始终包含 `partial: false|true`；若页面在 `navigate_timeout_sec` 内未触发完整 `window.load`（例如重型 SPA 或慢速/阻塞第三方资源），控制器会停止加载并回吐已拿到的 `status`/`title`/已渲染正文片段，标注 `partial: true` 与 `partial_reason`，不再因超时直接零输出退出。

## 配置（Config）

默认配置为**可移植直连口径**（`proxy`、`relay_script` 默认为空）；`browser_bin` 默认先自动探测本机已安装的 `~/.cloakbrowser/chromium-*/chrome`，若均不存在则按架构回退到对应版本路径（`linux/amd64` 为 `~/.cloakbrowser/chromium-146.0.7680.177.5/chrome`，`linux/arm64` 为 `~/.cloakbrowser/chromium-146.0.7680.177.4/chrome`——因上游 `chromium-v146.0.7680.177.5` 仅发布 `linux-x64` / `windows-x64` 资产，无 `linux-arm64`），启动时若文件不存在会报错提示在 config 中设置 `browser_bin`（或通过 `-bin` 覆盖）。

仓库根目录提供了可直接复制使用的 [config.example.json](config.example.json)。以下给出两套常见配置写法：

### 方案 A：Stock Chromium + 直连（推荐干净环境）

适用于系统 Chromium、Google Chrome 或 Playwright 下载的 Chromium（如 `~/.cache/ms-playwright/chromium-*/chrome-linux*/chrome`）：

```json
{
  "browser_bin": "/usr/bin/chromium",
  "profile_dir": "~/.cloakgo/profile",
  "proxy": "",
  "relay_script": "",
  "headless": true,
  "platform": "windows",
  "seed": 0,
  "timezone": "",
  "locale": "",
  "window_size": "1280,800",
  "human_preset": "default",
  "navigate_timeout_sec": 60
}
```

### 方案 B：CloakBrowser 补丁 146 + 本地出口中继

适用于本机装有 CloakBrowser 146 补丁二进制且出口需要走本地 CONNECT 中继的环境。注意上游 release `chromium-v146.0.7680.177.5` 不含 `linux-arm64` 资产，**`linux/arm64` 请使用 `.177.4`**（`chromium-v146.0.7680.177.4`，含 `cloakbrowser-linux-arm64.tar.gz`）：

```json
{
  "browser_bin": "~/.cloakbrowser/chromium-146.0.7680.177.5/chrome",
  "profile_dir": "~/.cloakgo/profile",
  "proxy": "http://127.0.0.1:18081",
  "relay_script": "/path/to/egress_relay.py",
  "headless": true,
  "platform": "windows",
  "seed": 0,
  "timezone": "America/New_York",
  "locale": "en-US",
  "window_size": "1280,800",
  "human_preset": "default",
  "navigate_timeout_sec": 60
}
```

- `linux/arm64` 上请将 `browser_bin` 设为 `"~/.cloakbrowser/chromium-146.0.7680.177.4/chrome"`（直连环境则将 `proxy`/`relay_script` 保持 `""`）。

### 字段说明

| 字段 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `browser_bin` | string | 自动探测 `~/.cloakbrowser/chromium-*/chrome`；无则 `amd64` 为 `...177.5/chrome`、`arm64` 为 `...177.4/chrome` | Chromium/Chrome 可执行文件路径（支持 `~/` 展开），可用 `-bin` 临时覆盖 |
| `profile_dir` | string | `~/.cloakgo/profile` | 持久化用户档案目录；指纹种子固定写入其中的 `.cloakbrowser-seed`。**注意：Chromium 档案跨大版本不通用**（例如 131 与 146/157 共用同一 `profile_dir` 会触发 `connect rod: EOF`），切换引擎大版本请使用独立目录 |
| `proxy` | string | `""`（直连） | 传给 `--proxy-server` 的代理 URL；留空表示直连 |
| `relay_script` | string | `""`（关闭） | 可选本地中继脚本路径；仅当 `proxy` 指向本机 `127.0.0.1`/`localhost` 且端口未监听时自动拉起 |
| `headless` | bool | `true` | 是否以无头模式运行浏览器 |
| `platform` | string | `"windows"` | 传给补丁引擎的 `--fingerprint-platform`（`"windows"`/`"macos"`）；stock 引擎会忽略该旗标 |
| `seed` | int | `0` | 传给补丁引擎的 `--fingerprint=<seed>`；`0` 表示沿用或首次生成档案目录内的随机种子（`10000..99999`） |
| `timezone` | string | `""` | IANA 时区名（如 `"America/New_York"`）；仅通过 `--fingerprint-timezone` 与进程 `TZ` 环境变量传递，不用 CDP Emulation |
| `locale` | string | `""` | 语言区域（如 `"en-US"`）；通过 `--lang` 与 `--fingerprint-locale` 传递 |
| `window_size` | string | `"1280,800"` | 窗口尺寸（`W,H` 或 `WxH`）；stock 无头引擎通过 `--screen-info={WxH}` 将虚拟屏幕对齐为 `screen == window.outer`，CloakBrowser 146 补丁引擎则由种子派生屏幕（`screen >= window.outer`） |
| `human_preset` | string | `"default"` | 拟人引擎参数预设：`"default"` 或 `"careful"` |
| `navigate_timeout_sec` | int | `60` | 单次页面导航与等待 `load` 的超时上限（秒）；超时后 `fetch` 会停止加载并回吐部分结果 |

## 纪律

- 只抓公开页面；永不导入任何账号 cookie/凭证。
- 浏览器路径是配置项（`browser_bin`），不写死——引擎可换是刻意设计。
- 指纹只整套派生：只传 `--fingerprint=<seed>`（种子由档案目录
  `~/.cloakgo/profile/.cloakbrowser-seed` 钉住，与 CloakBrowser 同格式），
  绝不手调单项指纹值。
- 时区/语言只走启动旗标（`--fingerprint-timezone`/`--lang`/
  `--fingerprint-locale`）与进程 env `TZ`，绝不用 CDP Emulation。
- 无头屏幕尺寸由 `window_size` 派生：stock 引擎优先经启动旗标 `--screen-info={WxH}` 对齐，
  使 `screen.width/height` 与 `availWidth/availHeight` 对齐 `window.outerWidth/outerHeight`
  （`window.innerHeight <= window.outerHeight` 为浏览器工具栏高度差，属正常自洽）；
  仅在老版本 Chromium（不支持 `--screen-info` 且实测 `screen < window`）时才触发 CDP 兜底。
  CloakBrowser 146 补丁引擎的 `--fingerprint=<seed>` 会派生真实桌面屏幕（如 `1920x1080` / `avail 1920x1032`），
  覆盖 `--screen-info`，只要满足 `screen >= window.outer` 即保持其种子派生值不加 CDP 干预。
- rod 必须 `NoDefaultDevice()`：rod 默认给每个新页面套
  LaptopWithMDPIScreen 模拟（UA 覆盖＋视口模拟＋触摸模拟），会与
  二进制的种子派生身份正面冲突。

## 出口与可选中继

默认直连（`proxy` 与 `relay_script` 均为空）。如果你的运行环境需要经本地 CONNECT 中继出网，可在配置中同时设置 `proxy`（如 `http://127.0.0.1:18081`）和 `relay_script`（中继脚本路径）；cloakgo 在发现对应本地端口未监听时会自动拉起该脚本并等待端口就绪。

## 结构

```text
main.go                  CLI：fetch / probe / humantest
config.example.json      可移植 JSON 配置示例（stock Chromium + 直连）
internal/config/         JSON 配置加载与默认值（引擎路径、代理、种子、persona…）
internal/browser/        启动器（旗标组装＋屏幕对齐＋种子档案）＋rod 会话＋human 适配器
internal/human/          拟人引擎最小移植：贝塞尔/Fitts/过冲、逐字时延/rollover
internal/relay/          可选本地出口中继保活
```
