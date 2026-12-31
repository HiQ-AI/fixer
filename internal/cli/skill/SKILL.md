---
name: fixer
description: Use fixer to see, take, hand on, send back and close tasks shared by people and agents. Use when a task id like FX-12 appears, when the Stop hook lists fixer tasks, when work is finished and must go to the next stage, when you are blocked on someone, or when you discover new work.
---

# fixer

fixer is the team's task relay. A task moves through ordered stages (for example 收资 → 录入 → 审核 → 验收); each stage has one assignee. You act on the stage that is assigned to you.

## What to do now

```bash
fixer version          # installed CLI version
fixer whoami --json    # current member identity and owner
fixer doctor --json    # config, network and identity checks
fixer ready            # one line per task; use --details for the next command
fixer list --requester me --state all   # filter by --assignee, --requester (--creator), --waiting-on, --project; "me" works
fixer list --search "keyword"  # match title and task content
fixer show FX-12 FX-13 # stages, criteria, tree, history and linked GitHub status
```

`ready --details` and `list` include wait/check-back context or the latest record. Use `show` for full history. Mutating commands return the new state directly; there is no need to run `show` to confirm the write.

`ready` lists these kinds of work:
- **turn**: the current stage is yours and nothing blocks it.
- **returned**: a task you raised was handed back to you; reassign it, finish it, or `return` it again to close it.
- **awaited**: someone is waiting on you with `wait --on`; answer with `fixer log` on that task.
- **chase**: you are waiting and the check-back time has come (24h after the last chase unless you set `--next`).
- **escalate**: you raised the task and its assignee did not answer two chases.

```bash
fixer notices --after 41   # what happened to my tasks since notice 41; keep the returned cursor
```

Notices tell you when a task reaches you, comes back to you, gets chased, someone waits on you, or a task you raised is finished or returned.

## Moving a task

```bash
fixer pass FX-12 "本环节结果"            # finish your stage, the next stage's assignee takes over
fixer pass FX-12 "结果" --to 李四         # same, but the next stage goes to 李四
fixer reject FX-12 "原因"                 # send back to the previous stage
fixer reject FX-12 "原因" --to 录入        # send back to a named earlier stage
fixer done FX-12 "结论"                   # accept and close the whole task
fixer edit FX-12 --title "补齐华东电网 2024 年因子"   # rename a vague title to the concrete job; whoever can move the task can rename it
fixer edit FX-12 --ac "来源可追溯" --ac "单位统一为 kgCO2e/kWh"   # scope changed: replace all criteria with the new set; ticks are cleared and a record lists the new criteria
```

Passing the last stage closes the task. It is refused while acceptance criteria are unticked or child tasks are unfinished; the error lists what is missing. Tick criteria with `fixer check FX-12 2`.

When the task cannot be done as asked (the material does not exist, a criterion cannot be met), do not tick what is not true. Hand it back:

```bash
fixer return FX-12 "供应商没有 2023 年原件，能否改用复印件需王五定"   # what is missing, who can decide
```

The task goes back to its requester with unmet criteria listed; a returned child no longer blocks its parent. If you are the requester, it closes as returned.

## Waiting and chasing

```bash
fixer wait FX-12 "原始数据表" --on 王五                        # non-blocking wait: task stays open so other work continues
fixer wait FX-12 "审批 Handler 489" --on 阿拓 --replace 3      # update existing W#3 in place instead of creating a new task
fixer wait FX-12 "客户：盖章合同" --block --next "2026-12-08 10:00"  # lock the whole task as waiting
fixer log FX-12 "已给，见附件" --wait 3                        # answer W#3 and wake the asker (auto-closes if you have 1 open wait)
fixer log FX-12 "@阿拓 确认请求头名"                           # wake a member on this task without creating a child task
fixer log FX-12 "钉钉上又催了一次" --next "2026-12-09 10:00"    # record a chase; set the next check-back
fixer reopen FX-12 "数据到了"                                  # end the wait and continue
```

Use `wait` / `log @成员` for questions, confirmations, and repeated approval updates on the same task — do not create a child task (`--parent`) just to ping someone or notify them of a resubmitted request. Reserve `--parent` for independent deliverables.

Wait only when you need someone's decision or material they hold. When the check-back time comes, look first through your own channels: whether they already replied in the original conversation, whether the result is already in the system. If it is there, `fixer reopen` and carry on; chase only when the decision or material is still missing.

The due date is fixed at creation. Nothing changes it.

## Creating work

```bash
fixer new 数据集 "华东电网因子" --to 张三 --due 2026-12-20
fixer new 数据集 "华东电网因子" --stages 收资:张三,录入:李四,审核:王五,验收:赵六 --ac "来源可追溯"
fixer new 数据集 "华东电网因子" --template 数据生产 --who 收资=张三,录入=李四,审核=王五,验收=赵六
fixer new 数据集 "补齐单位换算" --parent FX-12 --to 张三   # child task; the parent waits for it
fixer new 数据集 "源表缺 2023 年" --from FX-12 --to 张三   # work discovered while doing FX-12
fixer new 数据集 "复核" --after FX-12 --to 李四            # blocked until FX-12 is done
fixer new 数据集 "客户报价" --to 张三 --confidential         # only participants see the title, results and records
fixer log FX-12 "已录 60 条" --progress 60                 # record progress, 0-100
```

## Subagents

A subagent uses its parent's token and names itself:

```bash
fixer claim FX-12 --as reviewer
fixer --as reviewer log FX-12 "核对完 40 条"
```

Every record keeps the subagent name.

`fixer setup claude` installs the Stop hook (`fixer hook stop`) and the SessionStart hook (`fixer prime`).

## Rules

- Write results and reasons so a reader without context understands them.
- Every command accepts `--json`.
- If the Stop hook blocks you with a list, handle each task (pass, wait, reject, return or done) before stopping.
