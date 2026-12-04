# Decisions

格式：每个决策包含状态、背景、决定、后果。新决策追加，不删除历史。

## ADR-001 使用 Go 实现

- 状态：accepted
- 背景：需要高并发调度、长任务管理、CLI/HTTP 服务、单二进制分发。
- 决定：核心引擎与 CLI 使用 Go 1.27；领域层只依赖标准库。
- 后果：并发和部署简单；Agent Runtime 等重能力后置。

## ADR-002 MVP 只生成 Harness

- 状态：accepted
- 背景：生成、执行、编排同时做会扩大失败面。
- 决定：MVP 只接收项目目标并输出 Harness Package，不启动 Agent。
- 后果：先保证产物质量与可验证性；执行能力后续迭代。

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

## ADR-008 产品方向暂定

- 状态：provisional
- 背景：对话最后的产品边界问题尚未得到用户最终确认。
- 决定：
  - 范围：只生成 Harness Package。
  - 目标项目：通用软件项目。
  - 决策方式：默认自动，重大不确定性请求确认。
- 后果：B1 前 Human 可修改；修改需要同步 `harness.yaml` 与本文件。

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
- 批准人：laazua
- 背景：B1-B7 完成，G3 验收已执行。
- 决定：批准 harnfac MVP（generate-only Harness Package）发布。
- 证据：
  - `docs/artifacts/qa/G3-acceptance.yaml`（AT-01~AT-14: 14 passed / 0 failed / 0 blocked）
  - 关键提交：`2067ede`、`eb6abc7`、`aaaa12d`、`095b2b1`、`09d606e`
- 后果：可进入发布/打标签流程；残留 low/medium findings 按 HANDOFF 清单后续处理。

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
