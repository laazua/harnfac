package app

import (
	"testing"

	"harnfac/internal/domain"
	"harnfac/internal/llm"
)

func TestBuildLLMDeepSeekPreset(t *testing.T) {
	got, err := buildLLM("", "deepseek", "", "k", "")
	if err != nil {
		t.Fatalf("buildLLM() error: %v", err)
	}
	c, ok := got.(*llm.OpenAICompatible)
	if !ok {
		t.Fatalf("type=%T", got)
	}
	if c == nil {
		t.Fatal("nil client")
	}
}

func TestBuildLLMUnknownProvider(t *testing.T) {
	_, err := buildLLM("", "nope", "", "", "")
	if domain.CodeOf(err) != domain.CodeInvalidInput {
		t.Fatalf("CodeOf()=%q err=%v", domain.CodeOf(err), err)
	}
}
