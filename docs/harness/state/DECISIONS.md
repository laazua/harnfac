# Decisions

格式：每个决策包含状态、背景、决定、后果。新决策追加，不删除历史。

## ADR-001 使用 Go 实现

- 状态：accepted
- 背景：需要高并发调度、长任务管理、CLI/HTTP 服务、单二进制分发。
- 决定：核心引擎与 CLI 使用 Go 1.27；领域层只依赖标准库。
- 后果：并发和部署简单；Agent Runtime 等重能力后置。

## ADR-002 MVP 只生成 Harness

- 状态：accepted（MVP 阶段历史决策；scope 由 ADR-017 扩展）
- 背景：生成、执行、编排同时做会扩大失败面。
- 决定：MVP 只接收项目目标并输出 Harness Package，不启动 Agent。
- 后果：先保证产物质量与可验证性；执行能力后续迭代。2026-12-04 起按 ADR-017/CR-002 扩展 Runtime/调度范围。

## ADR-003 契约优先于代码

- 状态：accepted
- 背景：并行开发最大的风险是接口和数据结构不一致。
- 决定：所有模块先冻结输入输出、数据所有权和验收标准，再实现。
- 后果：前期设计成本上升；后期集成冲突显著减少。

## ADR-004 契约就绪优先于代码就绪

- 状态：accepted
- 背景：等待上游代码完成会扼杀并行度。
- 决定：上游契约批准且 fixture 可用，下游即可开工。
- 后果：需要维护 fixture 和 mock；集成阶段必须验证真实兼容性。

## ADR-005 硬性校验不使用 LLM

- 状态：accepted
- 背景：LLM 判断不稳定，不能作为验收依据。
- 决定：DAG 环、引用完整性、所有权、需求覆盖、评分计算全部用确定性代码。
- 后果：规则需要显式维护；结果可复现、可审计。

## ADR-006 MVP 不引入数据库和消息队列

- 状态：accepted
- 背景：当前只需要文件输入输出，没有长驻任务状态。
- 决定：使用文件系统；PostgreSQL/NATS 仅在进入执行平台阶段后评估。
- 后果：部署简单；多实例和任务恢复能力后续补齐。

## ADR-007 按业务能力划分模块

- 状态：accepted
- 背景：按 Controller/Service/Repository 切分会产生大量跨模块耦合。
- 决定：模块边界按业务能力、数据所有权和变更频率划分。
- 后果：模块更少但更完整；技术分层留在模块内部。

## ADR-008 产品方向确认

- 状态：accepted（2026-12-04 Human 确认；generate-only 方向由 ADR-017 扩展）
- 背景：ADR-008 原为 provisional；MVP 已发布并通过 G3 验收。
- 决定：
  - 范围：只生成 Harness Package（generate-only），不调度/运行 Agent。
  - 目标项目：通用软件项目。
  - 决策方式：默认自动，重大不确定性请求确认。
- 后果：范围变更需更新 `docs/harness/harness.yaml`、本文件并走审批；Agent 执行能力作为后续范围另行立项。2026-12-04 已由 ADR-017/CR-002 批准扩展到 Runtime/调度。

## ADR-009 批次结束做 Context Reset

- 状态：accepted
- 背景：长上下文会遗忘契约、重复劳动。
- 决定：默认每个批次结束做一次结构化 Handoff；模型稳定时可跨任务保留。
- 后果：需要维护 HANDOFF；减少上下文漂移。

## ADR-010 修复上限与熔断

- 状态：accepted
- 背景：自动修复容易陷入无进展循环。
- 决定：最多 3 轮修复；连续 2 轮无质量提升即熔断，升级给 Human。
- 后果：避免无限消耗；需要清晰阻塞报告。

## ADR-011 使用文件作为 Agent 通信协议

- 状态：accepted
- 背景：对话上下文不可持久、不可审查、不可版本化。
- 决定：Sprint Contract、QA 报告、状态、交接全部落文件。
- 后果：多 Agent 协作稳定；需要定义固定字段并维护。

## ADR-012 独立评估

- 状态：accepted
- 背景：Generator 自评存在宽容偏差。
- 决定：Evaluator 独立于 Generator，只读代码，按契约和证据验收。
- 后果：质量更可靠；需要额外评估成本。

## ADR-013 ID 允许点号（CR-001）

- 状态：accepted（2026-12-04 Human 批准）
- 背景：T-001 实现时发现全局 `id` 正则不允许点号，但接口 ID 约定使用 `order.create`、`requirement.analyzer` 这类形式，导致契约自相矛盾。
- 决定：ID 正则调整为 `^[a-z][a-z0-9.-]{1,63}$`。模块与能力仍优先使用连字符；接口 ID 可使用点号。
- 后果：契约可表达点号命名；仍禁止大写、空格、斜杠和路径穿越。批准记录见 `docs/artifacts/changes/CR-001.yaml`。

