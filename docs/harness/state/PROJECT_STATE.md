# Project State

> 只有真实测试结果、QA 结论和验收状态可以更新本文件。Agent 不得口头声明完成。

## Snapshot

```yaml
project: harnfac
phase: P1-b3-accepted
status: b3_accepted_ready_for_b4
current_batch: B3
current_task: T-007
quality_score: 88
last_updated: "2026-12-04"
```

## Batch Progress

| Batch | Modules | Status | Gate |
|---|---|---|---|
| B0 | core-domain | accepted | G1 |
| B1 | requirement-engine, contract-engine | accepted | G1 |
| B2 | architecture-engine, dependency-engine | accepted | G1 |
| B3 | module-engine, agent-designer | accepted | G1 |
| B4 | validation-engine | pending | G1 |
| B5 | generator-engine | pending | G1 |
| B6 | app | pending | G2 |
| B7 | integration | pending | G3 |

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
| T-008 | validation-engine | B4 | pending | team-output | - |
| T-009 | generator-engine | B5 | pending | team-output | - |
| T-010 | app | B6 | pending | team-integration | - |
| T-011 | integration | B7 | pending | team-integration | - |

## Current Work

- B1/B2/B3 完成。
- T-006 module-engine：accepted（93/100）。
- T-007 agent-designer：accepted（88/100）；QA F-002（AgentPlan.Validate 缺 role/profile 强制）已在 domain 主动加固。

## Blockers

无阻塞。CR-001 已批准。

## Non-blocking Decisions Pending

- LLM 供应商与模型：MVP 先用 `openai_compatible` 适配器 + fixture 测试。
- 生成 package 的 JSON Schema 细节：在 T-003 中冻结。
- 产品范围最终确认：当前按 ADR-002/ADR-008 执行，Human 可在 B1 前调整。
- fixture→模块语义白名单：T-005/AT-03 落实。

## Next Action

1. 启动 B4：T-008 validation-engine，按 Sprint Contract → 实现 → G1 → 独立 QA 执行。
2. QA 通过后推进 B5/B6。
3. 保持 `docs/artifacts/` 作为唯一过程产物目录。

## Update Rule

- `ready → developing`：Sprint Contract 通过评审。
- `developing → testing`：实现与自测完成。
- `testing → accepted`：Evaluator 通过且 G1 全绿。
- 任意状态 → `blocked`：出现契约缺口、跨模块修改、安全风险或 3 轮修复失败。
- 只能由 Integrator 或 Human 写 `accepted`。
