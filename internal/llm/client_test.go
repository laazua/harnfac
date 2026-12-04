package llm_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"harnfac/internal/domain"
	"harnfac/internal/llm"
)

func TestOpenAICompatible(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`))
	}))
	defer srv.Close()
	c := llm.NewOpenAICompatible(llm.Config{BaseURL: srv.URL, Model: "m"})
	resp, err := c.Complete(context.Background(), domain.LLMRequest{Prompt: "hi", MaxTokens: 10})
	if err != nil {
		t.Fatalf("Complete() error: %v", err)
	}
	if resp.Content != "ok" {
		t.Fatalf("content=%q", resp.Content)
	}
}

func TestOpenAICompatibleStatusError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		_, _ = w.Write([]byte(`{"error":{"message":"boom"}}`))
	}))
	defer srv.Close()
	c := llm.NewOpenAICompatible(llm.Config{BaseURL: srv.URL, Model: "m"})
	_, err := c.Complete(context.Background(), domain.LLMRequest{Prompt: "hi"})
	if domain.CodeOf(err) != domain.CodeLLMFailure {
		t.Fatalf("CodeOf()=%q err=%v", domain.CodeOf(err), err)
	}
}

func TestFixture(t *testing.T) {
	f := &llm.Fixture{Content: "hello"}
	r, err := f.Complete(context.Background(), domain.LLMRequest{})
	if err != nil || r.Content != "hello" {
		t.Fatalf("r=%+v err=%v", r, err)
	}
}

func TestSequence(t *testing.T) {
	s := &llm.Sequence{Responses: []string{"a", "b"}}
	r1, _ := s.Complete(context.Background(), domain.LLMRequest{})
	r2, _ := s.Complete(context.Background(), domain.LLMRequest{})
	r3, _ := s.Complete(context.Background(), domain.LLMRequest{})
	if r1.Content != "a" || r2.Content != "b" || r3.Content != "b" {
		t.Fatalf("got %q %q %q", r1.Content, r2.Content, r3.Content)
	}
}
