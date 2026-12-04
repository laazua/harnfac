# harnfac 项目架构

## 1. 定位

harnfac 是一个 **AI Agent Harness Generator**：输入项目目标，输出可执行的 Harness Package。

它不预置一套固定 Harness，而是按项目目标动态生成：

- 需求规格与置信度评估
- 项目架构与技术栈
- 模块边界与职责
- 模块契约（数据、API、事件、错误、所有权）
- 数据流图与开发依赖 DAG
- 并行执行计划
- Agent 团队、工具权限与预算
- 质量门与验收用例
- 最终 `harness.yaml` 与生成报告

## 2. MVP 边界

**做**：

1. 接收自然语言目标。
2. LLM 分析需求并标注置信度。
3. 生成架构与模块拆分。
4. 生成模块契约。
5. 生成数据流图和依赖 DAG。
6. 生成 Agent Team 配置。
7. 确定性校验并评分。
8. 输出标准 Harness Package。

**不做**：启动 Agent、调度执行、Git 自动合并、CI/CD 修复、数据库、Web UI。

产品范围决策见 `../state/DECISIONS.md`。

## 3. 生成流水线

```
GoalInput
  → RequirementAnalyzer   → RequirementSpec
  → ArchitectureDesigner  → ArchitectureSpec
  → ModuleDecomposer      → ModuleMap
  → ContractDesigner      → ContractSet
  → DependencyAnalyzer    → DependencyGraph + DataFlowGraph + ExecutionPlan
  → AgentTeamDesigner     → AgentPlan
  → HarnessValidator      → ValidationReport + QualityScore
  → HarnessGenerator      → HarnessPackage
```

每个阶段是独立模块，输入输出由 `contracts/global-schema.yaml` 定义。模块之间不共享可变状态。

## 4. 组件职责

| 模块 | 职责 | 不负责 |
|---|---|---|
| `core-domain` | 领域类型、ID、错误、Port、状态机 | 业务算法、IO、LLM |
| `requirement-engine` | 目标 → 需求、假设、待确认问题 | 架构与模块拆分 |
| `architecture-engine` | 需求 → 架构、技术选型、边界建议 | 详细模块契约 |
| `module-engine` | 架构 → 模块、职责、数据所有权 | 接口细节 |
| `contract-engine` | 模块 → 全局 Schema 引用、API/事件/错误契约 | 调度 |
| `dependency-engine` | 契约 → 数据流图、依赖 DAG、执行计划 | 生成代码 |
| `agent-designer` | 模块与契约 → Agent Team、预算、权限建议 | 启动 Agent |
| `validation-engine` | 完整草稿 → 确定性校验、评分、问题清单 | 修改草稿 |
| `generator-engine` | 草稿 + 报告 → 标准化 Harness Package | 重新设计架构 |
| `app` | CLI/HTTP 装配、配置、错误映射 | 业务规则 |

## 5. Go 包布局

```text
harnfac/
├── cmd/harnfac/main.go     # 进程入口，只调用 internal/app
├── internal/
│   ├── domain/                  # core-domain
│   ├── engine/
│   │   ├── requirement/
│   │   ├── architecture/
│   │   ├── module/
│   │   ├── contract/
│   │   ├── dependency/
│   │   ├── agent/
│   │   ├── validation/
│   │   └── generator/
│   ├── app/                     # Pipeline、CLI 命令装配
│   └── llm/                     # LLM Port 的适配器
├── pkg/schema/                  # 可被外部读取的 Harness Package Schema
├── testdata/                    # 目标样例、golden 文件
└── docs/harness/                # 本 Harness
```

`internal/domain` 不依赖其他业务包。各 engine 只依赖 `internal/domain`，不得 import 其他 engine。

## 6. 运行形态

MVP 是单进程 CLI，纯函数式流水线：

```
harnfac generate --goal <file|text> --out ./generated-harness
harnfac validate ./generated-harness
harnfac graph ./generated-harness
```

- 输入输出走文件系统。
- 生成过程可重复：固定输入、固定 LLM 响应或 seed 时，输出字节级稳定。
- 不在 MVP 引入数据库、消息队列、Docker。

## 7. 关键设计决策

1. **契约优先于代码**：所有模块先冻结输入输出契约，再实现。
2. **契约就绪优先于代码就绪**：下游模块可基于 fixture/mock 开发，不必等上游实现完成。
3. **确定性校验优先**：DAG 环、引用完整性、数据所有权、需求覆盖由代码判断，不由 LLM 宣布。
4. **LLM 只做生成**：LLM 提出需求、架构、契约候选；校验和评分走规则。
5. **文件即通信协议**：每个阶段产物可读、可版本化、可人工审查。
6. **模块边界按业务能力划分**：不按 Controller/Service/Repository 切模块。

## 8. 成功标准

MVP 完成时，给定 3 个不同类型的样例目标（Web、后端服务、CLI 工具），能够：

- 生成结构完整的 Harness Package。
- 所有产物通过确定性校验。
- 依赖图无环，执行计划满足拓扑顺序。
- 每个需求都能映射到模块和验收标准。
- 质量分 ≥ 85，且无 critical/high 问题。
- 同一输入重复生成结果稳定。

验收细节见 `../validation/acceptance-tests.yaml`。
