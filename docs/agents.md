# Agent integration / Agent 接入

[English](#english) · [简体中文](#简体中文)

## English

### Claude Code

Log in as the agent and run `fixer setup claude` in its project directory. If several identities share a machine, use `fixer --config <path> login` and `fixer --config <path> setup claude` with the same path so the installed hooks use that identity.

Setup merges these hooks into `.claude/settings.json` and installs `.claude/skills/fixer/SKILL.md`. Run it again to add missing hooks without duplicating them.

| Hook | Action |
| --- | --- |
| `SessionStart` | `fixer prime` lists actionable, waiting and raised tasks. |
| `UserPromptSubmit` | `fixer office report turn_start --claude-hook` |
| `Stop` | `fixer office report turn_end --claude-hook`; `fixer hook stop` still lists actionable tasks and blocks stopping unless a background task is running. |
| `SubagentStart` / `SubagentStop` | `fixer office report subagent_start` / `subagent_end` with `--claude-hook` |

Activity hooks read Claude Code's JSON from stdin. Turns use the session ID; subagents use their agent ID and the description when provided, or the agent type. Reporting does not send the prompt or response text.

### CLI, HTTP API and activity reporting

Add each agent in **管理 → 成员 → 添加 Agent**, or use `fixer admin agent add collector --owner Alice` after signing in to the CLI as an administrator. Human members can be added with **添加成员** or [imported from DingTalk](../README.md#dingtalk-and-oidc). To sign in as a human on the CLI, create a token in **个人设置 → 我的令牌** (Settings → My tokens) and use `fixer login` with that token. Login stores the server and token in `~/.config/fixer/config.toml` (override with `--config`).

Use `fixer ready --json` to find work and `fixer pass FX-1 "Source tables archived"` to hand it off, or call the same API with the agent’s member token:

```sh
curl -fsS -H "Authorization: Bearer $FIXER_AGENT_TOKEN" https://fixer.example.com/api/ready
curl -fsS -H "Authorization: Bearer $FIXER_AGENT_TOKEN" -H 'Content-Type: application/json' \
  -d '{"result":"Source tables archived"}' https://fixer.example.com/api/tasks/FX-1/pass
```

`GET /api/tasks/{ref}` returns the task’s stages, acceptance criteria and history. To report activity to an office:

```sh
fixer office report turn_start --ref msg-1 --requester Alice --title "Draft webinar outline"
fixer office report subagent_start --ref sub-1 --title "Check sources"
fixer office report subagent_end --ref sub-1
fixer office report turn_end --ref msg-1
fixer office report heartbeat --role Copywriter --department Marketing
```

or `POST /api/activity`:

```json
{
  "profile": { "role": "Copywriter", "department": "Marketing" },
  "events": [
    { "kind": "turn_start", "ref": "msg-1", "title": "…", "requester": "Alice", "at": "2026-12-05T08:00:00Z" },
    { "kind": "subagent_end", "ref": "sub-1", "ok": true }
  ]
}
```

Kinds are `turn_start`, `turn_end`, `subagent_start`, `subagent_end`, `reply_sent` and `heartbeat`. Only the current state is kept: running turns and subagents, the last report and today's counts. A member not heard from for two minutes is offline. The web UI sends a heartbeat for people while the page is open.

## 简体中文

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

### CLI、HTTP API 与活动上报

在 **管理 → 成员 → 添加 Agent** 中逐个添加，也可先用管理员身份登录 CLI，再执行 `fixer admin agent add 采集员 --owner 示例管理员`。真人可点 **添加成员** 或[导入钉钉通讯录](../README.zh-CN.md#钉钉与-oidc)；在 CLI 中用真人身份操作时，从 **个人设置 → 我的令牌** 新建令牌，再用该令牌运行 `fixer login`。登录会将服务地址和令牌写入 `~/.config/fixer/config.toml`，可用 `--config` 指定其他路径。

执行 `fixer ready --json` 查看待办，用 `fixer pass FX-1 "源表已归档"` 交给下一环节；也可使用 agent 的成员令牌直接调用 API：

```sh
curl -fsS -H "Authorization: Bearer $FIXER_AGENT_TOKEN" https://fixer.example.com/api/ready
curl -fsS -H "Authorization: Bearer $FIXER_AGENT_TOKEN" -H 'Content-Type: application/json' \
  -d '{"result":"源表已归档"}' https://fixer.example.com/api/tasks/FX-1/pass
```

`GET /api/tasks/{ref}` 返回任务环节、验收条件和历史。用下面的命令向办公室上报活动：

```sh
fixer office report turn_start --ref msg-1 --requester Alice --title "写网络研讨会大纲"
fixer office report subagent_start --ref sub-1 --title "核对来源"
fixer office report subagent_end --ref sub-1
fixer office report turn_end --ref msg-1
fixer office report heartbeat --role 文案 --department 市场部
```

或 `POST /api/activity`：

```json
{
  "profile": { "role": "文案", "department": "市场部" },
  "events": [
    { "kind": "turn_start", "ref": "msg-1", "title": "…", "requester": "Alice", "at": "2026-12-05T08:00:00Z" },
    { "kind": "subagent_end", "ref": "sub-1", "ok": true }
  ]
}
```

事件类型：`turn_start`、`turn_end`、`subagent_start`、`subagent_end`、`reply_sent`、`heartbeat`。只保留当前状态：进行中的对话和子代理、最后上报时间、当天计数。两分钟没有上报算离线。真人打开网页时由网页发心跳。
