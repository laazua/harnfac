# Project State

> 只有真实测试结果、QA 结论和验收状态可以更新本文件。Agent 不得口头声明完成。

## Snapshot

```yaml
project: harnfac
phase: P3-agent-execution
status: accepted
current_batch: B16
current_task: T-024-prompt-cli
quality_score: 92
last_release: P2.2-runtime-finishing (2026-12-05, v0.2.2)
last_updated: "2026-12-05"
```

## Batch Progress

| Batch | Modules | Status | Gate |
|---|---|---|---|
| B0 | core-domain | accepted | G1 |
| B1 | requirement-engine, contract-engine | accepted | G1 |
| B2 | architecture-engine, dependency-engine | accepted | G1 |
| B3 | module-engine, agent-designer | accepted | G1 |
| B4 | validation-engine | accepted | G1 |
| B5 | generator-engine | accepted | G1 |
| B6 | app | accepted | G2 |
| B7 | integration | accepted | G3 |
| B8 | workspace-manager | accepted | G1 |
| B9 | agent-runtime | accepted | G1 |
| B10 | scheduler-orchestrator | accepted | G1 |
| B11 | app (runtime extension) | accepted | G2 |
| B12 | integration (runtime acceptance) | accepted | G3 |
| B13 | runtime hardening | accepted | G3 |
| B14 | runtime finishing | accepted | G3 |
| B15 | agent-executor | accepted | G1 |
| B16 | prompt CLI & integration | accepted | G3 |

## Tasks

| ID | Module | Batch | Status | Owner | Evidence |
|---|---|---|---|---|---|
| T-001 | core-domain | B0 | accepted | team-core | docs/artifacts/qa/T-001-qa.yaml |
| T-002 | requirement-engine | B1 | accepted | team-analysis | docs/artifacts/qa/T-002-qa.yaml |
| T-003 | contract-engine | B1 | accepted | team-contract | docs/artifacts/qa/T-003-qa.yaml |
| T-004 | architecture-engine | B2 | accepted | team-analysis | docs/artifacts/qa/T-004-qa.yaml |
| T-005 | dependency-engine | B2 | accepted | team-contract | docs/artifacts/qa/T-005-qa.yaml |
| T-006 | module-engine | B3 | accepted | team-analysis | docs/artifacts/qa/T-006-qa.yaml |
| T-007 | agent-designer | B3 | accepted | team-output | docs/artifacts/qa/T-007-qa.yaml |
| T-008 | validation-engine | B4 | accepted | team-output | docs/artifacts/qa/T-008-qa.yaml |
| T-009 | generator-engine | B5 | accepted | team-output | docs/artifacts/qa/T-009-qa.yaml |
| T-010 | app | B6 | accepted | team-integration | docs/artifacts/qa/T-010-qa.yaml |
| T-011 | integration | B7 | accepted | team-integration | docs/artifacts/qa/G3-acceptance.yaml |
| T-012 | workspace-manager | B8 | accepted | team-runtime | docs/artifacts/qa/T-012-qa.yaml |
| T-013 | agent-runtime | B9 | accepted | team-runtime | docs/artifacts/qa/T-013-qa.yaml |
| T-014 | scheduler-orchestrator | B10 | accepted | team-runtime | docs/artifacts/qa/T-014-qa.yaml |
| T-015 | app-runtime-extension | B11 | accepted | team-integration | docs/artifacts/qa/T-015-qa.yaml |
| T-016 | runtime-integration | B12 | accepted | team-integration | docs/artifacts/qa/G3-runtime-acceptance.yaml |
| T-017 | workspace-retention | B13 | accepted | team-runtime | docs/artifacts/qa/T-017-qa.yaml |
| T-018 | approval-discovery | B13 | accepted | team-runtime | docs/artifacts/qa/T-018-qa.yaml |
| T-019 | crash-safety | B13 | accepted | team-integration | docs/artifacts/qa/T-019-qa.yaml |
| T-020 | plan-lock | B14 | accepted | team-runtime | docs/artifacts/qa/T-020-qa.yaml |
| T-021 | exit-codes | B14 | accepted | team-integration | docs/artifacts/qa/T-021-qa.yaml |
| T-022 | durability | B14 | accepted | team-integration | docs/artifacts/qa/T-022-qa.yaml |
| T-023 | agent-executor | B15 | accepted | team-runtime | docs/artifacts/qa/T-023-qa.yaml |
| T-024 | prompt-cli | B16 | accepted | team-integration | docs/artifacts/qa/T-024-qa.yaml |

## Current Work

- P2、B13、B14 均已发布（`v0.2.0-runtime`、`v0.2.1`、`v0.2.2`）。
- P3.0（CR-003 / ADR-021）已实现并 QA 通过，B15/B16 accepted，待发布：
  - T-023 `agent-executor`：单轮 prompt → LLM → workspace 输出，失败/超时/取消映射。
  - T-024 prompt 任务接入调度与 CLI：command/prompt 互斥，复用 LLM flags，失败退出 5。
- 证据：`docs/artifacts/implementation/P3.0-agent-execution.md`、`P3-selfcheck.txt`、`docs/artifacts/qa/T-023~024-qa.yaml`。

## Blockers

无阻塞。

## Next Action

1. Human 批准后发布 `v0.3.0`（提交 + tag + 推送）。
2. 真实 provider 的 prompt 任务 smoke（需密钥，本地执行，不落盘）。
3. P4 候选：多轮工具调用/受控改代码、成本预算、跨主机调度。

## Update Rule

- `ready → developing`：Sprint Contract 通过评审。
- `developing → testing`：实现与自测完成。
- `testing → accepted`：Evaluator 通过且 G1 全绿。
- 任意状态 → `blocked`：出现契约缺口、跨模块修改、安全风险或 3 轮修复失败。
- 只能由 Integrator 或 Human 写 `accepted`。
