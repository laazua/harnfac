# Project State

> 只有真实测试结果、QA 结论和验收状态可以更新本文件。Agent 不得口头声明完成。

## Snapshot

```yaml
project: harnfac
phase: P2-runtime-development
status: accepted
current_batch: B12
current_task: T-016-runtime-integration
quality_score: 92
last_release: P2-runtime-orchestrator (2026-12-05, v0.2.0-runtime)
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

## Current Work

- P2 批次 B8~B12 全部 accepted：workspace-manager、agent-runtime、scheduler-orchestrator、app runtime CLI、runtime 集成验收。
- T-015：`orchestrate`/`approve`、退出码 0/4/6/7、USAGE 双语；QA 91，Human 已签收。
- T-016：AT-15~AT-18 覆盖，G3 报告 92，Human 已签收。技术门禁：gofmt/vet/test/race/build 全绿。

## Blockers

无阻塞。

## Next Action

1. 发布已批准并打标签 `v0.2.0-runtime`（ADR-018）。
2. 收尾 follow-up：T-014-F-001/002/003、T-015-F-001/002、T-016-F-001/002。
3. 可选：补真实 SIGKILL 崩溃注入、审批列表命令、workspace 保留策略。

## Update Rule

- `ready → developing`：Sprint Contract 通过评审。
- `developing → testing`：实现与自测完成。
- `testing → accepted`：Evaluator 通过且 G1 全绿。
- 任意状态 → `blocked`：出现契约缺口、跨模块修改、安全风险或 3 轮修复失败。
- 只能由 Integrator 或 Human 写 `accepted`。
