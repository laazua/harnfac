# Project State

> 只有真实测试结果、QA 结论和验收状态可以更新本文件。Agent 不得口头声明完成。

## Snapshot

```yaml
project: harnfac
phase: P1-released
status: release
current_batch: B7
current_task: integration
quality_score: 93
last_updated: "2026-12-04"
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

## Current Work

- B1-B7 完成。Generator 输出对齐 harness package 布局（harness.yaml/contracts/dependencies/agents/workflows/validation/...）；AT-01/02 smoke 通过，AT-06/07/08 draft fixtures 就绪并按预期失败。

## Blockers

无阻塞。CR-001 已批准。

## Non-blocking Decisions Pending

- LLM 供应商与模型：MVP 先用 `openai_compatible` 适配器 + fixture 测试。
- 产品范围最终确认：当前按 ADR-002/ADR-008 执行（provisional）。
- pkg/schema 与 package 输出格式：MVP 派生格式，可后续收紧为正式 JSON Schema。

## Next Action

1. 按需打发布 tag（如 `v0.1.0-mvp`）。
2. 按 HANDOFF 残留项清单处理 low/medium findings。

## Update Rule

- `ready → developing`：Sprint Contract 通过评审。
- `developing → testing`：实现与自测完成。
- `testing → accepted`：Evaluator 通过且 G1 全绿。
- 任意状态 → `blocked`：出现契约缺口、跨模块修改、安全风险或 3 轮修复失败。
- 只能由 Integrator 或 Human 写 `accepted`。
