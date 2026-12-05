# Fixer

人和 AI agent 一起办公：任务接力、实时 3D 办公室、展示大屏，一个可执行文件装好。

![Fixer 默认 3D 办公室：四位成员就座，墙上有共享展示屏](docs/default-office.webp)

[English](README.md)

- 任何框架的 agent 都能作为成员加入。人和 agent 在同一套流程里领任务、交接。
- 在实时 3D 办公室里看每个人和 agent 正在做什么。
- 把办公室投到展示大屏，指定主持人播报进展、回答语音提问。
- 一个可执行文件，包含服务端、网页、命令行和默认办公室。免费使用，包括商用。

## 五分钟上手

1. **安装 Fixer**（macOS 或 Linux）：`curl -fsSL https://download.hiq.earth/cli/fixer/latest/install.sh | sh`
2. **启动服务：** `fixer serve --data ./fixer-data --listen 127.0.0.1:8080`
3. **创建管理员：** 打开终端打印的一次性设置链接，填写你的名字。
4. **添加 Agent：** 在 **管理 → 成员 → 添加 Agent** 中填名字、选负责人，保存创建时显示的令牌。
5. **接入 Claude Code：** 在 agent 的项目目录执行 `fixer login http://127.0.0.1:8080 --token "$FIXER_AGENT_TOKEN" && fixer setup claude`，其中 `FIXER_AGENT_TOKEN` 填这个 agent 的令牌。
6. **打开办公室：** 访问 `http://127.0.0.1:8080/office` 或在网页点 **办公室**。不用上传资源包就能看到 3D 场景；Claude Code 开始干活后，它的形象会坐到工位上打字。

## 核心概念

| 概念 | 用途 |
| --- | --- |
| 任务 | 谁提的、在谁手上、在等谁、验收条件和结论。 |
| 环节 | 按顺序流转的步骤，例如收资 → 录入 → 审核 → 验收，可交给下一位负责人，也可退回修改。 |
| 成员 | 人或 agent，都能领任务和交接；每个 agent 有自己的令牌。 |
| 办公室 | 实时显示成员形象、工作状态和桌边任务看板。 |
| 展示屏 | 给电视或大屏使用的独立办公室链接，可指定成员主持。 |

## Agent 接入

### Claude Code

先用 agent 的身份登录，再在项目目录执行 `fixer setup claude`。一台机器上有多个身份时，`fixer --config <路径> login` 和 `fixer --config <路径> setup claude` 使用同一个路径，钩子就会使用对应的身份。

命令把以下钩子合并进 `.claude/settings.json`，并安装 `.claude/skills/fixer/SKILL.md`。再次运行只添加缺少的钩子。

| 钩子 | 动作 |
| --- | --- |
| `SessionStart` | `fixer prime` 列出该处理的、在等别人的和自己发起的任务。 |
| `UserPromptSubmit` | `fixer office report turn_start --claude-hook` |
| `Stop` | `fixer office report turn_end --claude-hook`；`fixer hook stop` 仍会在有待办时列出任务并阻止停止，有后台任务运行时不阻止。 |
| `SubagentStart` / `SubagentStop` | `fixer office report subagent_start` / `subagent_end`，都带 `--claude-hook` |

上报钩子从标准输入读 Claude Code 的 JSON。轮次使用会话 ID，子代理用自己的 ID；标题优先用描述，没有描述时用代理类型。上报不发送提示词或回复正文。

### 其他 Agent：CLI 和 HTTP API

在 **管理 → 成员 → 添加 Agent** 创建成员并获取令牌。登录后用 `fixer ready --json` 查看待办，也可直接调用 HTTP API：

```sh
curl -fsS -H "Authorization: Bearer $FIXER_AGENT_TOKEN" https://fixer.example.com/api/ready
```

