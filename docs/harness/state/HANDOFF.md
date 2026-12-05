# Agent Handoff

## Overall Goal

开发 harnfac：输入自然语言项目目标，生成标准化、可验证、可被 Agent Orchestrator 加载的 Harness Package；并在 P1 MVP 基础上扩展 Agent Runtime/调度能力（Full Orchestrator），使 Agent 可被受控执行。

## Current Status

- 阶段：P2-runtime-development
- 状态：P2（`v0.2.0-runtime`）、B13（`v0.2.1`）、B14（`v0.2.2`）已发布；B8~B14 accepted
- 当前批次：B14（已完成）
- 当前任务：T-022 durability（accepted）
- 质量分：92

## Completed Work

- P1 MVP（B0-B7, T-001~T-011）accepted。
- CR-002/ADR-017 批准：Full Orchestrator，Filesystem，Local process+worktree。
- T-012 workspace-manager、T-013 agent-runtime、T-014 scheduler-orchestrator accepted。
- T-014 调度器：JSON plan → DAG 层级调度、max_parallel、审批阻塞/批准 resume、重试、resume、filesystem 状态 + append-only 审计 + report.json。
- T-015 app runtime CLI：
  - `orchestrate --plan ... [--max-parallel --resume --workspace-base]`
  - `approve --plan ... --task ... [--reject --by]`
  - 退出码 0/4/6/7；USAGE 中英文同步。
  - 证据：`docs/artifacts/implementation/T-015*`、`docs/artifacts/qa/T-015-qa.yaml`（pass, 91）。
- T-016 集成验收：
  - AT-15（DAG/并发）、AT-16（阻塞/批准/拒绝）、AT-17（resume 恢复）、AT-18（generate-only 回归）覆盖。
  - 审计新增 `resume` 标记；execution-plan fixture 引用修正。
  - 证据：`docs/artifacts/implementation/T-016*`、`docs/artifacts/qa/G3-runtime-acceptance.yaml`（92）。

## In Progress

- 无进行中任务；B14 已签收并发布 `v0.2.2`。

## Known Issues

- P3 真实 LLM Agent 接入尚未开始（需新 CR/ADR）。
- 已关闭：T-014-F-001/002/003、T-015-F-001/002、T-016-F-001/002。
- T-012-F-001/002、T-013-F-001/002 仍在 follow-up（非阻塞）。
- 锁为非阻塞语义：并发调用直接退出 2，不排队。

## Important Decisions

- ADR-017/CR-002：Full Orchestrator，Filesystem，Local process+worktree，generate-only 兼容。
- ADR-018：P2 v0.2.0-runtime 发布；ADR-019：v0.2.1 加固发布。
- 调度状态目录：`<plan-dir>/.harnfac/state/`；审批 `approvals.json`；审计 append-only `audit.jsonl`。
- 默认 workspace 根：`<plan-dir>/.harnfac/workspaces`；默认每个 project/task 保留 10 个。
- 状态文件使用 temp+rename 原子写，并 fsync 文件与目录；审计每次写入后 fsync。
- 同一 plan 使用 flock 互斥；超时退出 8、取消退出 9、失败退出 4。

## Next Steps

1. 启动 P3：真实 LLM Agent 接入（新 CR/ADR）。
2. 可选：任务级退出码、跨主机调度评估。
3. 关闭 T-012/T-013 残余 follow-up。

## Constraints

- 不跨模块 import；engine 只能依赖 `internal/domain`。
- 不修改 frozen 契约；变更走 Change Request。
- 不引入未批准依赖。
- 不伪造测试结果，不用总分掩盖 critical 问题。
- 不读取或写入密钥。
- 不推送远端、不发布、不删除数据，除非 Human 批准。