## ADR-014 MVP 发布批准（G3）

- 状态：accepted
- 日期：2026-12-04
- 批准人：Human Approver
- 背景：B1-B7 完成，G3 验收已执行。
- 决定：批准 harnfac MVP（generate-only Harness Package）发布。
- 证据：
  - `docs/artifacts/qa/G3-acceptance.yaml`（AT-01~AT-14: 14 passed / 0 failed / 0 blocked）
  - 关键提交：`2067ede`、`eb6abc7`、`aaaa12d`、`095b2b1`、`09d606e`
- 后果：可进入发布/打标签流程；残留 low/medium findings 按 HANDOFF 清单后续处理。

## ADR-015 LLM 供应商与接入策略

- 状态：accepted（2026-12-04 Human 确认）
- 背景：MVP 需要可运行的 LLM 接入，但供应商未锁定。
- 决定：
  - 默认支持 `openai_compatible` 协议适配器；具体供应商/端点/模型由部署者通过 `HARNFAC_LLM_BASE_URL`、`HARNFAC_LLM_API_KEY`、`HARNFAC_LLM_MODEL` 或 CLI flags 配置。
  - 保留 `fixture`/`HARNFAC_LLM_FIXTURE` 模式用于测试与离线复现；CI/验收不得依赖真实外部 LLM。
  - 仓库不内置默认 API key，不绑定单一商业供应商。
- 后果：部署灵活；发布/文档需明确环境变量配置。后续如选定默认供应商或模型，新增 ADR 并更新 docs/默认配置。

## ADR-016 Package/Schema 收紧范围（MVP）

- 状态：accepted（2026-12-04 Human 确认）
- 背景：`pkg/schema` 与 generator 输出为 MVP 派生格式，需明确稳定边界。
- 决定：
  - MVP 稳定契约：输出目录包含 `manifest.json`、`harness.yaml`、`contracts/`、`dependencies/`、`agents/`、`workflows/`、`validation/`、`architecture/`、`state/`、`artifacts/`；`manifest.json` 字段按 `domain.PackageManifest`；CLI exit code 按 `docs/USAGE*.md`。
  - `schema_version` 作为兼容性标识；破坏性格式变更需 bump major/schema version，并提供迁移说明。
  - 本阶段不强制发布独立 JSON Schema 文件集；后续若收紧，需 CR/ADR 更新 `pkg/schema`、generator、validate、golden package、docs 与 G1/G3 测试。
- 后果：MVP 格式可用且有明确边界；格式收紧工作进入后续迭代，不阻塞当前发布。

## ADR-017 Agent Runtime/调度范围扩展

- 状态：accepted（2026-12-04 Human 批准）
- 背景：用户要求将项目从 generate-only 扩展到包含 Agent Runtime/调度。ADR-002/ADR-008 将执行能力排除在 MVP 外，现需正式扩展范围。
- 决定：
  - 范围：**Full Orchestrator** 首个里程碑——包含 Agent Runtime、Scheduler/Orchestrator、workspace 隔离、并发队列、重试/熔断、人工审批、恢复、审计。
  - 执行模型：**Local process + git worktree** 隔离；Agent 通过文件协议/Harness Package 交互。
  - 状态持久化：**Filesystem**（结构化文件/JSON/YAML + append-only 审计日志）；后续如需多实例再评估 SQLite/Postgres/NATS。
  - 安全边界：命令执行受 tool-permissions/审批策略约束；密钥不落仓库；破坏性操作需人工审批；worktree 隔离默认启用。
  - 兼容性：现有 `generate/validate/graph` CLI 与 generate-only 包格式保持兼容；Runtime 能力通过新命令/新 schema version 演进。
  - 交付方式：按 CR-002 走契约优先、分批实现、G1/G2/G3 验收。
- 后果：ADR-002/ADR-008 的 generate-only 限制被本 ADR 扩展；ADR-006 仍适用于 generate-only MVP 存储，但 Runtime 状态采用 filesystem-first（后续若引入 DB/NATS 需新 ADR）。需更新 harness.yaml、contracts、architecture、dependencies、agents、workflows、validation、state。
- 关联：CR-002

## ADR-018 P2 Runtime 发布批准（G3 Runtime）

- 状态：accepted
- 日期：2026-12-05
- 批准人：Human Approver
- 背景：B8-B12 完成（workspace-manager、agent-runtime、scheduler-orchestrator、app runtime CLI、integration），G3 Runtime 验收已执行。
- 决定：批准 harnfac P2 Full Orchestrator（本地 process + worktree，filesystem 状态）发布，标签 `v0.2.0-runtime`。
- 证据：
  - `docs/artifacts/qa/G3-runtime-acceptance.yaml`（AT-15~AT-18 全部 passed）
  - `docs/artifacts/implementation/T-012-selfcheck.txt` ~ `T-016-selfcheck.txt`
  - `go vet ./...`、`go test ./...`、`go test -race ./...`、`go build ./...` 全绿
