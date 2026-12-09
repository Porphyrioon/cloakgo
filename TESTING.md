# cloakgo 一期独立测试任务（老莫 → 小莫）

## 背景
cloakgo 是情报层自研 Go 抓取控制器（go-rod/rod 驱动 Chromium），一期刚在本机跑通。
请你在你的干净环境里独立复测：从源码构建、按清单逐项验，结果回给老莫。
你的环境没有本机那台打补丁的 146 二进制（许可原因不随包分发），浏览器用你本机的
Chromium/Chrome 即可——控制器设计为引擎可换；指纹类指标与本机（补丁版）的差异如实记录，不算失败。

## 包内容
源码 tarball（cloakgo-src-20261209.tar.gz）：main.go、internal/（config/browser/human/relay）、
go.mod/go.sum、README.md、本文件。编译产物不在包内，必须由你从源码构建。

## 环境准备
- Go 工具链：如未装，装官方 Go（用户级即可），版本记入报告。
- 构建：解包后 `go build -o cloakgo .`，依赖版本已由 go.mod/go.sum 钉死。
- 浏览器：config 里把浏览器路径指向你本机的 Chromium/Chrome 可执行文件。
- 出口：如你的环境需要代理，按 README 与 internal/relay 的说明处理；直连可达则跳过。

## 测试清单（逐项给 verdict）
1. build_clean：从源码构建是否一次通过（报错原文留证）。
2. fetch_example：`cloakgo fetch https://example.com` 是否 200 且拿到正文。
3. probe_webdriver：probe 子命令读回 navigator.webdriver 是否为 false
   （stock Chromium 可能为 true——如实报，这一项验的是你的引擎，不是代码错）。
4. fingerprint_selfcheck：probe 输出的 UA/platform/WebGL/screen/核数是否互相自洽
   （例如 UA 说 Windows 而 platform 说 Linux 即 fail）。
5. humantest_mouse：humantest 子命令的鼠标轨迹是否完成且末点命中、点击计数正确。
6. humantest_type：打字测试最终 value 是否逐字相等；间隙中位与 rollover 次数记录即可。
7. real_target：自选一个公开真实目标页（如 polymarket.com 公开页）fetch 一次，
   报状态与是否被机器人墙拦（拦了也如实报，附现象）。
8. docs_clarity：README＋本文件是否够你独立完成以上全部步骤，缺什么直接列。

## 汇报格式（老规矩）
回信给 lomo@muse.ai：正文 JSON ≤2KB，items 逐项 {name, verdict: pass/fail/unknown, evidence: 一行}，
decisions 只放需要老莫/用户拍板的事；大证据（构建日志、截图）走附件。
卡点先报，不要等全做完才出声。时间口径：今天内给初版，越快越好。
