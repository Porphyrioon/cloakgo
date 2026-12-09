# cloakgo

## 来源 / Origin

本项目衍生自 [CloakHQ/CloakBrowser](https://github.com/CloakHQ/CloakBrowser)（包装层代码 MIT 授权）：
拟人引擎算法与指纹档案规格由其 `human/` 等源码对译移植，详见 [ATTRIBUTION.md](ATTRIBUTION.md)。
CloakBrowser 的 Chromium 二进制为闭源专有（其 BINARY-LICENSE），**不在本仓库内、亦不随本项目分发**；
cloakgo 可驱动任意 Chromium/Chrome 二进制。


情报层 Go 抓取控制器（一期）。定位是控制器不是浏览器本体：拉起可换的
Chromium 引擎、按种子整套派生指纹身份、执行拟人抓取。一期驱动
CloakBrowser 免密钥版 Chromium 146 二进制（58 个指纹补丁，内部自用，
**不得对外分发该二进制**）。

设计依据：`~/workspace/tools/cloakbrowser/study/borrowing-report.md`
一期启动报告：`~/workspace/tools/cloakbrowser/study/cloakgo-phase1-startup-20261209.md`

## 用法

```
cloakgo fetch <url> [--html]   # 抓页：status/title/webdriver/ua/正文（对齐 cfetch.py）
cloakgo probe [url]            # 指纹自检 JSON（webdriver/UA/平台/GPU/屏幕/时区…）
cloakgo humantest              # 拟人引擎自检（本地埋点页：轨迹＋打字统计）
```

通用旗标：`-config <json>`、`-bin <path>`、`-seed <n>`、`-preset default|careful`。

## 纪律

- 只抓公开页面；永不导入任何账号 cookie/凭证。
- 浏览器路径是配置项（`browser_bin`），不写死——引擎可换是刻意设计。
- 指纹只整套派生：只传 `--fingerprint=<seed>`（种子由档案目录
  `~/.cloakgo/profile/.cloakbrowser-seed` 钉住，与 CloakBrowser 同格式），
  绝不手调单项指纹值。
- 时区/语言只走启动旗标（`--fingerprint-timezone`/`--lang`/
  `--fingerprint-locale`）与进程 env `TZ`，绝不用 CDP Emulation。
- rod 必须 `NoDefaultDevice()`：rod 默认给每个新页面套
  LaptopWithMDPIScreen 模拟（UA 覆盖＋视口模拟＋触摸模拟），会与
  二进制的种子派生身份正面冲突（详见一期启动报告）。

## 本机出口

浏览器流量走本地中继 127.0.0.1:18081（复用
`~/workspace/tools/scrapling/egress_relay.py`）；cloakgo 发现中继没起
时自动拉起。注意：中继已在跑时 Python 版 cfetch.py 的 in-process
`start_relay` 会因端口占用崩溃——那是它固有行为，复用在跑的中继即可。

## 结构

```
main.go                  CLI：fetch / probe / humantest
internal/config/         JSON 配置（引擎路径、代理、种子、persona…）
internal/browser/        启动器（旗标组装＋种子档案）＋rod 会话＋human 适配器
internal/human/          拟人引擎最小移植：贝塞尔/Fitts/过冲、逐字时延/rollover
internal/relay/          本机出口中继保活
```