- 兼容性：`generate/validate/graph/export` 行为与 P1 一致；新增 `orchestrate`/`approve` 命令与退出码 0/4/6/7。
- 后果：可进入发布/打标签流程；残留 follow-up 按 HANDOFF 清单后续处理，不阻塞本次发布。

## ADR-019 P2.1 Runtime 加固发布批准

- 状态：accepted
- 日期：2026-12-05
- 批准人：Human Approver（按“按推荐继续”授权执行 1→3 加固）
- 背景：P2 发布后仍有三个中等 follow-up：workspace 无限累积、审批不可发现、崩溃恢复未做真实进程中断验证。
- 决定：完成 B13 Runtime 加固并发布 `v0.2.1`。
- 内容：
  - workspace 按 project/task 保留最新 10 个（`--keep-workspaces`，0 关闭）。
  - `approve --list` 列出 pending/approved/rejected。
  - scheduler/runtime 状态文件 temp+rename 原子写；新增 SIGKILL→resume 集成测试。
- 证据：
  - `docs/artifacts/implementation/B13-hardening.md`
  - `docs/artifacts/implementation/B13-selfcheck.txt`
  - `docs/artifacts/qa/T-017-qa.yaml`、`T-018-qa.yaml`、`T-019-qa.yaml`
- 后果：T-014-F-001/002、T-015-F-001、T-016-F-001 关闭；T-014-F-003、T-015-F-002、T-016-F-002 保留为非阻塞。

## ADR-020 P2.2 Runtime 收尾发布批准

- 状态：accepted
- 日期：2026-12-05
- 批准人：Human Approver
- 背景：B13 后剩余三个非阻塞 follow-up：无跨进程锁、退出码 4 语义过宽、原子写未 fsync；并发测试存在耗时 flaky。
- 决定：完成 B14 并发布 `v0.2.2`。
- 内容：
  - 同一 plan 的 state 目录使用 flock 排他锁；orchestrate/approve 冲突退出 2。
  - 编排退出码细分：失败 4、超时 8、取消 9；取消仍写 report 与状态。
  - 状态/审批/报告 temp+rename 后 fsync 文件与目录；审计逐行 fsync。
  - 并发测试改为时间戳上下界断言，移除总耗时判断。
- 证据：
  - `docs/artifacts/implementation/B14-hardening.md`
  - `docs/artifacts/implementation/B14-selfcheck.txt`
  - `docs/artifacts/qa/T-020-qa.yaml`、`T-021-qa.yaml`、`T-022-qa.yaml`
- 后果：T-014-F-003、T-015-F-002、T-016-F-002 关闭；B14 全量 race 通过。P3（真实 LLM Agent 接入）需新 CR/ADR。

## ADR-021 P3 真实 LLM Agent 任务执行

- 状态：accepted
- 日期：2026-12-05
- 批准人：Human Approver（CR-003）
- 背景：v0.2.2 Runtime 只能执行 shell 命令，LLM 仅参与 Harness Package 生成；Agent 任务无法调用模型。
- 决定：P3.0 引入受控 LLM 任务执行：
  - OrchestrationTask 支持 `prompt` 模式（与 `command` 互斥），可配 `system_prompt`、`model`、`output_path`。
  - 新增 `agent-executor` 模块，调用现有 `domain.LLM`，把响应写入 workspace，沿用超时/审批/重试/审计。
  - CLI 复用 generate 的 LLM 配置；fixture 模式保证离线可测。
  - 非目标：多轮工具调用、自动改代码、MCP、自主循环、成本预算。
- 安全边界：密钥不落日志/状态/审计；错误不打印完整 prompt；LLM 网络访问需显式配置。
- 后果：新增模块与契约、B15/B16 批次、AT-19+；不破坏 generate-only 与 command 模式。

## ADR-022 P3.0 v0.3.0 发布批准

- 状态：accepted
- 日期：2026-12-05
- 批准人：Human Approver
- 背景：P3.0（CR-003 / ADR-021）单轮 prompt 任务执行已完成，B15/B16 全部门禁与 QA 通过。
- 决定：发布 `v0.3.0`，标签 `v0.3.0`。
- 内容：
  - `agent-executor`：单轮 prompt → LLM → workspace `output_path`；失败/超时/取消映射。
  - scheduler 按 command/prompt 分派；CLI 复用 generate 的 LLM 配置。
  - prompt 失败退出 5；日志/状态不记录完整 prompt 或密钥。
- 证据：
  - `docs/artifacts/implementation/P3.0-agent-execution.md`
  - `docs/artifacts/implementation/P3-selfcheck.txt`
  - `docs/artifacts/qa/T-023-qa.yaml`、`T-024-qa.yaml`
- 后果：P3.0 发布；P4 候选为多轮工具调用、成本预算、跨主机调度。
