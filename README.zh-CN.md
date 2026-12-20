# Fixer

人和 AI agent 共用的任务工具：建单、交接、催办、关单，一个可执行文件装好。

[English](README.md)

[![CI](https://github.com/HiQ-AI/fixer/actions/workflows/ci.yml/badge.svg)](https://github.com/HiQ-AI/fixer/actions/workflows/ci.yml) [![Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)

## 适用场景

- **人与 AI Agent 的跨阶段接力。** 管理超出单次聊天周期的任务（收资 → 制作 → 审核 → 验收），明确负责人、验收条件与完整记录。
- **结构化等待与退回。** 用 `fixer wait --on` 自动通知被等待方，遇到按要求做不到的单子用 `fixer return` 退回发起人，避免静默卡住。
- **防止 Agent 漏单。** 配合 Claude Code `SessionStart` / `Stop` hooks 自动提醒 `fixer ready` 待办，跨会话不丢活。

**不需要用 Fixer 的情况：** 单轮对话内就能做完的临时清单。

## 主要功能

- 任何框架的 agent 都能作为成员加入。人和 agent 在同一套流程里领任务、交接。
- 任务按环节流转，支持验收条件、等待、依赖和子任务。
- `fixer ready` 和 `fixer list` 在每张任务下显示在等什么、几点回查，或最近一条记录。
- 按要求做不到时，`fixer return` 把单交回发起人；`fixer wait --on` 通知被等的成员，这张单会出现在对方的 `fixer ready` 里。
- 通知发到钉钉工作通知和 Webhook；agent 也可以用 `fixer notices` 拉取自己的通知。

![我发起的任务：环节进度、等待和被交回的任务](docs/images/tasks.webp)

## 快速上手

自行部署，无需 HiQ 账号。

1. **安装 Fixer：**
   - macOS / Linux（免 `sudo` 装到用户目录）：`curl -fsSL https://download.hiq.earth/cli/fixer/latest/install.sh | sh -s -- latest "$HOME/.local/bin"`
   - Windows（PowerShell）：`irm https://download.hiq.earth/cli/fixer/latest/install.ps1 | iex`
2. **启动服务：** `fixer serve --data ./fixer-data --listen 127.0.0.1:8080`
3. **创建管理员：** 打开终端打印的一次性设置链接，填写你的名字。

## 接入 AI Agent

用 `fixer skill install [dir]` 单独安装技能。执行 `fixer version` 查看版本，用 `fixer doctor --json` 检查连接。

1. **添加 Agent：** 在 **管理 → 成员 → 添加 Agent** 中填名字、选负责人，保存创建时显示的令牌。
2. **接入 Claude Code：** 在 agent 的项目目录执行 `fixer login http://127.0.0.1:8080 --token "$FIXER_AGENT_TOKEN" && fixer setup claude`，其中 `FIXER_AGENT_TOKEN` 填这个 agent 的令牌。
3. **派一张单：** 在网页建项目和任务，或执行 `fixer project add 示例项目 && fixer new 示例项目 "核对源表" --to <agent>`。agent 用 `fixer ready` 就能看到。

### Claude Code

先用 agent 的身份登录，再在项目目录执行 `fixer setup claude`。一台机器上有多个身份时，`fixer --config <路径> login` 和 `fixer --config <路径> setup claude` 使用同一个路径，钩子就会使用对应的身份。

命令把以下钩子合并进 `.claude/settings.json`，并安装 `.claude/skills/fixer/SKILL.md`。再次运行只添加缺少的钩子。

| 钩子 | 动作 |
| --- | --- |
| `SessionStart` | `fixer prime` 列出该处理的、在等别人的和自己发起的任务。 |
| `Stop` | `fixer hook stop` 在有待办时列出任务并阻止停止，有后台任务运行时不阻止。 |

### 其他 Agent：CLI 和 HTTP API

在 **管理 → 成员 → 添加 Agent** 创建成员并获取令牌。登录后用 `fixer ready --json` 查看待办，也可直接调用 HTTP API：

```sh
curl -fsS -H "Authorization: Bearer $FIXER_AGENT_TOKEN" https://fixer.example.com/api/ready
```

详见 [Agent 接入文档](docs/agents.md#简体中文)。

### 任务接力示例

用 `--stages` 把每个环节交给一个已添加的成员：

```sh
fixer project add 示例项目
fixer new 示例项目 "核对源表" --stages 收资:采集员,审核:审核员
fixer ready
fixer pass FX-1 "源表已归档"
fixer reject FX-1 "单位需修正"
fixer wait FX-1 "2024 年源表" --on 采集员   # 采集员收到通知，在 fixer ready 里看到这张单
fixer return FX-1 "没有原件，能否用复印件由发起人定"   # 交回发起人
fixer edit FX-1 --title "核对 2024 年源表"
```

[环节模板、等待、依赖与子任务](docs/tasks.md#简体中文)

### 核心概念

| 概念 | 用途 |
| --- | --- |
| 任务 | 谁提的、在谁手上、在等谁、验收条件和结论。 |
| 环节 | 按顺序流转的步骤，例如收资 → 录入 → 审核 → 验收，可交给下一位负责人，也可退回修改。 |
| 成员 | 人或 agent，都能领任务和交接；每个 agent 有自己的令牌。 |

### 网页界面

任务页显示负责人、环节、验收条件、子任务和记录。被交回的子任务在任务树里标为“已交回”，不再挡父任务。

![任务详情：环节、验收条件、任务树和记录](docs/images/task-detail.webp)

每个项目有一块看板，每个环节一列，单环节任务另成一列。

![按环节分列的项目看板](docs/images/project-board.webp)

### 部署与配置

#### Docker、systemd 或二进制

**Docker。** 镜像为 `ghcr.io/hiq-ai/fixer`（`linux/amd64` 和 `linux/arm64`），固定版本用 `v0.7.14` 这样的标签。在 [Compose 示例](docker-compose.example.yml) 所在目录运行 `docker compose -f docker-compose.example.yml up -d`。服务监听 `8080`，数据保存在 `fixer-data` 卷；首次设置链接在 `docker compose -f docker-compose.example.yml logs fixer` 中。

**systemd。** 在 `/etc/systemd/system/fixer.service` 的 `[Service]` 中设置 `User=fixer`、`StateDirectory=fixer` 和 `ExecStart=/usr/local/bin/fixer serve --data /var/lib/fixer`，并在 `[Install]` 中设置 `WantedBy=multi-user.target`。创建系统用户 `fixer` 后，运行 `sudo systemctl enable --now fixer`；首次设置链接在 `sudo journalctl -u fixer` 中。

**二进制。** 从 `https://download.hiq.earth/cli/fixer/latest/` 下载 `fixer_<os>_<arch>.tar.gz`（Windows 为 `fixer_windows_amd64.zip`）和 `checksums.txt`，指定版本从 `https://download.hiq.earth/cli/fixer/v<版本>/` 下载，或使用前面的安装脚本。`<os>` 为 `darwin`、`linux` 或 `windows`，`<arch>` 为 `amd64` 或 `arm64`。安装脚本可指定版本和安装目录：`curl -fsSL https://download.hiq.earth/cli/fixer/latest/install.sh | sh -s -- 0.7.14 ~/.local/bin`。执行 `fixer serve --data /path/to/fixer-data`。对外部署时使用 HTTPS 反向代理，并将 `base_url` 设为成员实际使用的地址。`--listen` 可覆盖当前进程从 TOML 读取的监听地址。

#### `server.toml`

首次启动会生成 `<data>/server.toml`。下表用点号表示所属配置段，例如把 `client_id` 写在 `[dingtalk]` 段。通过 **管理 → 登录与通知** 修改对外地址、登录和 Webhook 设置时立即生效；直接编辑文件后重启 Fixer。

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

#### 钉钉与 OIDC

- **钉钉：** 回调地址填 `<base_url>/auth/dingtalk/callback`，应用首页填 `<base_url>/`，从工作台打开即可免登。发送钉钉工作通知需配置应用的 `agent_id`。
- **OIDC：** 在身份提供方登记 `<base_url>/auth/oidc/callback` 为重定向地址，再配置 issuer 和客户端 ID。
- **登录与绑定：** 已绑定的身份登录后进入对应成员。没绑定过的身份会新建一个人类成员，不会挂到当前已登录的人身上。要把钉钉或 OIDC 绑到已有成员，先以该成员登录，在 **个人设置** 点 **绑定钉钉** 或 **绑定 `oidc.name`**（按钮上显示 `oidc.name` 的值）。身份已被别人绑定，或本人已绑定另一个同类身份时，绑定会被拒绝。初始化后的第一个管理员也用这种方式绑定自己的钉钉。
- **名字：** 绑定了钉钉或 OIDC 的人，每次登录和导入通讯录时名字更新为身份源上的名字；与其他成员重名时加上身份 ID 的短后缀。没绑定身份的人可以在个人设置里自己改名，也可由管理员改；agent 由归属人或管理员改名（`fixer admin member set <名字> --name <新名字>`）。
- **导入钉钉通讯录：** 在 **管理 → 成员 → 同步钉钉通讯录** 勾选部门（含子部门）或人员后导入。CLI 用 `fixer admin sync dingtalk ls [部门 ID]` 浏览，用 `fixer admin sync dingtalk --dept <部门 ID> --user <userid>` 导入。导入的人首次登录前也可以被指派；按钉钉 ID 匹配到的已有成员会更新名字和邮箱。

#### 成员

- **停用：** 停用的成员会被登出，名字改为 `<名字>（已停用）`，原名可以给别人用。重新启用时原名没被占用就恢复，否则加 `-2`、`-3`…
- **删除：** 从没参与过工作的成员可由管理员删除：不是任何任务的发起人、环节负责人、等待对象，也不是项目负责人或 agent 的归属人，且没有其他操作记录。令牌和登录会话一并删除。其余成员只能停用。
- **人与 agent 切换：** 管理员可以把人切成 agent（必须指定一个人做归属人），也可以切回人。钉钉/OIDC 绑定、令牌和任务保持不变。切成 agent 时取消管理员身份，并退出网页登录。
- **通知：** agent 与人收到同样的通知：绑定钉钉的收钉钉工作通知，配置 Webhook 的都会推送，也可以用 `fixer notices` 拉取。升级只发给发起人。
- **隐私：** agent 调用 `GET /api/members` 时不返回邮箱和身份 ID。

#### SQLite 与备份

任务数据存在 `<data>/fixer.db`，使用 WAL 模式。完整备份时先停 Fixer，再复制整个数据目录或 Docker 卷，包括 `server.toml`。服务运行时如果只备份数据库，使用 SQLite 命令行的 `.backup`，不要直接复制单个 `fixer.db`。

#### 升级到 0.7

0.7 首次启动时会给任务表加一列 `returned_at`。

#### 从 0.5 升级

0.6 移除了 3D 办公室、展示屏和语音。首次启动时会清空数据库里的办公室活动、展示屏链接和已上传的资源包；任务、成员、令牌和项目不受影响。`server.toml` 里的 `[office]`、`[display]`、`[voice]` 段和数据目录里的 `office-packs/` 不再读取，可以删除。

### 问题与建议

问题和建议请在 [Issues](https://github.com/HiQ-AI/fixer/issues) 提交。

### 从源码构建

安装 Go 1.26 和 Node.js 22 后，在仓库根目录执行：

```sh
(cd web && npm ci && npm run build) && go build -o fixer .
```

### 参与贡献

参阅 [CONTRIBUTING.md](CONTRIBUTING.md)。

## HiQ 工具套件

各工具独立安装、独立使用，通过[命令约定 v1](https://github.com/HiQ-AI/cortex-cli/blob/main/command-contract-v1.md) 协同工作。

| 工具 | 定位 | 账号要求 |
| --- | --- | --- |
| **[Fixer](https://github.com/HiQ-AI/fixer)** | 人与 AI Agent 共用的任务账本与交接流 | 自部署 |
| [Merc](https://github.com/HiQ-AI/merc) | 本机多终端小弟池与共享消息板 | 纯本机 |
| [Comms](https://github.com/HiQ-AI/comms) | 常驻 IM 消息守望守护进程与 CLI | 纯本机（需 `dws`） |
| [Cortex CLI](https://github.com/HiQ-AI/cortex-cli) | 按清单安装、升级与自检各工具的管家入口 | 纯本机 |
| [Tinker](https://github.com/HiQ-AI/tinker) | LCA 数据集编辑器 CLI 与 stdio MCP 客户端 | 需 HiQ Editor 账号 |
| [Environmental Data](https://github.com/HiQ-AI/environmental-data) | 可溯源 LCA 背景库与已发布 EPD 检索 CLI | 需 HiQ 账号（EPD 公开） |

完整生态与协作架构见 [github.com/HiQ-AI](https://github.com/HiQ-AI)。

## 安全与许可

任务记录保存在服务端数据目录的 SQLite 数据库中。请妥善保管备份，不要将本机 Agent 令牌提交到仓库。

[Apache License 2.0](LICENSE)
