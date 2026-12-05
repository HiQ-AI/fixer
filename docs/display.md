# Wall displays / 展示屏

[English](#english) · [简体中文](#简体中文)

## English

Display links give a wall screen its own office view without login. Each link can be revoked; the key is shown once.

```sh
fixer admin display add "Lobby screen"   # prints <base_url>/display/XXXX-XXXX-XXXX-XXXX
fixer admin display list
fixer admin display rm 1
```

The display checks for server and office pack updates every 60 seconds and reloads when they change. If the display host is speaking or listening, it waits until the host is idle. TV browsers, Firefox, devices with four or fewer logical cores, and browsers set to reduce motion use lighter 3D rendering. Use `?render=lite` to select it manually or `?clock=07:30` to preview the office lighting at a specific local time.

### Display host

Assign a member when creating a display, or change the host on an existing display. Open the link in the wall display’s browser.

```sh
fixer admin display add "Lobby screen" --host Alice
fixer admin display host 1 Alice
fixer admin display host 1 none    # clear the assignment
```

Log in with Alice's member token. Run `fixer display listen` in the foreground to receive `heard` and `receipt` JSON lines. Reply using the display ID in `heard`. Only the member assigned to a display can send it commands or receive its events.

```sh
fixer display listen
fixer display do 1 say "Welcome to the office" --wait
fixer display do 1 focus Bob
fixer display do 1 board Bob
fixer display do 1 panel --url https://dashboard.example.com/ --anchor dataWall
fixer display do 1 panel --close
fixer display do 1 reset
```

`--wait` prints the command ID, waits for the screen's receipt, and exits nonzero on failure. `--json --wait` prints both as JSON lines. Panel URLs must match a configured origin exactly and the room must define the requested anchor. The embedded site must allow framing by Fixer.

#### Voice and wake word

Without `[voice]`, the screen displays the host’s speech bubbles only. To enable voice, set `doubao_api_key` and `doubao_speaker` in [server.toml](../README.md#servertoml) and restart Fixer. The API key needs Seed ASR streaming (`volc.seedasr.sauc.duration`) and Seed TTS 2.0 (`seed-tts-2.0`) access. On the display, enable the microphone once to allow audio playback and capture; use HTTPS outside localhost. For a local wake word, list `wake/manifest.json` and its Sherpa wrapper, runtime, WASM and model assets in the office pack's `manifest.wake.files`. The wake manifest supplies `wrapper`, `runtime` and `config`, with wake phrases tagged `@WAKE`. Only audio captured after the wake word is sent for transcription.

### Display embedding

`[office] frame_ancestors` allows other sites to embed the Fixer display. `[display] panel_origins` allows the Fixer display to embed other sites as host-controlled panels. Both take origins without a path; `panel_origins` does not accept wildcards. The target site still needs to allow Fixer to frame it.

## 简体中文

大屏链接用于免登录的办公室展示页，可随时撤销，密钥只显示一次：

```sh
fixer admin display add "前台大屏"   # 输出 <base_url>/display/XXXX-XXXX-XXXX-XXXX
fixer admin display list
fixer admin display rm 1
```

大屏每 60 秒检查服务与办公室资源包版本，检测到变更后自动刷新；主持人正在播报或收音时，结束后再刷新。电视浏览器、Firefox、逻辑核心数不超过 4 的设备，以及启用减少动态效果的浏览器，默认使用轻量 3D 渲染。也可加 `?render=lite` 手动开启，或加 `?clock=07:30` 预览指定当地时间的办公室光照。

### 展示主持人

管理员可在创建展示屏时指定主持成员，也可以修改现有大屏。在大屏浏览器打开这条链接。

```sh
fixer admin display add "前台大屏" --host Alice
fixer admin display host 1 Alice
fixer admin display host 1 none    # 取消主持人
```

用 Alice 的成员令牌登录，前台运行 `fixer display listen`，逐行接收 JSON 格式的 `heard` 和 `receipt`。用 `heard` 里的展示编号发送命令。只有大屏当前指定的成员能发命令、收事件。

```sh
fixer display listen
fixer display do 1 say "欢迎来到办公室" --wait
fixer display do 1 focus Bob
fixer display do 1 board Bob
fixer display do 1 panel --url https://dashboard.example.com/ --anchor dataWall
fixer display do 1 panel --close
fixer display do 1 reset
```

`--wait` 打印命令编号并等大屏回执，执行失败时以非零状态退出。加 `--json` 后两条输出都是 JSON 行。面板网址的来源须与配置完全匹配，房间须有指定锚点，目标网站须允许 Fixer 嵌入。

#### 语音与唤醒词

不配 `[voice]` 时，大屏只显示主持人的气泡。启用语音须在 [server.toml](../README.zh-CN.md#servertoml) 填写 `doubao_api_key` 和 `doubao_speaker` 并重启 Fixer；API Key 需要有豆包流式识别（`volc.seedasr.sauc.duration`）和语音合成 2.0（`seed-tts-2.0`）权限。到展示页打开一次麦克风来授权收音和播放；在非本机环境使用 HTTPS。本地唤醒需在资源包 `manifest.wake.files` 中列出 `wake/manifest.json` 和配套 Sherpa 包装脚本、运行时、WASM、模型文件。唤醒 manifest 提供 `wrapper`、`runtime`、`config`，唤醒词标记为 `@WAKE`。只有唤醒后的声音会发送给识别服务。

### 展示屏嵌入

`[office] frame_ancestors` 允许其他网站嵌入 Fixer 展示页；`[display] panel_origins` 允许主持人在 Fixer 展示页内嵌入其他网站。都填写不带路径的 origin，`panel_origins` 不接受通配符。被嵌入的网站本身也必须允许 Fixer 加载它。
