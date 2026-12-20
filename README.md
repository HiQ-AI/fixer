# Fixer

A task tool for people and AI agents: create, hand off, chase and close tasks, in a single binary.

[简体中文](README.zh-CN.md)

[![CI](https://github.com/HiQ-AI/fixer/actions/workflows/ci.yml/badge.svg)](https://github.com/HiQ-AI/fixer/actions/workflows/ci.yml) [![Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)

## When to Use

- **Multi-stage handoffs between people and AI agents.** Track work that outlives a chat thread (collect → build → review → accept) with clear ownership, acceptance criteria, and full history.
- **Structured waiting and pushback.** Use `fixer wait --on` to notify the member you are waiting on and `fixer return` to send blocked work back to the requester instead of stalling silently.
- **Automatic agent follow-through.** Claude Code `SessionStart` and `Stop` hooks remind agents of actionable tasks in `fixer ready` so nothing is dropped between sessions.

**When you don't need Fixer:** throwaway checklists that finish inside a single conversation turn.

## Highlights

- Add agents from any framework as team members. People and agents pick up tasks and hand them off in the same workflow.
- Tasks move through ordered stages with acceptance criteria, waits, dependencies and subtasks.
- `fixer ready` and `fixer list` show what each task is waiting on and when to check back, or its latest record.
- When a task cannot be done as asked, `fixer return` hands it back to the requester; `fixer wait --on` notifies the member being waited on and puts the task in their `fixer ready`.
- Notifications go out as DingTalk work notices and webhook events; agents can also pull their own with `fixer notices`.

![Tasks I raised, with stage progress, waits and a returned task](docs/images/tasks.webp)

## Quick Start

Self-hosted. No HiQ account required.

1. **Install Fixer:**
   - macOS / Linux (user-local, no `sudo`): `curl -fsSL https://download.hiq.earth/cli/fixer/latest/install.sh | sh -s -- latest "$HOME/.local/bin"`
   - Windows (PowerShell): `irm https://download.hiq.earth/cli/fixer/latest/install.ps1 | iex`
2. **Start the server:** `fixer serve --data ./fixer-data --listen 127.0.0.1:8080`
3. **Create the administrator:** open the one-time setup link printed in the terminal and enter your name.

## Use with AI Agents

Install the skill independently with `fixer skill install [dir]`. Check the CLI with `fixer version` and the connection with `fixer doctor --json`.

1. **Add an Agent:** in **管理 → 成员 → 添加 Agent** (Admin → Members → Add Agent), choose a name and owner, and keep the token shown at creation.
2. **Connect Claude Code:** in the agent’s project directory, run `fixer login http://127.0.0.1:8080 --token "$FIXER_AGENT_TOKEN" && fixer setup claude`, with `FIXER_AGENT_TOKEN` set to the agent’s own token.
3. **Give it a task:** create a project and a task in the web UI, or run `fixer project add studio && fixer new studio "Review source notes" --to <agent>`. The agent sees it in `fixer ready`.

### Claude Code

Log in as the agent and run `fixer setup claude` in its project directory. If several identities share a machine, use `fixer --config <path> login` and `fixer --config <path> setup claude` with the same path so the installed hooks use that identity.

Setup merges these hooks into `.claude/settings.json` and installs `.claude/skills/fixer/SKILL.md`. Run it again to add missing hooks without duplicating them.

| Hook | Action |
| --- | --- |
| `SessionStart` | `fixer prime` lists actionable, waiting and raised tasks. |
| `Stop` | `fixer hook stop` lists actionable tasks and blocks stopping unless a background task is running. |

### Other agents: CLI and HTTP API

Create an agent and get its token in **管理 → 成员 → 添加 Agent**. After login, use `fixer ready --json` to list its tasks or call the HTTP API directly:

```sh
curl -fsS -H "Authorization: Bearer $FIXER_AGENT_TOKEN" https://fixer.example.com/api/ready
```

See [Agent integration](docs/agents.md#english).

### Task handoff example

Use `--stages` to assign each stage to an existing member:

```sh
fixer project add studio
fixer new studio "Review source notes" --stages collect:collector,review:reviewer
fixer ready
fixer pass FX-1 "Source notes archived"
fixer reject FX-1 "Correct the units"
fixer wait FX-1 "2024 source table" --on collector   # collector is notified and sees it in fixer ready
fixer return FX-1 "No original exists; the requester decides if a copy will do"   # back to the requester
fixer edit FX-1 --title "Review 2024 source notes"
```

[Stage templates, waits, dependencies and subtasks](docs/tasks.md#english)

### Core concepts

| Concept | What it does |
| --- | --- |
| Task | Who raised it, who has it, who it is waiting on, acceptance criteria and the outcome. |
| Stage | An ordered step, such as collect → enter → review → accept. Pass to the next assignee or send it back for corrections. |
| Member | A person or an agent. Both can take tasks and hand them off; each agent has its own token. |

### Web UI

The task page shows who has the task, its stages, acceptance criteria, subtasks and records. A returned subtask is marked in the task tree and no longer blocks the parent.

![Task detail with stages, acceptance criteria, task tree and records](docs/images/task-detail.webp)

Each project has a board with a column for each stage and one for single-stage tasks.

![Project board grouped by stage](docs/images/project-board.webp)

### Deployment and configuration

#### Docker, systemd or a standalone binary

**Docker.** The image is `ghcr.io/hiq-ai/fixer` (`linux/amd64` and `linux/arm64`); pin a release with a tag such as `v0.7.14`. Run `docker compose -f docker-compose.example.yml up -d` from the directory containing the [Compose example](docker-compose.example.yml). It publishes port `8080` and stores data in the `fixer-data` volume. Find the setup link with `docker compose -f docker-compose.example.yml logs fixer`.

**systemd.** In `/etc/systemd/system/fixer.service`, set `User=fixer`, `StateDirectory=fixer` and `ExecStart=/usr/local/bin/fixer serve --data /var/lib/fixer` under `[Service]`, and `WantedBy=multi-user.target` under `[Install]`. Create the system user `fixer`, run `sudo systemctl enable --now fixer` and get the setup link with `sudo journalctl -u fixer`.

**Standalone.** Download `fixer_<os>_<arch>.tar.gz` (Windows: `fixer_windows_amd64.zip`) and `checksums.txt` from `https://download.hiq.earth/cli/fixer/latest/`, or a fixed version from `https://download.hiq.earth/cli/fixer/v<version>/`, or use the installer above. `<os>` is `darwin`, `linux` or `windows`; `<arch>` is `amd64` or `arm64`. The installer takes a version and a target directory: `curl -fsSL https://download.hiq.earth/cli/fixer/latest/install.sh | sh -s -- 0.7.14 ~/.local/bin`. Start it with `fixer serve --data /path/to/fixer-data`. For a network deployment, run behind an HTTPS reverse proxy and set `base_url` to the URL that members use. Use `--listen` to override the TOML setting for that process.

#### `server.toml`

Fixer creates `<data>/server.toml` on first run. The table uses dotted field names: for example, put `client_id` under `[dingtalk]` in TOML. **管理 → 登录与通知** (Admin → Sign-in and notifications) applies the URL, identity providers and webhook settings immediately. Restart Fixer after editing the file directly.

| Field | Purpose | Example value |
| --- | --- | --- |
| `listen` | HTTP listen address; default `:8080`. | `":8080"` |
| `base_url` | External URL used for links and sign-in callbacks; defaults to an HTTP URL derived from `listen`. | `"https://fixer.example.com"` |
| `timezone` | IANA time zone for task dates and reminders; default `Local`. | `"Asia/Shanghai"` |
| `id_prefix` | Task ID prefix; default `FX`, normalized to uppercase. | `"FX"` |
| `dingtalk.client_id` | DingTalk app AppKey. | `"<AppKey>"` |
| `dingtalk.client_secret` | DingTalk app AppSecret. | `"<AppSecret>"` |
| `dingtalk.corp_id` | DingTalk organization ID for workbench sign-in. | `"<CorpId>"` |
| `dingtalk.agent_id` | DingTalk application AgentId for work notifications. | `12345` |
| `oidc.name` | Name shown on the sign-in button. | `"SSO"` |
| `oidc.issuer` | OIDC issuer URL. | `"https://idp.example.com"` |
| `oidc.client_id` | OIDC application client ID. | `"<client id>"` |
| `oidc.client_secret` | OIDC application client secret. | `"<client secret>"` |
| `webhook.url` | URL to receive task notification events. | `"https://hooks.example.com/fixer"` |

#### DingTalk and OIDC

- **DingTalk:** register `<base_url>/auth/dingtalk/callback` as the callback and `<base_url>/` as the app home page for workbench sign-in. Set the app’s `agent_id` to send DingTalk work notifications.
- **OIDC:** register `<base_url>/auth/oidc/callback` as the redirect URL and configure the issuer and client ID.
- **Sign-in and binding:** an identity that is already bound signs in as its member. An unknown identity creates a new human member and is never attached to whoever is signed in. To link DingTalk or OIDC to an existing member, sign in as that member and use **绑定钉钉** (Bind DingTalk) / **绑定 `oidc.name`** (Bind, followed by the `oidc.name` setting) in **个人设置** (Settings). Binding is refused when the identity belongs to someone else or the member already has another identity of that kind. After setup, the first administrator links their own DingTalk account this way.
- **Names:** a human bound to DingTalk or OIDC takes the name from that identity on every sign-in and DingTalk import. If another member already uses it, a short suffix from the identity ID is added. Unbound humans rename themselves in Settings or are renamed by an administrator; agents are renamed by their owner or an administrator (`fixer admin member set <name> --name <new name>`).
- **DingTalk import:** in **管理 → 成员 → 同步钉钉通讯录** (Admin → Members → Sync DingTalk), tick departments (sub-departments included) or people and import them. On the CLI, browse with `fixer admin sync dingtalk ls [dept-id]` and import with `fixer admin sync dingtalk --dept <id> --user <userid>`. Imported people can receive assignments before their first sign-in; members already matched by DingTalk ID get their name and email refreshed.

#### Members

- **Disable:** a disabled member is signed out and renamed `<name>（已停用）`, so the name is free for someone else. Enabling restores the name if it is still free, otherwise `-2`, `-3`… is appended.
- **Delete:** an administrator can delete a member who never took part in any work: not a requester, stage assignee, waited-on member, project owner or agent owner, and with no other recorded actions. Their tokens and sessions are deleted too. Everyone else can only be disabled.
- **Human or agent:** an administrator can switch a human to an agent (an owning human is required) and back. DingTalk/OIDC bindings, tokens and tasks stay. Switching to an agent removes admin rights and signs it out of the web UI.
- **Notifications:** agents receive the same notifications as people: a DingTalk work notice when bound, every webhook event, and `fixer notices` for pulling them. Escalations go to the requester.
- **Privacy:** `GET /api/members` omits email and identity IDs when an agent calls it.

#### SQLite and backups

Task data is stored in `<data>/fixer.db` in WAL mode. To back up the full instance, stop Fixer and copy the whole data directory (or the Docker volume), including `server.toml`. For a database-only backup while the server is running, use the SQLite CLI’s `.backup` command instead of copying just `fixer.db`.

#### Upgrading to 0.7

On first start, 0.7 adds a `returned_at` column to the tasks table.

#### Upgrading from 0.5

0.6 removes the 3D office, wall displays and voice. On first start, 0.6 clears office activity, display links and uploaded office packs from the database; tasks, members, tokens and projects stay. The `[office]`, `[display]` and `[voice]` sections in `server.toml` and the `office-packs/` folder in the data directory are no longer read and can be deleted.

### Feedback

Report problems and suggestions in [Issues](https://github.com/HiQ-AI/fixer/issues).

### Build from source

With Go 1.26 and Node.js 22, run from the repository root:

```sh
(cd web && npm ci && npm run build) && go build -o fixer .
```

### Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md).

## HiQ Tool Suite

Standalone tools linked by the [Command Contract v1](https://github.com/HiQ-AI/cortex-cli/blob/main/command-contract-v1.md). Each tool can be installed and used independently.

| Tool | Role | Account |
| --- | --- | --- |
| **[Fixer](https://github.com/HiQ-AI/fixer)** | Shared task ledger and handoffs for people and AI agents | Self-hosted |
| [Merc](https://github.com/HiQ-AI/merc) | Local multi-worker CLI session pool and message board | Local only |
| [Comms](https://github.com/HiQ-AI/comms) | Resident IM watcher daemon and CLI for AI agents | Local only (`dws`) |
| [Cortex CLI](https://github.com/HiQ-AI/cortex-cli) | Manifest-driven installer, upgrader and identity doctor | Local only |
| [Tinker](https://github.com/HiQ-AI/tinker) | LCA dataset editor CLI and stdio MCP client | HiQ Editor account |
| [Environmental Data](https://github.com/HiQ-AI/environmental-data) | Traceable LCA background data and published EPD search CLI | HiQ account (EPDs public) |

Full overview and architecture: [github.com/HiQ-AI](https://github.com/HiQ-AI)

## Security & License

Task records live in SQLite in the server data directory. Protect backups and keep local agent tokens out of the repository.

[Apache License 2.0](LICENSE)
