# Agent Handoff

## Overall Goal

开发 harnfac：输入自然语言项目目标，输出标准化、可验证、可被 Agent Orchestrator 加载的 Harness Package。MVP 只生成 Harness，不调度 Agent。

## Current Status

- 阶段：P1 B7 accepted，G3 acceptance aligned
- 状态：generator 布局对齐 + AT fixtures 就绪
- 当前批次：B7（完成）
- 当前任务：无（待 Human G3 复核）
- 质量分：93（B7）

## Completed Work

- 建立 `docs/harness/` 完整结构与入口 `harness.yaml`。
- 定义全局数据契约、10 个模块契约和导入规则。
- 定义依赖 DAG、数据流图、8 个执行批次。
- 定义 Agent 角色、团队、工具权限。
- 定义开发、评估、集成工作流。
- 定义质量门与 14 条验收用例。
- 初始化项目状态、决策记录和本交接文件。
- T-001 core-domain：`go.mod`、43 个实体类型、10 个 Port、错误码、领域不变量与测试完成。
- G1 自检通过：gofmt 干净、vet 通过、test/race 通过、覆盖率 93.1%。
- T-001 独立 QA 最终 97/100，无 critical/high，已标记 accepted。
- T-002 requirement-engine：accepted（92/100），QA 见 `docs/artifacts/qa/T-002-qa.yaml`。
- T-003 contract-engine：accepted（93/100），QA 见 `docs/artifacts/qa/T-003-qa.yaml`。
- T-004 architecture-engine：accepted（89/100），QA 见 `docs/artifacts/qa/T-004-qa.yaml`。
- T-005 dependency-engine：accepted（90/100），QA 见 `docs/artifacts/qa/T-005-qa.yaml`。
- T-006 module-engine：accepted（93/100），QA 见 `docs/artifacts/qa/T-006-qa.yaml`。
- T-007 agent-designer：accepted（88/100），QA 见 `docs/artifacts/qa/T-007-qa.yaml`。
- T-008 validation-engine：accepted（97/100），QA 见 `docs/artifacts/qa/T-008-qa.yaml`。
- T-009 generator-engine：accepted（94/100），QA 见 `docs/artifacts/qa/T-009-qa.yaml`。
- T-010 app：accepted（93/100），QA 见 `docs/artifacts/qa/T-010-qa.yaml`。

## In Progress

- 无。B1-B7 完成。

## Known Issues

- 产品范围决策为 provisional（ADR-008），Human 可在 B1 前调整。
- LLM 供应商未最终确定；MVP 使用 `openai_compatible` + fixture。
- Harness Package 的输出 Schema 细节尚未在代码中冻结，属于 T-003 的工作。
- T001-F-007：产物内容中的绝对路径/密钥/占位符扫描由 generator-engine 在 AT-12 闭环。
- ExecutionBatch.fixtures 是开放字符串；fixture 与模块的语义映射由 dependency-engine 在 T-005/AT-03 落实。
- T002-F-005/006（medium, open）：requirement-engine confirmed 文本证据与架构未知项兜底仍为启发式，后续可在 validation-engine 强化。
- 仓库当前没有 app/CLI 代码，端到端测试尚未可执行。

## Important Decisions

- Go 1.27，标准库优先。
- Contract-First，契约就绪即可并行，不等待上游代码。
- 硬性校验由确定性代码完成，LLM 只生成候选。
- 文件和结构化契约是 Agent 之间的正式通信协议。
- 每个批次结束更新状态与交接；最多 3 轮修复，连续 2 轮无提升熔断。

## Next Steps

1. Human 按 `docs/harness/validation/acceptance-tests.yaml` 做 G3 全量复核/签字。
2. 如需严格 AT-12 CLI 退出码语义，补充 path-traversal draft 场景。

## B7 Evidence

- G2 smoke: `go build ./...` OK；`go vet ./...` OK；`go test ./...` OK；`go test -race ./...` OK。
- CLI smoke（fixture）：`generate --goal testdata/projects/sample-web.md --out /tmp/harness-out` => passed true, score 100；`validate /tmp/harness-out` => passed true；重复生成 diff 无差异。
- AT alignment smoke：3 个 sample（web/backend/cli）生成均含 `harness.yaml, contracts, dependencies, agents, workflows, validation`，manifest project_id 匹配；validate 通过。AT-06/07/08 draft fixtures 在 `testdata/fixtures/draft/` 验证失败（exit 4）并返回 findings。

## Constraints

- 不跨模块 import；engine 只能依赖 `internal/domain`。
- 不修改 frozen 契约；变更走 Change Request。
- 不引入未批准依赖。
- 不伪造测试结果，不用总分掩盖 critical 问题。
- 不读取或写入密钥。
- 不推送远端、不发布、不删除数据，除非 Human 批准。
