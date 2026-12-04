# harnfac (Harness Factory)

Generate a high-quality, verifiable Harness Package from a natural-language project goal to drive AI Agent development.

从自然语言项目目标生成高质量、可验证的 Harness Package，用于驱动 AI Agent 开发。

## Quick Start / 快速使用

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

For real generation, set `HARNFAC_LLM_BASE_URL`, `HARNFAC_LLM_API_KEY`, `HARNFAC_LLM_MODEL`.

## Documentation / 文档

- [Usage (English)](docs/USAGE.md) | [使用文档（中文）](docs/USAGE.zh-CN.md)

## Status

MVP (generate-only) released. See `docs/harness/state/PROJECT_STATE.md` and `docs/harness/state/HANDOFF.md`.

## License

[MIT](LICENSE)
