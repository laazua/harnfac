package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"harnfac/internal/domain"
)

// Config configures the OpenAI-compatible client.
type Config struct {
	BaseURL string
	APIKey  string
	Model   string
	Timeout time.Duration
}

// OpenAICompatible implements domain.LLM over an OpenAI-compatible chat API.
type OpenAICompatible struct {
	cfg    Config
	client *http.Client
}

// NewOpenAICompatible creates an LLM client.
func NewOpenAICompatible(cfg Config) *OpenAICompatible {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 60 * time.Second
	}
	return &OpenAICompatible{cfg: cfg, client: &http.Client{Timeout: cfg.Timeout}}
}

type chatRequest struct {
	Model     string        `json:"model"`
	Messages  []chatMessage `json:"messages"`
	MaxTokens int           `json:"max_tokens,omitempty"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// Complete sends a chat completion request.
func (c *OpenAICompatible) Complete(ctx context.Context, req domain.LLMRequest) (domain.LLMResponse, error) {
	if c == nil {
		return domain.LLMResponse{}, domain.NewError(domain.CodeInvalidInput, "llm client is nil")
	}
	model := req.Model
	if model == "" {
		model = c.cfg.Model
	}
	if model == "" {
		return domain.LLMResponse{}, domain.NewError(domain.CodeInvalidInput, "llm model is required")
	}
	msgs := make([]chatMessage, 0, 2)
	if strings.TrimSpace(req.System) != "" {
		msgs = append(msgs, chatMessage{Role: "system", Content: req.System})
	}
	msgs = append(msgs, chatMessage{Role: "user", Content: req.Prompt})
	body, err := json.Marshal(chatRequest{Model: model, Messages: msgs, MaxTokens: req.MaxTokens})
	if err != nil {
		return domain.LLMResponse{}, domain.WrapError(domain.CodeLLMFailure, "marshal llm request", err)
	}
	base := strings.TrimRight(c.cfg.BaseURL, "/")
	url := base + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return domain.LLMResponse{}, domain.WrapError(domain.CodeLLMFailure, "create llm request", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if c.cfg.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	}
	resp, err := c.client.Do(httpReq)
	if err != nil {
		return domain.LLMResponse{}, domain.WrapError(domain.CodeLLMFailure, "llm request failed", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return domain.LLMResponse{}, domain.WrapError(domain.CodeLLMFailure, "read llm response", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return domain.LLMResponse{}, domain.NewError(domain.CodeLLMFailure, fmt.Sprintf("llm status %d", resp.StatusCode))
	}
	var cr chatResponse
	if err := json.Unmarshal(data, &cr); err != nil {
		return domain.LLMResponse{}, domain.WrapError(domain.CodeLLMFailure, "decode llm response", err)
	}
	if cr.Error != nil && cr.Error.Message != "" {
		return domain.LLMResponse{}, domain.NewError(domain.CodeLLMFailure, "llm returned error")
	}
	if len(cr.Choices) == 0 {
		return domain.LLMResponse{}, domain.NewError(domain.CodeLLMFailure, "llm returned no choices")
	}
	return domain.LLMResponse{Content: cr.Choices[0].Message.Content}, nil
}

// Fixture implements domain.LLM by returning content from a file or fixed string.
type Fixture struct {
	Content string
}

// NewFixtureFromFile loads fixture content from a file.
func NewFixtureFromFile(path string) (*Fixture, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, domain.WrapError(domain.CodeIOFailure, "read llm fixture", err)
	}
	return &Fixture{Content: string(b)}, nil
}

// Complete returns the fixture content.
func (f *Fixture) Complete(_ context.Context, _ domain.LLMRequest) (domain.LLMResponse, error) {
	if f == nil {
		return domain.LLMResponse{}, domain.NewError(domain.CodeInvalidInput, "llm fixture is nil")
	}
	return domain.LLMResponse{Content: f.Content}, nil
}

// Sequence returns responses in order; last response repeats if exhausted.
type Sequence struct {
	Responses []string
	mu        sync.Mutex
	i         int
}

// Complete returns the next response.
func (s *Sequence) Complete(_ context.Context, _ domain.LLMRequest) (domain.LLMResponse, error) {
	if s == nil || len(s.Responses) == 0 {
		return domain.LLMResponse{}, domain.NewError(domain.CodeInvalidInput, "llm sequence is empty")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := s.i
	if idx >= len(s.Responses) {
		idx = len(s.Responses) - 1
	}
	s.i++
	return domain.LLMResponse{Content: s.Responses[idx]}, nil
}
