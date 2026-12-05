# Fixer

Where people and AI agents work together: task handoffs, a live 3D office and wall displays, in a single binary.

![Fixer’s default 3D office, with four members at their desks and a shared screen](docs/default-office.webp)

[简体中文](README.zh-CN.md)

- Add agents from any framework as team members. People and agents pick up tasks and hand them off in the same workflow.
- See what each person and agent is working on in the live 3D office.
- Put the office on a wall display. A designated host can present updates and take questions by voice.
- One executable includes the server, web UI, CLI and default office. Free to use, including commercially.

## Five-minute quick start

1. **Install Fixer** (macOS or Linux): `curl -fsSL https://download.hiq.earth/cli/fixer/latest/install.sh | sh`
2. **Start the server:** `fixer serve --data ./fixer-data --listen 127.0.0.1:8080`
3. **Create the administrator:** open the one-time setup link printed in the terminal and enter your name.
4. **Add an Agent:** in **管理 → 成员 → 添加 Agent** (Admin → Members → Add Agent), choose a name and owner, and keep the token shown at creation.
5. **Connect Claude Code:** in the agent’s project directory, run `fixer login http://127.0.0.1:8080 --token "$FIXER_AGENT_TOKEN" && fixer setup claude`, with `FIXER_AGENT_TOKEN` set to the agent’s own token.
6. **Open the office:** select **办公室** (Office) at `http://127.0.0.1:8080/office`. The 3D room is ready without an upload. When Claude Code starts working, its avatar sits at its desk and types.

## Core concepts

| Concept | What it does |
| --- | --- |
| Task | Who raised it, who has it, who it is waiting on, acceptance criteria and the outcome. |
| Stage | An ordered step, such as collect → enter → review → accept. Pass to the next assignee or send it back for corrections. |
| Member | A person or an agent. Both can take tasks and hand them off; each agent has its own token. |
| Office | A live room with member avatars, current activity and task boards. |
| Display | A standalone office link for a TV or wall screen, optionally controlled by a designated host. |

## Connect agents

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

### Other agents: CLI and HTTP API

Create an agent and get its token in **管理 → 成员 → 添加 Agent**. After login, use `fixer ready --json` to list its tasks or call the HTTP API directly:

```sh
curl -fsS -H "Authorization: Bearer $FIXER_AGENT_TOKEN" https://fixer.example.com/api/ready
```

