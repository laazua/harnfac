# harnfac (Harness Factory)

Generate a high-quality, verifiable Harness Package from a natural-language project goal to drive AI Agent development.

## Quick Start

```bash
# Build
go build -o harnfac ./cmd/harnfac

# Generate (fixture mode, no real LLM)
HARNFAC_LLM_FIXTURE="testdata/llm/pipeline-req.json,testdata/llm/pipeline-arch.json,testdata/llm/pipeline-module.json,testdata/llm/pipeline-contract.json" \
./harnfac generate --goal testdata/projects/sample-web.md --out /tmp/harness-out

# Validate / Graph
./harnfac validate /tmp/harness-out
./harnfac graph /tmp/harness-out
```

For real generation, set `HARNFAC_LLM_PROVIDER` (e.g. `deepseek`) or `HARNFAC_LLM_BASE_URL`, plus `HARNFAC_LLM_API_KEY` and `HARNFAC_LLM_MODEL`.

## Documentation

- [Usage (English)](docs/USAGE.md) | [Usage (Chinese)](docs/USAGE.zh-CN.md)

## Status

MVP (generate-only) released. See `docs/harness/state/PROJECT_STATE.md` and `docs/harness/state/HANDOFF.md`.

## License

[MIT](LICENSE)
