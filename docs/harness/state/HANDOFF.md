# Agent Handoff

## Overall Goal

开发 harnfac：输入自然语言项目目标，生成标准化、可验证、可被 Agent Orchestrator 加载的 Harness Package；并在 P1 MVP 基础上扩展 Agent Runtime/调度能力（Full Orchestrator），使 Agent 可被受控执行。

## Current Status

- 阶段：P3-agent-execution
- 状态：P2（`v0.2.0-runtime`）、B13（`v0.2.1`）、B14（`v0.2.2`）已发布；P3.0 B15/B16 accepted，待发布
- 当前批次：B16（已完成）
- 当前任务：T-024 prompt-cli（accepted）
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
- B13/B14 运行加固：workspace 保留上限、`approve --list`、原子写+fsync、单 plan flock、退出码 4/8/9 细分。
- P3.0（CR-003 / ADR-021）：
  - T-023 `agent-executor`：单轮 prompt → `domain.LLM` → workspace `output_path`；失败/超时/取消映射；错误脱敏。
  - T-024 调度/CLI：`OrchestrationTask` 支持 prompt，与 command 互斥；复用 generate 的 LLM flags/env；LLM 失败退出 5。
  - 证据：`docs/artifacts/implementation/P3.0-agent-execution.md`、`P3-selfcheck.txt`、`docs/artifacts/qa/T-023~024-qa.yaml`。

## In Progress

- 无进行中任务；P3.0 B15/B16 已 QA 通过，待 Human 批准发布 `v0.3.0`。

## Known Issues

- 真实 LLM provider 的 prompt 任务尚未做带密钥 smoke（需本地执行）。
- P3.0 为单轮 prompt：无工具调用、无多轮循环、不自动改代码、无成本预算。
- 已关闭：T-014-F-001/002/003、T-015-F-001/002、T-016-F-001/002。
- T-012-F-001/002、T-013-F-001/002 仍在 follow-up（非阻塞）。
- 锁为非阻塞语义：并发调用直接退出 2，不排队。

## Important Decisions

- ADR-017/CR-002：Full Orchestrator，Filesystem，Local process+worktree，generate-only 兼容。
- ADR-018：P2 v0.2.0-runtime 发布；ADR-019：v0.2.1 加固发布；ADR-020：v0.2.2 收尾发布。
- ADR-021/CR-003：P3.0 单轮 prompt 任务 + agent-executor；prompt 与 command 互斥。
- 调度状态目录：`<plan-dir>/.harnfac/state/`；审批 `approvals.json`；审计 append-only `audit.jsonl`。
- 默认 workspace 根：`<plan-dir>/.harnfac/workspaces`；默认每个 project/task 保留 10 个。
- 状态文件使用 temp+rename 原子写，并 fsync 文件与目录；审计每次写入后 fsync。
- 同一 plan 使用 flock 互斥；超时退出 8、取消退出 9、失败退出 4、LLM 任务失败退出 5。
- prompt 输出默认 `agent-output.md`；日志/状态不记录完整 prompt 或密钥。

## Next Steps

1. Human 批准后发布 `v0.3.0`（提交 + tag + 推送），同步 PROJECT_STATE/README。
2. 用真实 provider 做一次 prompt 任务 smoke（密钥只走环境变量）。
3. P4 候选：多轮工具调用/受控改代码、成本预算、跨主机调度。
4. 关闭 T-012/T-013 残余 follow-up。

## Constraints

- 不跨模块 import；engine 只能依赖 `internal/domain`。
- 不修改 frozen 契约；变更走 Change Request。
- 不引入未批准依赖。
- 不伪造测试结果，不用总分掩盖 critical 问题。
- 不读取或写入密钥。
- 不推送远端、不发布、不删除数据，除非 Human 批准。
