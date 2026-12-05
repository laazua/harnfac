# harnfac 使用文档

[English](USAGE.md) | [中文](USAGE.zh-CN.md)

## 概览

`harnfac` 从自然语言项目目标生成可验证的 Harness Package。当前 MVP 为 **generate-only**：生成契约、依赖/数据流图、执行计划、Agent 计划和校验报告；不会调度或运行开发 Agent。

## 环境要求

- Go 1.27+
- 真实生成：OpenAI-compatible LLM 端点（通过 env/flags 配置；不内置默认供应商或 API key）
- 本地 smoke 测试：内置 fixture 模式（无需真实网络）

## 构建

```bash
go build -o harnfac ./cmd/harnfac
```

## 命令

### generate

从目标生成 Harness Package。

```bash
./harnfac generate --goal <文本或文件> --out <目录> [选项]
```

选项：

- `--goal`（必需）：目标文本，或目标文件路径。
- `--out`（必需）：输出目录。
- `--type`：项目类型提示（`web|backend|fullstack|cli|...`）。
- `--assume-yes`：自动批准阻塞性问题。
- `--dry-run`：仅分析/校验，不写入 package。
- `--llm-fixture`：逗号分隔的 fixture 响应文件（确定性运行）。
- `--llm-provider`：提供方预设（`openai|deepseek|openrouter|ollama|together|groq|siliconflow|moonshot`）。
- `--llm-base-url`、`--llm-api-key`、`--llm-model`：OpenAI-compatible LLM 配置（可覆盖预设默认值）。

环境变量：

- `HARNFAC_LLM_FIXTURE`
- `HARNFAC_LLM_PROVIDER`
- `HARNFAC_LLM_BASE_URL`
- `HARNFAC_LLM_API_KEY`
- `HARNFAC_LLM_MODEL`

示例（DeepSeek）：

```bash
HARNFAC_LLM_PROVIDER=deepseek \
HARNFAC_LLM_API_KEY=... \
HARNFAC_LLM_MODEL=deepseek-chat \
./harnfac generate --goal "Build a task board API" --out /tmp/harness-out
```

### validate

校验生成的 package 目录或 draft 文件。

```bash
./harnfac validate <package-dir|draft-file>
```

退出码边界：manifest 缺失/不可读返回 `6`（`io_failure`）；manifest 可读但 package/draft 非法返回 `4`（`validation_failed`）。

### graph

输出 package 的依赖图和数据流图。

```bash
./harnfac graph <package-dir>
```

### export

导出 package manifest。

```bash
./harnfac export <package-dir> --format json|yaml
```

### orchestrate

执行运行时编排计划（本地 Agent 任务的 DAG）。

```bash
./harnfac orchestrate --plan plan.json [--project id] [--max-parallel n] [--resume] [--workspace-base dir] [--keep-workspaces n] \
  [--llm-fixture files | --llm-provider name [--llm-model name] [--llm-base-url url] [--llm-api-key key]]
```

- 状态写入 `<plan-dir>/.harnfac/state/`（`audit.jsonl`、`report.json`、`tasks/*.json`）。
- 同一 plan 同时只允许一个 `orchestrate`/`approve`；第二个进程退出码 `2`。
- 默认 workspace 根目录：`<plan-dir>/.harnfac/workspaces`。
- `--keep-workspaces` 按 project/task 保留最新 N 个 workspace（默认 10，`0` 表示全部保留）。
- 等待审批返回退出码 `7`；任务失败返回 `4`。

任务二选一：执行 `command` 或调用 LLM 的 `prompt`（不可同时提供）。prompt 任务单轮调用模型，
把响应写入 `output_path`（默认 `agent-output.md`）：

```json
{"project_id":"proj","tasks":[
  {"id":"t1","agent_id":"a1","prompt":"总结这个仓库","output_path":"notes/summary.md"}
]}
```

```bash
./harnfac orchestrate --plan plan.json --llm-fixture reply.md
./harnfac orchestrate --plan plan.json --llm-provider deepseek --llm-api-key "$HARNFAC_LLM_API_KEY"
```

prompt 任务是单轮的：不调用工具、不自动改代码；API key 不会写入状态、日志或审计。
LLM 调用失败返回退出码 `5`。

### approve

批准、拒绝或列出被审批门阻塞的任务。

```bash
./harnfac approve --plan plan.json --task <task-id> [--reject] [--by name]
./harnfac approve --plan plan.json --list
```

批准后重新执行 `orchestrate --plan plan.json --resume`。

## 快速开始（Fixture 模式）

无需真实 LLM。

```bash
go build -o harnfac ./cmd/harnfac

HARNFAC_LLM_FIXTURE="testdata/llm/pipeline-req.json,testdata/llm/pipeline-arch.json,testdata/llm/pipeline-module.json,testdata/llm/pipeline-contract.json" \
./harnfac generate --goal testdata/projects/sample-web.md --out /tmp/harness-out

./harnfac validate /tmp/harness-out
./harnfac graph /tmp/harness-out
```

## 输出包结构

生成的 package 包含：

- `manifest.json`
- `harness.yaml`
- `contracts/`
- `dependencies/`
- `agents/`
- `workflows/`
- `validation/`
- `architecture/`
- `state/`
- `artifacts/`

## 退出码

- `0`：成功
- `2`：输入错误（含：同一 plan 已有运行持锁）
- `3`：契约错误
- `4`：校验失败或任务失败
- `5`：LLM 失败
- `6`：I/O 失败
- `7`：需要审批（存在阻塞性问题且未 `--assume-yes`，或编排被审批门阻塞）
- `8`：任务超时
- `9`：编排被取消

## 限制

- 生成在固定 fixture 下可复现；真实质量依赖所配置的 LLM。
- Runtime 为本地单进程（process + worktree）+ filesystem 状态，不支持分布式调度。
- workspace 默认按 project/task 只保留最新 10 个（可用 `--keep-workspaces` 调整）。
- `validate` 做 package/draft 检查，不是从任意包格式重建完整 draft 的全量重验。
- 残留 low/medium findings 见 `docs/harness/state/HANDOFF.md`。
