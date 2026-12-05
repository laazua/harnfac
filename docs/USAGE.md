# harnfac Usage

[English](USAGE.md) | [中文](USAGE.zh-CN.md)

## Overview

`harnfac` generates a verifiable Harness Package from a natural-language project goal. The current MVP is **generate-only**: it produces contracts, dependency/data-flow graphs, execution plans, agent plans, and validation reports; it does not schedule or run development agents.

## Requirements

- Go 1.27+
- For real generation: an OpenAI-compatible LLM endpoint (configured via env/flags; no default vendor or API key bundled)
- For local smoke testing: built-in fixture mode (no real network)

## Build

```bash
go build -o harnfac ./cmd/harnfac
```

## Commands

### generate

Generate a Harness Package from a goal.

```bash
./harnfac generate --goal <text-or-file> --out <dir> [options]
```

Options:

- `--goal` (required): goal text, or a path to a goal file.
- `--out` (required): output directory.
- `--type`: project type hint (`web|backend|fullstack|cli|...`).
- `--assume-yes`: approve blocking questions automatically.
- `--dry-run`: run analysis/validation without writing a package.
- `--llm-fixture`: comma-separated fixture response files (for deterministic runs).
- `--llm-provider`: provider preset (`openai|deepseek|openrouter|ollama|together|groq|siliconflow|moonshot`).
- `--llm-base-url`, `--llm-api-key`, `--llm-model`: OpenAI-compatible LLM config (override preset defaults).

Environment variables:

- `HARNFAC_LLM_FIXTURE`
- `HARNFAC_LLM_PROVIDER`
- `HARNFAC_LLM_BASE_URL`
- `HARNFAC_LLM_API_KEY`
- `HARNFAC_LLM_MODEL`

Example (DeepSeek):

```bash
HARNFAC_LLM_PROVIDER=deepseek \
HARNFAC_LLM_API_KEY=... \
HARNFAC_LLM_MODEL=deepseek-chat \
./harnfac generate --goal "Build a task board API" --out /tmp/harness-out
```

### validate

Validate a generated package directory or a draft file.

```bash
./harnfac validate <package-dir|draft-file>
```

Exit code boundary: missing/unreadable manifest returns `6` (`io_failure`); a readable but invalid package/draft returns `4` (`validation_failed`).

### graph

Output dependency graph and data-flow graph from a generated package.

```bash
./harnfac graph <package-dir>
```

### export

Export package manifest.

```bash
./harnfac export <package-dir> --format json|yaml
```

### orchestrate

Execute a runtime orchestration plan (DAG of local agent tasks).

```bash
./harnfac orchestrate --plan plan.json [--project id] [--max-parallel n] [--resume] [--workspace-base dir] [--keep-workspaces n] \
  [--llm-fixture files | --llm-provider name [--llm-model name] [--llm-base-url url] [--llm-api-key key]]
```

- State is written to `<plan-dir>/.harnfac/state/` (`audit.jsonl`, `report.json`, `tasks/*.json`).
- One `orchestrate`/`approve` per plan at a time; a second process exits `2`.
- Default workspace root: `<plan-dir>/.harnfac/workspaces`.
- `--keep-workspaces` keeps the newest N workspaces per project/task (default 10, `0` keeps all).
- Blocked approvals return exit code `7`; failed tasks return `4`.

A task runs either a `command` or an LLM `prompt` (never both). Prompt tasks call the
configured LLM once and write the response to `output_path` (default `agent-output.md`):

```json
{"project_id":"proj","tasks":[
  {"id":"t1","agent_id":"a1","prompt":"Summarize the repo","output_path":"notes/summary.md"}
]}
```

```bash
./harnfac orchestrate --plan plan.json --llm-fixture reply.md
./harnfac orchestrate --plan plan.json --llm-provider deepseek --llm-api-key "$HARNFAC_LLM_API_KEY"
```

Prompt runs are single-turn: no tool calls, no automatic code edits, and the API key is never
written to state, logs, or audit. A failed LLM call returns exit code `5`.

### approve

Approve, reject, or list tasks blocked by an approval gate.

```bash
./harnfac approve --plan plan.json --task <task-id> [--reject] [--by name]
./harnfac approve --plan plan.json --list
```

After approval, rerun `orchestrate --plan plan.json --resume`.

## Quick Start (Fixture Mode)

No real LLM required.

```bash
go build -o harnfac ./cmd/harnfac

HARNFAC_LLM_FIXTURE="testdata/llm/pipeline-req.json,testdata/llm/pipeline-arch.json,testdata/llm/pipeline-module.json,testdata/llm/pipeline-contract.json" \
./harnfac generate --goal testdata/projects/sample-web.md --out /tmp/harness-out

./harnfac validate /tmp/harness-out
./harnfac graph /tmp/harness-out
```

## Output Package

The generated package includes:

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

## Exit Codes

- `0`: success
- `2`: invalid input (also: another run holds the plan lock)
- `3`: contract violation
- `4`: validation failed, or a task failed
- `5`: LLM failure
- `6`: I/O failure
- `7`: approval required (blocking questions without `--assume-yes`, or a blocked orchestration)
- `8`: a task timed out
- `9`: orchestration canceled

## Limitations

- Generation is deterministic given fixtures; real quality depends on the configured LLM.
- Runtime is local single-process (process + worktree) with filesystem state; no distributed scheduling.
- Workspaces are pruned to the newest 10 per project/task by default (`--keep-workspaces` changes it).
- `validate` performs package/draft checks; it is not a full draft reconstruction from arbitrary package formats.
- See `docs/harness/state/HANDOFF.md` for residual low/medium findings.
