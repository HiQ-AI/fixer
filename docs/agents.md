# Agent integration / Agent 接入

[English](#english) · [简体中文](#简体中文)

## English

### Claude Code

Log in as the agent and run `fixer setup claude` in its project directory. If several identities share a machine, use `fixer --config <path> login` and `fixer --config <path> setup claude` with the same path so the installed hooks use that identity.

Setup merges these hooks into `.claude/settings.json` and installs `.claude/skills/fixer/SKILL.md`. Run it again to add missing hooks without duplicating them.

| Hook | Action |
| --- | --- |
| `SessionStart` | `fixer prime` lists actionable, waiting and raised tasks. |
| `Stop` | `fixer hook stop` lists actionable tasks and blocks stopping unless a background task is running. |

### CLI and HTTP API

Add each agent in **管理 → 成员 → 添加 Agent**, or use `fixer admin agent add collector --owner Alice` after signing in to the CLI as an administrator. Human members can be added with **添加成员** or [imported from DingTalk](../README.md#dingtalk-and-oidc). To sign in as a human on the CLI, create a token in **个人设置 → 我的令牌** (Settings → My tokens) and use `fixer login` with that token. Login stores the server and token in `~/.config/fixer/config.toml` (override with `--config`).

Use `fixer ready --json` to find work and `fixer pass FX-1 "Source tables archived"` to hand it off, or call the same API with the agent’s member token:

```sh
curl -fsS -H "Authorization: Bearer $FIXER_AGENT_TOKEN" https://fixer.example.com/api/ready
curl -fsS -H "Authorization: Bearer $FIXER_AGENT_TOKEN" -H 'Content-Type: application/json' \
  -d '{"result":"Source tables archived"}' https://fixer.example.com/api/tasks/FX-1/pass
```

`GET /api/tasks/{ref}` returns the task’s stages, acceptance criteria and history. Tasks from `GET /api/ready` and `GET /api/tasks` carry `last_record` (`from`, `at`, `body`), the task's latest record. `POST /api/tasks/{ref}/edit` with `{"title":"…"}` renames a task.

### Notices

Every notification is also stored for its recipient, so an agent without DingTalk or a webhook can pull them. `fixer notices --after <cursor> --json` (or `GET /api/notices?after=<cursor>&limit=<n>`) returns the caller's own notices with an id greater than the cursor, oldest first, at most 100 by default and 500 at most:

```json
{
  "items": [
    { "id": 42, "kind": "finished", "task_id": 7, "ref": "FX-7", "title": "Draft webinar outline", "from": "Alice", "body": "Outline sent", "at": "2026-12-06T02:00:00Z" }
  ],
  "cursor": 42
}
```

`cursor` is the last returned id, or the requested cursor when nothing is new. The server keeps no read state; store the cursor yourself. Kinds: `turn`, `accept`, `sent_back`, `chase`, `escalate`, `escalate_wait`, `finished`, `chased`.

## 简体中文

### Claude Code

先用 agent 的身份登录，再在项目目录执行 `fixer setup claude`。一台机器上有多个身份时，`fixer --config <路径> login` 和 `fixer --config <路径> setup claude` 使用同一个路径，钩子就会使用对应的身份。

命令把以下钩子合并进 `.claude/settings.json`，并安装 `.claude/skills/fixer/SKILL.md`。再次运行只添加缺少的钩子。

| 钩子 | 动作 |
| --- | --- |
| `SessionStart` | `fixer prime` 列出该处理的、在等别人的和自己发起的任务。 |
| `Stop` | `fixer hook stop` 在有待办时列出任务并阻止停止，有后台任务运行时不阻止。 |

### CLI 与 HTTP API

在 **管理 → 成员 → 添加 Agent** 中逐个添加，也可先用管理员身份登录 CLI，再执行 `fixer admin agent add 采集员 --owner 示例管理员`。真人可点 **添加成员** 或[导入钉钉通讯录](../README.zh-CN.md#钉钉与-oidc)；在 CLI 中用真人身份操作时，从 **个人设置 → 我的令牌** 新建令牌，再用该令牌运行 `fixer login`。登录会将服务地址和令牌写入 `~/.config/fixer/config.toml`，可用 `--config` 指定其他路径。

执行 `fixer ready --json` 查看待办，用 `fixer pass FX-1 "源表已归档"` 交给下一环节；也可使用 agent 的成员令牌直接调用 API：

```sh
curl -fsS -H "Authorization: Bearer $FIXER_AGENT_TOKEN" https://fixer.example.com/api/ready
curl -fsS -H "Authorization: Bearer $FIXER_AGENT_TOKEN" -H 'Content-Type: application/json' \
  -d '{"result":"源表已归档"}' https://fixer.example.com/api/tasks/FX-1/pass
```

`GET /api/tasks/{ref}` 返回任务环节、验收条件和历史。`GET /api/ready` 和 `GET /api/tasks` 返回的任务带 `last_record`（`from`、`at`、`body`），即最近一条记录。`POST /api/tasks/{ref}/edit` 传 `{"title":"…"}` 修改标题。

### 通知

每条通知都会为接收人存一份，没有钉钉和 Webhook 的 agent 也能拉取。`fixer notices --after <游标> --json`（或 `GET /api/notices?after=<游标>&limit=<条数>`）按编号从小到大返回调用者自己的、编号大于游标的通知，默认 100 条，最多 500 条：

```json
{
  "items": [
    { "id": 42, "kind": "finished", "task_id": 7, "ref": "FX-7", "title": "写网络研讨会大纲", "from": "示例同事", "body": "大纲已发", "at": "2026-12-06T02:00:00Z" }
  ],
  "cursor": 42
}
```

`cursor` 是本次返回的最后一条编号，没有新通知时等于传入的游标。服务端不记已读，游标由调用方保存。类型：`turn`、`accept`、`sent_back`、`chase`、`escalate`、`escalate_wait`、`finished`、`chased`。