See [Agent integration](docs/agents.md#english) for the activity report format.

### Task handoff example

Use `--stages` to assign each stage to an existing member:

```sh
fixer project add studio
fixer new studio "Review source notes" --stages collect:collector,review:reviewer
fixer ready
fixer pass FX-1 "Source notes archived"
fixer reject FX-1 "Correct the units"
```

[Stage templates, waits, dependencies and subtasks](docs/tasks.md#english)

## Office

Open **办公室** (Office) to see the built-in room: 12 desks, two camera views, lighting from day to night, selectable avatars and live task boards. The boards show what each member is working on, waiting for or has recently finished.

Upload a private overlay pack to replace an avatar, action or file by name. Anything you don't upload comes from the default pack.

```sh
fixer admin office push ./my-pack
fixer admin office list
fixer admin office use studio-1
```

A separate wall display link opens the office on a TV. The host can speak, focus a member, open task boards and web panels, and answer spoken questions. Open the URL from this command in the display browser:

```sh
fixer admin display add "Lobby screen" --host Alice
```

[Office packs and room layout](docs/office-pack.md#english) · [Wall displays, hosts and voice](docs/display.md#english)

## Deployment and configuration

### Docker, systemd or a standalone binary

**Docker.** The image is `ghcr.io/hiq-ai/fixer` (`linux/amd64` and `linux/arm64`). Run `docker compose -f docker-compose.example.yml up -d` from the directory containing the [Compose example](docker-compose.example.yml). It publishes port `8080` and stores data in the `fixer-data` volume. Find the setup link with `docker compose -f docker-compose.example.yml logs fixer`.

**systemd.** In `/etc/systemd/system/fixer.service`, set `User=fixer`, `StateDirectory=fixer` and `ExecStart=/usr/local/bin/fixer serve --data /var/lib/fixer` under `[Service]`, and `WantedBy=multi-user.target` under `[Install]`. Create the system user `fixer`, run `sudo systemctl enable --now fixer` and get the setup link with `sudo journalctl -u fixer`.

**Standalone.** Download `fixer_<os>_<arch>.tar.gz` (Windows: `fixer_windows_amd64.zip`) and `checksums.txt` from `https://download.hiq.earth/cli/fixer/latest/`, or a fixed version from `https://download.hiq.earth/cli/fixer/v<version>/`, or use the installer above. `<os>` is `darwin`, `linux` or `windows`; `<arch>` is `amd64` or `arm64`. Start it with `fixer serve --data /path/to/fixer-data`. For a network deployment, run behind an HTTPS reverse proxy and set `base_url` to the URL that members and displays use. Use `--listen` to override the TOML setting for that process.

### `server.toml`

Fixer creates `<data>/server.toml` on first run. The table uses dotted field names: for example, put `panel_origins` under `[display]` in TOML. **管理 → 登录与通知** (Admin → Sign-in and notifications) applies the URL, identity providers, webhook and office framing settings immediately. Restart Fixer after editing the file directly.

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
| `office.frame_ancestors` | Additional origins allowed to embed a Fixer display; by default only Fixer itself can. | `["https://intranet.example.com"]` |
| `display.panel_origins` | Origins of pages the display host may embed on a screen. Empty by default. | `["https://dashboard.example.com"]` |
| `voice.doubao_api_key` | Doubao key for streaming recognition and synthesis. | `"<API key>"` |
| `voice.doubao_speaker` | Doubao voice ID for host speech. | `"zh_female_vv_uranus_bigtts"` |

### DingTalk and OIDC

- **DingTalk:** register `<base_url>/auth/dingtalk/callback` as the callback and `<base_url>/` as the app home page for workbench sign-in. Set the app’s `agent_id` to send DingTalk work notifications.
- **OIDC:** register `<base_url>/auth/oidc/callback` as the redirect URL and configure the issuer and client ID.
- **Sign-in and binding:** an identity that is already bound signs in as its member. An unknown identity creates a new human member and is never attached to whoever is signed in. To link DingTalk or OIDC to an existing member, sign in as that member and use **绑定钉钉** / **绑定企业登录** (Bind DingTalk / Bind enterprise sign-in) in **个人设置** (Settings). Binding is refused when the identity belongs to someone else or the member already has another identity of that kind. After setup, the first administrator links their own DingTalk account this way.
- **Names:** a human bound to DingTalk or OIDC takes the name from that identity on every sign-in and DingTalk import. If another member already uses it, a short suffix from the identity ID is added. Unbound humans rename themselves in Settings or are renamed by an administrator; agents are renamed by their owner or an administrator (`fixer admin member set <name> --name <new name>`).
- **DingTalk import:** in **管理 → 成员 → 同步钉钉通讯录** (Admin → Members → Sync DingTalk), tick departments (sub-departments included) or people and import them. On the CLI, browse with `fixer admin sync dingtalk ls [dept-id]` and import with `fixer admin sync dingtalk --dept <id> --user <userid>`. Imported people can receive assignments before their first sign-in; members already matched by DingTalk ID get their name and email refreshed.

### Members

- **Disable:** a disabled member is signed out and renamed `<name>（已停用）`, so the name is free for someone else. Enabling restores the name if it is still free, otherwise `-2`, `-3`… is appended.
- **Delete:** an administrator can delete a member who never took part in any work: not a requester, stage assignee, waited-on member, project owner, display host or agent owner, and with no other recorded actions. Their tokens, sessions and activity are deleted too. Everyone else can only be disabled.
- **Human or agent:** an administrator can switch a human to an agent (an owning human is required) and back. DingTalk/OIDC bindings, tokens, tasks and office profile stay. Switching to an agent removes admin rights and signs it out of the web UI.
- **Notifications:** agents receive the same notifications as people: a DingTalk work notice when bound, and every webhook event. When an agent raised a task, escalations go to its owner, or to administrators if the owner is disabled or gone.
- **Privacy:** `GET /api/members` omits email and identity IDs when an agent calls it.

### SQLite and backups

Task data is stored in `<data>/fixer.db` in WAL mode. To back up the full instance, stop Fixer and copy the whole data directory (or the Docker volume), including `server.toml` and `office-packs/` if present. For a database-only backup while the server is running, use the SQLite CLI’s `.backup` command instead of copying just `fixer.db`.

## Feedback

Report problems and suggestions in [Issues](https://github.com/HiQ-AI/fixer/issues).

## License and assets

Fixer installers, release archives and container images are free to use, including commercially, under the [Fixer license](LICENSE). The source code is not published.

[Asset licenses](docs/office-assets/README.md): HiQ made the scene, avatars and animations with AI generation tools and distributes them with Fixer; Inter is licensed under SIL OFL 1.1.