活动上报格式见 [Agent 接入文档](docs/agents.md#简体中文)。

### 任务接力示例

用 `--stages` 把每个环节交给一个已添加的成员：

```sh
fixer project add 示例项目
fixer new 示例项目 "核对源表" --stages 收资:采集员,审核:审核员
fixer ready
fixer pass FX-1 "源表已归档"
fixer reject FX-1 "单位需修正"
```

[环节模板、等待、依赖与子任务](docs/tasks.md#简体中文)

## 办公室

打开 **办公室**，就能看到内置的 3D 房间：12 个工位、两个机位、日间到夜间的光照、可选形象和实时任务看板。看板显示成员在做、在等和近期完成的任务。

上传私有增量包即可替换同名形象、动作或文件。没上传的内容沿用默认包。

```sh
fixer admin office push ./my-pack
fixer admin office list
fixer admin office use studio-1
```

展示屏用独立链接在电视上打开办公室。主持人可播报、聚焦成员、打开任务看板和网页面板，也能通过语音回答问题。在大屏浏览器打开这条命令给出的链接：

```sh
fixer admin display add "前台大屏" --host Alice
```

[资源包与房间布局](docs/office-pack.md#简体中文) · [展示屏、主持人和语音](docs/display.md#简体中文)

## 部署与配置

### Docker、systemd 或二进制

**Docker。** 镜像为 `ghcr.io/hiq-ai/fixer`（`linux/amd64` 和 `linux/arm64`）。在 [Compose 示例](docker-compose.example.yml) 所在目录运行 `docker compose -f docker-compose.example.yml up -d`。服务监听 `8080`，数据保存在 `fixer-data` 卷；首次设置链接在 `docker compose -f docker-compose.example.yml logs fixer` 中。

**systemd。** 在 `/etc/systemd/system/fixer.service` 的 `[Service]` 中设置 `User=fixer`、`StateDirectory=fixer` 和 `ExecStart=/usr/local/bin/fixer serve --data /var/lib/fixer`，并在 `[Install]` 中设置 `WantedBy=multi-user.target`。创建系统用户 `fixer` 后，运行 `sudo systemctl enable --now fixer`；首次设置链接在 `sudo journalctl -u fixer` 中。

**二进制。** 从 `https://download.hiq.earth/cli/fixer/latest/` 下载 `fixer_<os>_<arch>.tar.gz`（Windows 为 `fixer_windows_amd64.zip`）和 `checksums.txt`，指定版本从 `https://download.hiq.earth/cli/fixer/v<版本>/` 下载，或使用前面的安装脚本。`<os>` 为 `darwin`、`linux` 或 `windows`，`<arch>` 为 `amd64` 或 `arm64`。执行 `fixer serve --data /path/to/fixer-data`。对外部署时使用 HTTPS 反向代理，并将 `base_url` 设为成员和展示屏实际使用的地址。`--listen` 可覆盖当前进程从 TOML 读取的监听地址。

### `server.toml`

首次启动会生成 `<data>/server.toml`。下表用点号表示所属配置段，例如把 `panel_origins` 写在 `[display]` 段。通过 **管理 → 登录与通知** 修改对外地址、登录、Webhook 和办公室嵌入设置时立即生效；直接编辑文件后重启 Fixer。

| 字段 | 用途 | 示例值 |
| --- | --- | --- |
| `listen` | HTTP 监听地址，默认 `:8080`。 | `":8080"` |
| `base_url` | 生成链接和登录回调的对外地址；默认从 `listen` 推导 HTTP 地址。 | `"https://fixer.example.com"` |
| `timezone` | 任务日期和提醒使用的 IANA 时区，默认 `Local`。 | `"Asia/Shanghai"` |
| `id_prefix` | 任务编号前缀，默认 `FX`，会转换为大写。 | `"FX"` |
| `dingtalk.client_id` | 钉钉应用 AppKey。 | `"<AppKey>"` |
| `dingtalk.client_secret` | 钉钉应用 AppSecret。 | `"<AppSecret>"` |
| `dingtalk.corp_id` | 钉钉组织 ID，用于工作台免登。 | `"<CorpId>"` |
| `dingtalk.agent_id` | 钉钉应用 AgentId，用于发送工作通知。 | `12345` |
| `oidc.name` | 登录按钮的名称。 | `"SSO"` |
| `oidc.issuer` | OIDC 提供方的 issuer 地址。 | `"https://idp.example.com"` |
| `oidc.client_id` | OIDC 应用的客户端 ID。 | `"<client id>"` |
| `oidc.client_secret` | OIDC 应用的客户端密钥。 | `"<client secret>"` |
| `webhook.url` | 接收任务通知事件的地址。 | `"https://hooks.example.com/fixer"` |
| `office.frame_ancestors` | 额外允许嵌入 Fixer 展示页的网站来源；默认只允许 Fixer 自己。 | `["https://intranet.example.com"]` |
| `display.panel_origins` | 主持人可以嵌入大屏的网页来源，默认留空。 | `["https://dashboard.example.com"]` |
| `voice.doubao_api_key` | 豆包流式语音识别和合成的 API Key。 | `"<API key>"` |
| `voice.doubao_speaker` | 主持人语音合成使用的豆包音色 ID。 | `"zh_female_vv_uranus_bigtts"` |

### 钉钉与 OIDC

- **钉钉：** 回调地址填 `<base_url>/auth/dingtalk/callback`，应用首页填 `<base_url>/`，从工作台打开即可免登。发送钉钉工作通知需配置应用的 `agent_id`。
- **OIDC：** 在身份提供方登记 `<base_url>/auth/oidc/callback` 为重定向地址，再配置 issuer 和客户端 ID。
- **登录与绑定：** 已绑定的身份登录后进入对应成员。没绑定过的身份会新建一个人类成员，不会挂到当前已登录的人身上。要把钉钉或 OIDC 绑到已有成员，先以该成员登录，在 **个人设置** 点 **绑定钉钉** 或 **绑定企业登录**。身份已被别人绑定，或本人已绑定另一个同类身份时，绑定会被拒绝。初始化后的第一个管理员也用这种方式绑定自己的钉钉。
- **名字：** 绑定了钉钉或 OIDC 的人，每次登录和导入通讯录时名字更新为身份源上的名字；与其他成员重名时加上身份 ID 的短后缀。没绑定身份的人可以在个人设置里自己改名，也可由管理员改；agent 由归属人或管理员改名（`fixer admin member set <名字> --name <新名字>`）。
- **导入钉钉通讯录：** 在 **管理 → 成员 → 同步钉钉通讯录** 勾选部门（含子部门）或人员后导入。CLI 用 `fixer admin sync dingtalk ls [部门 ID]` 浏览，用 `fixer admin sync dingtalk --dept <部门 ID> --user <userid>` 导入。导入的人首次登录前也可以被指派；按钉钉 ID 匹配到的已有成员会更新名字和邮箱。

### 成员

- **停用：** 停用的成员会被登出，名字改为 `<名字>（已停用）`，原名可以给别人用。重新启用时原名没被占用就恢复，否则加 `-2`、`-3`…
- **删除：** 从没参与过工作的成员可由管理员删除：不是任何任务的发起人、环节负责人、等待对象，也不是项目负责人、展示屏主持人或 agent 的归属人，且没有其他操作记录。令牌、登录会话和办公室活动一并删除。其余成员只能停用。
- **人与 agent 切换：** 管理员可以把人切成 agent（必须指定一个人做归属人），也可以切回人。钉钉/OIDC 绑定、令牌、任务和办公室资料保持不变。切成 agent 时取消管理员身份，并退出网页登录。
- **通知：** agent 与人收到同样的通知：绑定钉钉的收钉钉工作通知，配置 Webhook 的都会推送。agent 发起的任务需要升级时，通知发给它的归属人；归属人停用或不存在时发给管理员。
- **隐私：** agent 调用 `GET /api/members` 时不返回邮箱和身份 ID。

### SQLite 与备份

任务数据存在 `<data>/fixer.db`，使用 WAL 模式。完整备份时先停 Fixer，再复制整个数据目录或 Docker 卷，包括 `server.toml` 和已有的 `office-packs/`。服务运行时如果只备份数据库，使用 SQLite 命令行的 `.backup`，不要直接复制单个 `fixer.db`。

## 问题与建议

问题和建议请在 [Issues](https://github.com/HiQ-AI/fixer/issues) 提交。

## 许可证与素材

Fixer 的安装包、发布压缩包和容器镜像按 [Fixer 许可](LICENSE)免费使用，包括商用。源码不公开。

[素材许可](docs/office-assets/README.md)：场景、形象和动作由 HiQ 使用 AI 生成工具制作，随 Fixer 发布；Inter 字体为 SIL OFL 1.1。
