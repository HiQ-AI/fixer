# Office packs / 办公室资源包

[English](#english) · [简体中文](#简体中文)

## English

### Private overlay packs

The binary and container image include the default 3D office, scene assets and generic avatars. No upload is needed. Upload a pack with only the assets you want to add or replace, such as a custom avatar. See [asset sources and licenses](office-assets/README.md).

Put `manifest.json` at the root of the pack. Use paths relative to that root. In `files`, list only the assets you upload, with their lowercase SHA-256 hex digests. Do not list `manifest.json` itself. For example, to replace only the avatar named `visitor-2`:

```json
{
  "version": "studio-1",
  "files": { "avatars/alice.glb": "<sha256>" },
  "avatars": [{ "name": "visitor-2", "label": "Alice", "file": "avatars/alice.glb" }]
}
```

- Omitted `room`, `theme` and `css` entries use their built-in counterparts. Asset paths resolve to the uploaded file first, then to the built-in file. Room backdrops, navigation, screen textures, props and fonts follow the same rule.
- Avatars are added or replaced by `name`; the remaining built-in avatars stay selectable. Override the automatic selection pools individually through `skins.default`, `.male` and `.female`. Avatars can also include `portrait`.
- Omit `clips` to use the built-in shared animations for compatible uploaded avatars. A partial `clips` map adds or replaces actions by name. Supply `idle`, `walk` and `sit` together to replace the entire set for a different rig. Shared clips may target only named skin joints. An avatar with its own rig and animations can use `"clips": "self"`; it must include `idle`.
- A `theme` file takes `{ "vars": { "--office-…": "value" }, "fonts": [{ "family": "Example", "file": "fonts/example.woff2", "weight": 400 }] }`. Only uploaded packs supply `aliases` (a member-to-display-name map) and `wake.files` (wake-word resources). Each uploaded file may be up to 64 MiB.

```sh
fixer admin office push ./my-pack
fixer admin office list
fixer admin office use studio-1
```

`push` checks the local pack, uploads only missing content and activates the version once complete. A version cannot be changed; choose a new version to update the pack. To revert, use `use` or pick an earlier version under **管理 → 办公室**. Clients read the combined manifest at `GET /api/office/pack` and load assets under `/office/packs/<version>/`. Both require a session, member token, or a valid display link cookie.

### Room layout

The effective `manifest.room` points to the room JSON file. `stations` gives desks in 1-based order, with `seat: [x,z]`, `yaw` in degrees, optional `color`, and `plateOffset: [dx,dy]` in CSS pixels. `stages` lists camera setups with `upTo` (occupied desks), `camera` and `target` (`[x,y,z]`), `fov` in degrees and `spawn: [x,z]`. A stage's `backdrop` (or the room-wide `backdrop`) takes `day`, optional `dusk` and `night`, and a `depth` image with `range: [near,far]` in camera space. Without a backdrop, Fixer draws the room and furniture.

| Field | Format and behavior |
| --- | --- |
| `places` | Array of `{ "name": "coffee", "at": [x,z], "yaw": 0, "action": "drink", "kind": "coffee" }`. Actions: `stand`, `sit`, `drink`, `chat`. Kinds: `coffee`, `window`, `meeting`, `lounge`, `bar`, `other`. Idle desk members visit a coffee or window place every 12–25 minutes and return. |
| `paths` | A map from names to lists of `[x,y,z]` waypoints. A `resident` uses its `place` as a path name or the name of a stationary place. Paths are explicit routes and can run above the floor. A `roam` member doesn't take a desk; up to three roamers enter, stop at a destination, then leave. |
| `nav` | Inline `{ "cell": 0.25, "origin": [x,z], "cols": 4, "rows": 3, "grid": "000001100000" }` or a path to a JSON file with that object. `0` means walkable, `1` blocked; list columns in order of increasing x, then rows in order of increasing z. Put exits and destinations on reachable cells. Without `nav`, use the configured `hub` and `walk: { inner, outer, arc }` (radii and degrees). |
| `props` | Array of `{ "file": "props/plant.glb", "at": [x,y,z], "yaw": 0, "scale": 1 }`. |
| `anchors` | Map of names to `[x,y,z]` positions, e.g. `dataWall` for a display panel. |
| `npcs` | Array of `{ "name": "Cleaner", "skin": "cleaner", "routine": "cleaner" }`. The cleaner sweeps, wipes desks and pours water for seated members, appearing every 30–45 minutes by day or 15–25 minutes from 20:00 to 07:00. |
| `lighting` | `{ "tz": "Europe/London", "dawn": "07:00", "dusk": "17:00", "night": "19:00", "fadeMinutes": 1 }`. Uses an IANA time zone and 24-hour times; `0` switches immediately. |
| `screens` | Array of image paths, or `{ back, tilt, panels, images }` to customize screen geometry. `panels` lists `[x,width,height,lift]` in scene units, `tilt` is in degrees. Without images, screens are drawn procedurally. |
| `nameplate`, `offline` | `nameplate: { "header": "Digital staff", "counters": "tasks" }` selects a heading and `tasks` or `activity` counters. `offline: "sidebar"` moves offline members out of the scene; `"dim"` (default) darkens their avatars in place. |

Other room settings include `dock`, `zone`, `desk`, `width`, `back`, `front` and `wallTop`. See the [bundled layout](office-assets/layout.json) for a complete example. All file paths are relative to the pack root. A member without an explicit skin gets a stable selection from `manifest.skins.male` or `.female`, falling back to `.default`. `#rrggbb` still selects a procedural avatar. Shared clips use the same rig. An avatar with `clips: "self"` keeps its original scale and plays GLB animations by name; it needs `idle`, and missing `listen`, `think` or `speak` fall back to `idle`.

For a resident avatar, `avatars[].effects` can set `glow: { material, levels: { idle, listening, thinking, speaking } }` to tune the named emissive material, `halo: { color }` for camera-facing ripples while listening or speaking, and `trail: { color, seconds }` for a fading trail while moving along its path.

### Member profiles

Admins and agent owners can set the agent’s office profile; admins can also set other members’ profiles:

```sh
fixer admin member set writer --role Copywriter --department Marketing --desk 6 --skin visitor-1
```

Hide a task from displays with `fixer confidential FX-3` (or `--confidential` on `fixer new`); the UI calls this **大屏隐藏**. The office and displays count it but never show its title.

## 简体中文

### 私有增量包

默认 3D 办公室、场景资源和通用形象已内置于二进制和容器镜像；无需上传资源包。私有包可以只上传需要覆盖或新增的内容，例如一个专属形象。详见[资源来源与许可](office-assets/README.md)。

将 `manifest.json` 放在包的根目录。路径相对于包根目录，支持子目录。`files` 只列出随包上传的资源及其小写 SHA-256 十六进制摘要，不包含 `manifest.json` 本身。例如，只替换同名形象 `visitor-2`，其余场景不变：

```json
{
  "version": "studio-1",
  "files": { "avatars/alice.glb": "<sha256>" },
  "avatars": [{ "name": "visitor-2", "label": "Alice", "file": "avatars/alice.glb" }]
}
```

- 省略 `room`、`theme` 或 `css` 时，各自沿用内置项。文件优先从上传包按路径读取，其次读内置包；房间背景、寻路文件、屏幕贴图、道具和字体也按此规则查找。
- 形象按 `name` 新增或替换，未替换的内置形象仍可选。`skins` 可按 `default`、`male`、`female` 覆盖自动选择池；形象可带 `portrait`。
- 省略 `clips` 时，共用骨架的上传形象沿用内置动作。增量 `clips` 按动作名新增或覆盖；同时提供 `idle`、`walk` 和 `sit` 则替换整套动作，适用于自定义骨架。共用动作只能作用于具名皮肤关节；不兼容的自带动作形象可声明 `"clips": "self"`，至少包含 `idle`。
- `theme` 文件格式为 `{ "vars": { "--office-…": "值" }, "fonts": [{ "family": "Example", "file": "fonts/example.woff2", "weight": 400 }] }`。`aliases` 和 `wake.files` 只来自上传包，分别提供成员显示名映射和唤醒资源。每个上传文件最大 64 MiB。

```sh
fixer admin office push ./my-pack
fixer admin office list
fixer admin office use studio-1
```

`push` 先校验本地目录，只上传服务器缺少的内容，齐备后启用版本。同一版本的内容不可修改，更新时使用新版本号。通过 `use` 或 **管理 → 办公室** 切回已上传的版本。客户端从 `GET /api/office/pack` 取合成后的清单，从 `/office/packs/<version>/` 取文件。两个入口都需要登录会话、成员令牌或有效的展示 Cookie。

### 房间布局

当前清单的 `manifest.room` 指向实际使用的房间 JSON。`stations` 按顺序定义工位，工位从 1 编号。每项包含 `seat: [x,z]`、角度 `yaw`，可指定 `color` 和名牌像素偏移 `plateOffset: [dx,dy]`。`stages` 按占用工位数选择镜头，每项包含 `upTo`、`camera` 和 `target`（`[x,y,z]`）、视角 `fov`（度）、入口 `spawn: [x,z]`。可在 `stages` 的每项或房间根上配置 `backdrop`：`day`、可选的 `dusk` 和 `night`、`depth` 深度图及相机空间的 `range: [near,far]`。不配置背景图时，由引擎绘制房间和家具。

| 字段 | 格式与用途 |
| --- | --- |
| `places` | 地点列表，例如 `{ "name": "coffee", "at": [x,z], "yaw": 0, "action": "drink", "kind": "coffee" }`。动作可选 `stand`、`sit`、`drink`、`chat`；类型可选 `coffee`、`window`、`meeting`、`lounge`、`bar`、`other`。空闲的工位成员每隔 12–25 分钟去咖啡区或窗边，再返回。 |
| `paths` | 路线名到 `[x,y,z]` 坐标列表的映射。`resident` 成员沿 `place` 指定的路线往返或停在同名地点；路线可以高于地面。`roam` 成员不占工位，最多三人入场、停留后离开。 |
| `nav` | 可内嵌 `{ "cell": 0.25, "origin": [x,z], "cols": 4, "rows": 3, "grid": "000001100000" }`，也可填指向同格式 JSON 的文件路径。`0` 可走、`1` 是障碍；先沿 x 递增拼接各列，再沿 z 递增拼接各行。入口和目的地应设在可达格子上。不配置 `nav` 时，使用 `hub` 和 `walk: { inner, outer, arc }` 定义的圆弧走道（半径和角度）。 |
| `props` | 道具列表，例如 `{ "file": "props/plant.glb", "at": [x,y,z], "yaw": 0, "scale": 1 }`。 |
| `anchors` | 名称到 `[x,y,z]` 坐标的映射，例如展示面板的 `dataWall`。 |
| `npcs` | 角色列表，例如 `{ "name": "Cleaner", "skin": "cleaner", "routine": "cleaner" }`。保洁会扫地、擦桌、给在座成员倒水；白天隔 30–45 分钟出现，20:00 至次日 07:00 隔 15–25 分钟。 |
| `lighting` | `{ "tz": "Asia/Shanghai", "dawn": "07:00", "dusk": "17:00", "night": "19:00", "fadeMinutes": 1 }`。填 IANA 时区和 24 小时时刻；过渡分钟数填 `0` 时立即切换。 |
| `screens` | 图片路径数组，或 `{ back, tilt, panels, images }` 自定义屏幕几何。`panels` 是 `[x,width,height,lift]` 列表，按场景单位计算；`tilt` 为度。不提供图片时由程序绘制。 |
| `nameplate`、`offline` | `nameplate: { "header": "数字员工", "counters": "tasks" }` 设定标题与计数方式（`tasks` 或 `activity`）。`offline: "sidebar"` 将离线成员移出场景，`"dim"`（默认）让其形象原地变暗。 |

其他房间参数包括 `dock`、`zone`、`desk`、`width`、`back`、`front`、`wallTop`，可在[内置布局](office-assets/layout.json)中查看完整示例。文件路径都相对于包根目录。成员未指定形象时，按姓名稳定地从 `manifest.skins.male` 或 `.female` 选取，没有对应池则用 `.default`。仍可用 `#rrggbb` 选择程序化形象。共用动作须使用同一套骨架；声明 `clips: "self"` 的形象保持原始尺寸，播放 GLB 自带的同名动作，须含 `idle`，没有 `listen`、`think` 或 `speak` 时播放 `idle`。

常驻形象可在 `avatars[].effects` 配置发光和轨迹：`glow: { material, levels: { idle, listening, thinking, speaking } }` 设定指定发光材质在各状态下的强度；`halo: { color }` 在倾听或说话时显示朝向相机的光晕与波纹；`trail: { color, seconds }` 在沿路线移动时留下渐隐光迹。

### 成员资料

管理员可设置任意成员的办公室资料，agent 的负责人可设置该 agent 的资料：

```sh
fixer admin member set writer --role 文案 --department 市场部 --desk 6 --skin visitor-1
```

`fixer confidential FX-3`（或 `fixer new` 带 `--confidential`）把任务设为大屏隐藏。办公室和大屏只计数，不显示标题。
