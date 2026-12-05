# Agent Handoff

## Overall Goal

开发 harnfac：输入自然语言项目目标，生成标准化、可验证、可被 Agent Orchestrator 加载的 Harness Package；并在 P1 MVP 基础上扩展 Agent Runtime/调度能力（Full Orchestrator），使 Agent 可被受控执行。

## Current Status

- 阶段：P2-runtime-development
- 状态：P2 已发布（`v0.2.0-runtime`）；加固版已发布（`v0.2.1`）；B8~B13 accepted
- 当前批次：B13（已完成）
- 当前任务：T-019 crash-safety（accepted）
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

- 无进行中任务；P2 与 B13 加固已签收发布。

## Known Issues

- T-014-F-003 (low)：单进程 filesystem 状态，无跨进程锁。
- T-015-F-002 (low)：退出码 4 覆盖多种失败。
- T-016-F-002 (low)：并发断言依赖时间窗口。
- T-012-F-001/002、T-013-F-001/002 仍在 follow-up（非阻塞）。
- 已修复：T-014-F-001（workspace 保留上限）、T-014-F-002 / T-015-F-001（`approve --list`）、T-016-F-001（真实 SIGKILL 测试 + 原子写）。

## Important Decisions

- ADR-017/CR-002：Full Orchestrator，Filesystem，Local process+worktree，generate-only 兼容。
- ADR-018：P2 v0.2.0-runtime 发布；ADR-019：v0.2.1 加固发布。
- 调度状态目录：`<plan-dir>/.harnfac/state/`；审批 `approvals.json`；审计 append-only `audit.jsonl`。
- 默认 workspace 根：`<plan-dir>/.harnfac/workspaces`；默认每个 project/task 保留 10 个。
- 状态文件使用 temp+rename 原子写。

## Next Steps

1. 讨论 P3 方向（真实 LLM Agent 接入 / 并行公平性 / 多项目状态），需新 CR/ADR。
2. 可选小项：跨进程文件锁、退出码细分。
3. 如需更强的掉电保证，为原子写增加 fsync。

## Constraints

- 不跨模块 import；engine 只能依赖 `internal/domain`。
- 不修改 frozen 契约；变更走 Change Request。
- 不引入未批准依赖。
- 不伪造测试结果，不用总分掩盖 critical 问题。
- 不读取或写入密钥。
- 不推送远端、不发布、不删除数据，除非 Human 批准。
