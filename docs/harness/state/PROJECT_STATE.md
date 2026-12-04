# Project State

> 只有真实测试结果、QA 结论和验收状态可以更新本文件。Agent 不得口头声明完成。

## Snapshot

```yaml
project: harnfac
phase: P1-b1-accepted
status: b1_accepted_ready_for_b2
current_batch: B1
current_task: T-003
quality_score: 93
last_updated: "2026-12-04"
```

## Batch Progress

| Batch | Modules | Status | Gate |
|---|---|---|---|
| B0 | core-domain | accepted | G1 |
| B1 | requirement-engine, contract-engine | accepted | G1 |
| B2 | architecture-engine, dependency-engine | pending | G1 |
| B3 | module-engine, agent-designer | pending | G1 |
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
| T-004 | architecture-engine | B2 | pending | team-analysis | - |
| T-005 | dependency-engine | B2 | pending | team-contract | - |
| T-006 | module-engine | B3 | pending | team-analysis | - |
| T-007 | agent-designer | B3 | pending | team-output | - |
| T-008 | validation-engine | B4 | pending | team-output | - |
| T-009 | generator-engine | B5 | pending | team-output | - |
| T-010 | app | B6 | pending | team-integration | - |
| T-011 | integration | B7 | pending | team-integration | - |

## Current Work

- T-001 core-domain：accepted（97/100）。
- T-002 requirement-engine：accepted（92/100）。
- T-003 contract-engine：accepted（93/100），B1 通过。

## Blockers

无阻塞。CR-001 已批准。

## Non-blocking Decisions Pending

- LLM 供应商与模型：MVP 先用 `openai_compatible` 适配器 + fixture 测试。
- 生成 package 的 JSON Schema 细节：在 T-003 中冻结。
- 产品范围最终确认：当前按 ADR-002/ADR-008 执行，Human 可在 B1 前调整。
- fixture→模块语义白名单：T-005/AT-03 落实。

## Next Action

1. 启动 B2：T-004 architecture-engine、T-005 dependency-engine（可并行，按契约与 fixture 就绪原则）。
2. 每个任务按 Sprint Contract → 实现 → G1 → 独立 QA → 状态更新执行。
3. 保持 `docs/artifacts/` 作为唯一过程产物目录。

## Update Rule

- `ready → developing`：Sprint Contract 通过评审。
- `developing → testing`：实现与自测完成。
- `testing → accepted`：Evaluator 通过且 G1 全绿。
- 任意状态 → `blocked`：出现契约缺口、跨模块修改、安全风险或 3 轮修复失败。
- 只能由 Integrator 或 Human 写 `accepted`。
