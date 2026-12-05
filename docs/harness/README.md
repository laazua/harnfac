# harnfac 项目 Harness

这套 harness 用来开发 harnfac 自己。它把对话里的设计落成可读取、可验证、可交接的文件协议，而不是依赖某个 Agent 的聊天历史。

核心理念：

> Contract-First + Dependency-Aware + Parallel Execution + Continuous Integration + Independent Evaluation

## 1. 项目目标与边界

**目标**：输入一个自然语言项目目标，输出一套标准化、可验证、可被 Agent Orchestrator 加载的 Harness Package。

**MVP 范围**：只生成 Harness，不调度 Agent 执行。见 `state/DECISIONS.md` 的 ADR-002。

**非目标（当前）**：多轮工具调用的自主 Agent、自动改代码/自动合并、分布式调度、数据库持久化、Web UI。

## 2. 目录即协议

| 路径 | 作用 | 权威性 |
|---|---|---|
| `harness.yaml` | 项目 Harness 入口：模块、批次、策略 | 入口 |
| `architecture/` | 项目架构、技术栈、模块摘要 | 说明性 |
| `contracts/global-schema.yaml` | 全局数据契约、枚举、Go Port、硬不变量 | **最高** |
| `contracts/module-contracts.yaml` | 每个模块的职责、输入输出、依赖、验收 | **最高** |
| `dependencies/` | 代码依赖 DAG、数据流、并行执行计划 | 调度依据 |
| `agents/` | Agent 角色、团队、工具权限 | 执行约束 |
| `workflows/` | 开发、评估、集成流程 | 流程约束 |
| `validation/` | 质量门与验收用例 | 验收依据 |
| `state/` | 当前进度、决策记录、交接说明 | 运行时状态 |

冲突时的权威顺序：`contracts/` → `dependencies/` → `harness.yaml` → `architecture/` → 其他说明文档。

## 3. 核心对象

harnfac 管理的不是 Agent，而是长期稳定的系统资产：

```
Project → Modules → Contracts → Tasks → Agents
```

Agent 是可替换的执行资源；模块契约、任务状态和项目架构才是资产。

## 4. 角色与流程

- **Planner**：把目标拆成模块、任务和验收标准，提出契约变更。重点定义 What，不提前规定 How。
- **Generator**：按已批准的模块契约实现代码和测试，输出实现报告。
- **Evaluator**：独立验证，不修改实现代码，按契约输出带证据的 QA 报告。
- **Integrator**：按 DAG 顺序集成，运行全量测试，维护项目状态。
- **Human Approver**：批准范围变更、契约冻结/变更、新依赖、发布。

每个批次：

```
读取 state + 模块契约
  → Generator 提出 Sprint Contract
  → Evaluator 审核 Contract
  → 实现 + 自测
  → Evaluator 独立验证
  → 不通过：结构化 QA 反馈，最多 3 轮
  → 通过：更新 state + HANDOFF
```

## 5. Agent 使用方式

任何 Agent 开始工作前，按顺序读：

1. `state/HANDOFF.md`
2. `state/PROJECT_STATE.md`
3. `harness.yaml`
4. 自己模块的 `contracts/module-contracts.yaml` 条目
5. `dependencies/execution-plan.yaml` 中的当前批次
6. 对应 workflow 和 quality gate

结束工作前必须更新：实现报告、测试证据、`state/PROJECT_STATE.md`、`state/HANDOFF.md`。任务完成状态只能由真实测试结果和验收结论更新，不能由 Agent 口头声明。

## 6. 硬规则

1. 不允许跨模块直接 import 对方 `internal/` 包；只能通过 `core-domain` 的公开类型和 Port 交互。
2. 模块契约未批准，不开始写该模块代码。
3. 契约变更必须走 Change Request，并做影响分析；`Frozen` 契约不得擅自修改。
4. 依赖图存在环、核心需求未映射、核心数据无所有者、模块无验收标准：直接失败，不允许用总分掩盖。
5. 硬性校验由确定性代码完成，LLM 只负责生成建议，不负责宣布通过。
6. 连续 3 轮修复无质量提升，停止并升级给人类。
7. 删除数据、发布、推送远端、修改生产配置、读取密钥：必须人工批准。
8. 每次交接必须有结构化文件，不能只留在对话里。

## 7. 上下文策略

不强制每个任务都重启。默认在**每个批次结束**做一次 Context Reset + Handoff；如果模型能稳定连续执行，可跨任务保留上下文。判断标准：是否开始遗忘契约、重复劳动或偏离目标，而不是固定时长。

## 8. 当前状态

P1 generate-only MVP 已发布（B0-B7 全部 accepted，G3 通过），标签 `v0.1.0-mvp`。P2 Full Orchestrator（Agent Runtime/调度，Filesystem 状态，Local process+worktree）已完成 B8-B12 并通过 G3 Runtime 验收（AT-15~AT-18），发布为 `v0.2.0-runtime`。B13 加固（workspace 保留上限、审批列表、原子写 + 真实 SIGKILL 恢复）已发布为 `v0.2.1`；B14 收尾（跨进程锁、退出码 8/9、fsync）已发布为 `v0.2.2`。P3.0（CR-003 / ADR-021）新增单轮 prompt 任务执行（`agent-executor`，B15/B16 accepted，待发布）。见 `state/PROJECT_STATE.md` 与 `state/HANDOFF.md`。
