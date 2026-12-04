# Agent Handoff

## Overall Goal

开发 harnfac：输入自然语言项目目标，输出标准化、可验证、可被 Agent Orchestrator 加载的 Harness Package。MVP 只生成 Harness，不调度 Agent。

## Current Status

- 阶段：P0 Bootstrap
- 状态：Harness 已定义，代码尚未开始
- 当前批次：B0
- 当前任务：T-001 core-domain
- 质量分：暂无

## Completed Work

- 建立 `docs/harness/` 完整结构与入口 `harness.yaml`。
- 定义全局数据契约、10 个模块契约和导入规则。
- 定义依赖 DAG、数据流图、8 个执行批次。
- 定义 Agent 角色、团队、工具权限。
- 定义开发、评估、集成工作流。
- 定义质量门与 14 条验收用例。
- 初始化项目状态、决策记录和本交接文件。

## In Progress

无。

## Known Issues

- 产品范围决策为 provisional（ADR-008），Human 可在 B1 前调整。
- LLM 供应商未最终确定；MVP 使用 `openai_compatible` + fixture。
- Harness Package 的输出 Schema 细节尚未在代码中冻结，属于 T-001/T-003 的工作。
- 仓库当前没有 Go 代码，所有测试命令尚未实际执行。

## Important Decisions

- Go 1.27，标准库优先。
- Contract-First，契约就绪即可并行，不等待上游代码。
- 硬性校验由确定性代码完成，LLM 只生成候选。
- 文件和结构化契约是 Agent 之间的正式通信协议。
- 每个批次结束更新状态与交接；最多 3 轮修复，连续 2 轮无提升熔断。

## Next Steps

1. 读取 `contracts/global-schema.yaml` 与 `contracts/module-contracts.yaml` 的 `core-domain` 条目。
2. 为 T-001 编写 Sprint Contract 到 `artifacts/sprints/T-001.yaml`。
3. 由 Evaluator 审核 Contract。
4. 初始化 `go.mod`、`cmd/harnfac/main.go`、`internal/domain`。
5. 实现领域类型、Port、错误和领域不变量测试。
6. 执行 G1：`gofmt -l .`、`go vet ./...`、`go test ./...`、`go test -race ./...`。
7. 更新 `state/PROJECT_STATE.md` 与本文件。

## Constraints

- 不跨模块 import；engine 只能依赖 `internal/domain`。
- 不修改 frozen 契约；变更走 Change Request。
- 不引入未批准依赖。
- 不伪造测试结果，不用总分掩盖 critical 问题。
- 不读取或写入密钥。
- 不推送远端、不发布、不删除数据，除非 Human 批准。
