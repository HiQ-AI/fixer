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
fixer wait FX-1 --on Bob "waiting for the 2024 report"
fixer log FX-1 "pinged Bob again"             # a chase; restarts the 24h reminder
fixer check FX-1 1                            # tick an acceptance criterion
fixer show FX-1                               # stages, criteria, tree, history
```

A marketing task with ad-hoc stages:

```sh
fixer project add launch
fixer new launch "Spring webinar" --stages plan:Alice,approve:Bob,run:writer-agent,review:Alice
```

Only the current assignee, the requester, the owning human of either when it is an agent, and administrators can pass, finish, send back, reassign, wait, reopen, tick criteria or hide a task from displays. Anyone can `log` a chase; only the current assignee can `claim`. Anyone else gets an error naming who to ask.

Child tasks block their parent (`--parent FX-1`), dependencies block a task (`--after FX-1`), and `--from FX-1` records where new work was found. Every command accepts `--json`. Subagents share their parent's token and name themselves with `--as`:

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
fixer wait FX-1 --on 示例同事 "等 2024 年公报"
fixer log FX-1 "又催了一次"            # 记一次追，24 小时提醒重新计时
fixer check FX-1 1                   # 勾一条验收条件
fixer show FX-1                      # 环节、验收条件、任务树、全部记录
```

营销活动用临时环节：

```sh
fixer project add 春季活动
fixer new 春季活动 "线上研讨会" --stages 出方案:示例管理员,确认:示例同事,执行:文案助手,复盘:示例管理员
```

交接、完成、退回、改派、等人、重开、勾验收条件和大屏隐藏，只有当前环节负责人、发起人、两者为 agent 时的归属人以及管理员可以操作。`log` 记追人人都能用，`claim` 只有当前负责人能用。其他人操作会收到错误提示，写明当前在谁名下、可以找谁。

子任务没做完父任务交不出去（`--parent FX-1`），依赖没完成任务不会出现在待办里（`--after FX-1`），`--from FX-1` 记下新工作是在哪件任务里发现的。所有命令都支持 `--json`。子代理用父 agent 的令牌，用 `--as` 写明自己：

```sh
fixer claim FX-1 --as 抓取
fixer --as 抓取 log FX-1 "抓到 40 条"
```
