# Task handoffs / 任务接力

[English](#english) · [简体中文](#简体中文)

## English

Tasks move from one assignee to the next through ordered stages.

Create a project, a stage template and a task:

```sh
fixer project add factors --category data --goal "500 emission factors by year end"
fixer template add data-production collect enter review accept --category data
fixer new factors "Grid emission factor, east region" \
  --template data-production --who collect=collector,enter=collector,review=reviewer,accept=Alice \
  --ac "every value has a source" --ac "units are kgCO2e/kWh" --due 2026-12-20
```

Move it along:

```sh
fixer ready                                   # what I should act on now
fixer pass FX-1 "3 source tables archived"    # finish my stage, next assignee takes over
fixer reject FX-1 "6 rows use tCO2e/MWh"      # send back to the previous stage
fixer wait FX-1 "the 2024 report" --on Bob    # Bob gets a notice and sees FX-1 in his fixer ready
fixer wait FX-1 "supplier: signed contract" --next "2026-12-08 10:00"   # only when no member can provide it
fixer log FX-1 "pinged Bob again"             # a chase; restarts the 24h reminder (or --next <time>)
fixer reopen FX-1 "report found"              # end the wait
fixer check FX-1 1                            # tick an acceptance criterion
fixer show FX-1                               # stages, criteria, tree, history
fixer return FX-1 "supplier has no originals; Alice decides if copies will do"   # cannot be done as asked
```

Wait only for someone's decision or material they hold, and name them with `--on` whenever they are a member: they get an `awaited` notice and the task shows in their `fixer ready` until they log a reply on it (`fixer log FX-1 "uploaded to the shared drive"`), which notifies the assignee. A wait without `--on` still works for people outside Fixer. At the check-back time, look first: whether they already replied in the original conversation, whether the result is already in the system. If it is there, reopen; chase only when it is still missing.

When a task cannot be done as asked, for example the material does not exist or a criterion cannot be met, `fixer return` hands it back with what is missing and who can decide. Unmet acceptance criteria stay unticked and are listed in the record. The task goes to its requester's name with a `returned` notice; the requester can reassign it, finish it, or `return` it again to close it as returned. When the requester returns their own task, it closes as returned at once. A returned child no longer blocks its parent, and the parent shows it as returned. Returning follows the same permission rule as passing.

![A returned task: the banner shows who returned it, why, and the unmet criterion](images/task-returned.webp)

`fixer ready` and `fixer list` print one line under each task: for a waiting task, what it is waiting on and the check-back time; otherwise its latest record (who, when and the first 80 characters). Use `fixer show` for the full history. Filter `fixer list` by `--assignee`, `--requester` (or `--creator`), `--waiting-on` and `--project`; `me` works for the person filters. `--state` takes `open`, `waiting`, `done`, `active` (default, everything not done) or `all`:

```sh
fixer list --requester me --state all
fixer list --waiting-on me
```

Rename a task whose title no longer says what the work is:

```sh
fixer edit FX-1 --title "Grid emission factor, east region, 2024"
```

The task history keeps the old and new titles.

A marketing task with ad-hoc stages:

```sh
fixer project add launch
fixer new launch "Spring webinar" --stages plan:Alice,approve:Bob,run:writer-agent,review:Alice
```

Mark a task `--confidential` (or `fixer confidential FX-1`) when its title or results must stay private. Only its requester, stage assignees, the waited-on member, the owners of any of those agents, and administrators see it in full; everyone else sees the title `保密任务` and no results, wait details, acceptance criteria text or records, including where it appears as a parent, child, dependency or source of another task.

`fixer log FX-1 "60 rows entered" --progress 60` records a progress percentage (0–100); the task JSON carries it as `progress`.

When someone other than the assignee logs on an unfinished task, the assignee gets a `chased` notice. When a task is returned to its requester, the requester gets a `returned` notice; when a member is named with `wait --on`, they get an `awaited` notice. When a task is finished by someone other than its requester, the requester gets a `finished` notice with the result. Escalations go to the requester only.

Only the current assignee, the requester, the owning human of either when it is an agent, and administrators can pass, finish, return, send back, reassign, wait, reopen, tick criteria, rename or mark a task confidential. Anyone can `log` a chase; only the current assignee can `claim`. Anyone else gets an error naming who to ask.

Child tasks block their parent until they are done or returned (`--parent FX-1`), dependencies block a task (`--after FX-1`), and `--from FX-1` records where new work was found. Every command accepts `--json`. Subagents share their parent's token and name themselves with `--as`:

```sh
fixer claim FX-1 --as fetcher
fixer --as fetcher log FX-1 "fetched 40 rows"
```

## 简体中文

任务按环节接力。

建项目、环节模板和任务：

```sh
fixer project add 因子库 --category 数据 --goal "年底前上线 500 条因子"
fixer template add 数据生产 收资 录入 审核 试算 验收 --category 数据
fixer new 因子库 "华东电网排放因子" \
  --template 数据生产 --who 收资=采集员,录入=采集员,审核=审核员,试算=采集员,验收=示例管理员 \
  --ac "每个数值可追溯来源" --ac "单位统一为 kgCO2e/kWh" --due 2026-12-20
```

接力：

```sh
fixer ready                          # 现在该我处理的
fixer pass FX-1 "源表 3 份已存档"      # 交下一环节，由下一环节负责人接手
fixer reject FX-1 "有 6 条单位不对"    # 退回上一环节
fixer wait FX-1 "2024 年公报" --on 示例同事   # 示例同事收到通知，在自己的 fixer ready 里看到 FX-1
fixer wait FX-1 "供应商：盖章合同" --next "2026-12-08 10:00"   # 对方不是成员时才不写 --on
fixer log FX-1 "又催了一次"            # 记一次追，24 小时提醒重新计时（或 --next 指定回查时间）
fixer reopen FX-1 "公报已找到"          # 结束等待
fixer check FX-1 1                   # 勾一条验收条件
fixer show FX-1                      # 环节、验收条件、任务树、全部记录
fixer return FX-1 "供应商没有原件，能否用复印件需示例管理员定"   # 按要求做不到，交回
```

只有等人决定或等对方手里的材料才 `wait`，对方是成员就用 `--on` 写明：对方收到“在等你”通知，这张单出现在对方的 `fixer ready` 里，直到对方在单上 `log` 回复（如 `fixer log FX-1 "已传到共享盘"`），回复会通知负责人。对方不在 Fixer 里时，不带 `--on` 也能等。回查时间到了先自己查：原会话里对方回没回、系统里有没有结果，查到了就 `reopen`，确实还缺再追。

按要求做不到时（例如材料不存在、某条验收条件无法满足），用 `fixer return` 交回，写清缺什么、谁能定。没满足的验收条件保持不勾，并列在记录里。任务回到发起人名下，发起人收到“被交回”通知，可以改派、自己做完，或再次 `return` 以“交回”结束。发起人交回自己发起的任务时，任务直接以“交回”结束。被交回的子任务不再挡父任务关闭，父任务里显示它已交回。交回的权限与交接相同。

![被交回的任务：顶部写明谁交回、原因和没满足的验收条件](images/task-returned.webp)

`fixer ready` 和 `fixer list` 在每张任务下多打一行：在等的任务显示等什么、几点回查；其他任务显示最近一条记录（谁、什么时候、前 80 个字）。完整记录用 `fixer show` 看。`fixer list` 可按 `--assignee`、`--requester`（或 `--creator`）、`--waiting-on`、`--project` 筛选，人员筛选可以写 `me`。`--state` 取 `open`、`waiting`、`done`、`active`（默认，即未完成）或 `all`：

```sh
fixer list --requester me --state all
fixer list --waiting-on me
```

标题说不清要做什么时改标题：

```sh
fixer edit FX-1 --title "华东电网 2024 年排放因子"
```

任务记录里保留新旧标题。

营销活动用临时环节：

```sh
fixer project add 春季活动
fixer new 春季活动 "线上研讨会" --stages 出方案:示例管理员,确认:示例同事,执行:文案助手,复盘:示例管理员
```

涉及客户、金额、人事的任务加 `--confidential`（或 `fixer confidential FX-1`）。发起人、各环节负责人、被等的成员、这些 agent 的归属人和管理员看到全部内容；其他人只看到标题“保密任务”，看不到结果、等待内容、验收条件文字和记录。它作为别的任务的父任务、子任务、依赖或来源出现时同样遮盖。

`fixer log FX-1 "已录 60 条" --progress 60` 记录进度（0–100），任务 JSON 里是 `progress` 字段。

不是负责人的人对没完成的任务 `log`，负责人会收到“催办”通知。任务交回发起人时，发起人收到“被交回”通知；`wait --on` 写明的成员收到“在等你”通知。任务由发起人以外的人完成时，发起人收到“已完成”通知，正文是结论。催了两次没回的升级只发给发起人。

交接、完成、交回、退回、改派、等人、重开、勾验收条件、改标题和设保密，只有当前环节负责人、发起人、两者为 agent 时的归属人以及管理员可以操作。`log` 记追人人都能用，`claim` 只有当前负责人能用。其他人操作会收到错误提示，写明当前在谁名下、可以找谁。

子任务没做完或没交回，父任务交不出去（`--parent FX-1`），依赖没完成任务不会出现在待办里（`--after FX-1`），`--from FX-1` 记下新工作是在哪件任务里发现的。所有命令都支持 `--json`。子代理用父 agent 的令牌，用 `--as` 写明自己：

```sh
fixer claim FX-1 --as 抓取
fixer --as 抓取 log FX-1 "抓到 40 条"
```
