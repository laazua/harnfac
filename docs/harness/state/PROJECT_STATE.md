# Project State

> 只有真实测试结果、QA 结论和验收状态可以更新本文件。Agent 不得口头声明完成。

## Snapshot

```yaml
project: harnfac
phase: P0-bootstrap
status: harness_ready
current_batch: B0
current_task: T-001
quality_score: null
last_updated: "2026-12-04"
```

## Batch Progress

| Batch | Modules | Status | Gate |
|---|---|---|---|
| B0 | core-domain | ready | G1 |
| B1 | requirement-engine, contract-engine | pending | G1 |
| B2 | architecture-engine, dependency-engine | pending | G1 |
| B3 | module-engine, agent-designer | pending | G1 |
| B4 | validation-engine | pending | G1 |
| B5 | generator-engine | pending | G1 |
| B6 | app | pending | G2 |
| B7 | integration | pending | G3 |

## Tasks

| ID | Module | Batch | Status | Owner | Evidence |
|---|---|---|---|---|---|
| T-001 | core-domain | B0 | ready | team-core | - |
| T-002 | requirement-engine | B1 | pending | team-analysis | - |
| T-003 | contract-engine | B1 | pending | team-contract | - |
| T-004 | architecture-engine | B2 | pending | team-analysis | - |
| T-005 | dependency-engine | B2 | pending | team-contract | - |
| T-006 | module-engine | B3 | pending | team-analysis | - |
| T-007 | agent-designer | B3 | pending | team-output | - |
| T-008 | validation-engine | B4 | pending | team-output | - |
| T-009 | generator-engine | B5 | pending | team-output | - |
| T-010 | app | B6 | pending | team-integration | - |
| T-011 | integration | B7 | pending | team-integration | - |

## Current Work

- 无进行中的代码任务。
- Harness 文件已就绪，等待 `T-001 core-domain` 启动。

## Blockers

无。

## Non-blocking Decisions Pending

- LLM 供应商与模型：MVP 先用 `openai_compatible` 适配器 + fixture 测试。
- 生成 package 的 JSON Schema 细节：在 T-001/T-003 中冻结。
- 产品范围最终确认：当前按 ADR-002/ADR-008 执行，Human 可在 B1 前调整。

## Next Action

1. 由 team-core 读取 HANDOFF、全局 Schema、core-domain 契约。
2. 提交 T-001 Sprint Contract。
3. 实现 `internal/domain` 并跑 G1。
4. 更新 HANDOFF 与本文件。

## Update Rule

- `ready → developing`：Sprint Contract 通过评审。
- `developing → testing`：实现与自测完成。
- `testing → accepted`：Evaluator 通过且 G1 全绿。
- 任意状态 → `blocked`：出现契约缺口、跨模块修改、安全风险或 3 轮修复失败。
- 只能由 Integrator 或 Human 写 `accepted`。
