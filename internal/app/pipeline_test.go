package app_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"harnfac/internal/app"
	"harnfac/internal/domain"
	"harnfac/internal/engine/agent"
	"harnfac/internal/engine/architecture"
	"harnfac/internal/engine/contract"
	"harnfac/internal/engine/dependency"
	"harnfac/internal/engine/generator"
	"harnfac/internal/engine/module"
	"harnfac/internal/engine/requirement"
	"harnfac/internal/engine/validation"
	"harnfac/internal/llm"
)

func reqJSON() string {
	return `{"project":{"name":"app","type":"web","summary":"web app with HTTP API"},"capabilities":[{"id":"order-create","name":"Order Create","description":"d","confidence":"confirmed","source":"goal"},{"id":"user-query","name":"User Query","description":"d","confidence":"confirmed","source":"goal"}],"assumptions":[],"questions":[]}`
}

func archJSON() string {
	return `{"style":"modular-monolith","summary":"s","components":[{"id":"c1","name":"C1","responsibility":"handles order-create and user-query"}],"stack":{"language":"go","frameworks":["net/http"],"datastore":["postgres"]},"boundaries":[{"module_hint":"order-module","owns":["Order"],"rationale":"order-create"},{"module_hint":"user-module","owns":["User"],"rationale":"user-query"}],"decisions":[{"id":"d1","decision":"modular","rationale":"simple"}]}`
}

func moduleJSON() string {
	return `{"modules":[{"id":"order-module","responsibility":"Order","scope":["order-create"],"owns":["Order"],"provides":[{"id":"order.create","kind":"api","description":"d"}],"consumes":[{"module":"user-module","interface":"user.get","type":"contract"}],"dependencies":["user-module"],"deliverables":["d"],"acceptance":["a"]},{"id":"user-module","responsibility":"User","scope":["user-query"],"owns":["User"],"provides":[{"id":"user.get","kind":"api","description":"d"}],"consumes":[],"dependencies":[],"deliverables":["d"],"acceptance":["a"]}]}`
}

func contractJSON() string {
	return `{"version":"1.0.0","global_schema":"global-schema.yaml","modules":[{"module":"order-module","version":"1.0.0","status":"approved","provides":[{"id":"order.create","kind":"api","description":"d"}],"consumes":[{"module":"user-module","interface":"user.get","type":"contract"}],"owns":["Order"],"constraints":["c"],"acceptance":["a"]},{"module":"user-module","version":"1.0.0","status":"approved","provides":[{"id":"user.get","kind":"api","description":"d"}],"consumes":[],"owns":["User"],"constraints":["c"],"acceptance":["a"]}],"apis":[{"id":"order.create","module":"order-module","method":"POST","path":"/orders","response_schema":"Order"},{"id":"user.get","module":"user-module","method":"GET","path":"/users/{id}","response_schema":"User"}]}`
}

func newTestPipeline(t *testing.T) *app.Pipeline {
	t.Helper()
	seq := &llm.Sequence{Responses: []string{reqJSON(), archJSON(), moduleJSON(), contractJSON()}}
	return app.NewPipeline(
		requirement.New(seq, "m"),
		architecture.New(seq, "m"),
		module.New(seq, "m"),
		contract.New(seq, "m"),
		dependency.New(),
		agent.New(3),
		validation.New(),
		generator.New(),
	)
}

func TestPipelineRun(t *testing.T) {
	p := newTestPipeline(t)
	out := filepath.Join(t.TempDir(), "pkg")
	pkg, report, err := p.Run(context.Background(), domain.GoalInput{Goal: "build task board", ProjectType: domain.ProjectTypeWeb}, domain.Options{OutDir: out})
	if err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	if !report.Passed {
		t.Fatalf("report not passed: %+v", report.Findings)
	}
	if pkg.Manifest.ProjectID == "" {
		t.Fatal("empty manifest project id")
	}
	if _, err := os.Stat(filepath.Join(out, "manifest.json")); err != nil {
		t.Fatalf("manifest missing: %v", err)
	}
}

func TestPipelineBlockingQuestion(t *testing.T) {
	seq := &llm.Sequence{Responses: []string{
		`{"project":{"name":"app","type":"web","summary":"s"},"capabilities":[{"id":"c1","name":"C1","description":"d","confidence":"inferred","source":"goal"}],"assumptions":[],"questions":[{"id":"q1","text":"what db?","blocking":true,"impact":"high"}]}`,
	}}
	p := app.NewPipeline(
		requirement.New(seq, "m"),
		architecture.New(seq, "m"),
		module.New(seq, "m"),
		contract.New(seq, "m"),
		dependency.New(),
		agent.New(3),
		validation.New(),
		generator.New(),
	)
	_, _, err := p.Run(context.Background(), domain.GoalInput{Goal: "vague"}, domain.Options{OutDir: filepath.Join(t.TempDir(), "pkg")})
	if domain.CodeOf(err) != domain.CodeApprovalRequired {
		t.Fatalf("CodeOf()=%q err=%v", domain.CodeOf(err), err)
	}
}

func TestPipelineAssumeYes(t *testing.T) {
	// when AssumeYes, blocking questions should not block - but the rest of pipeline needs valid fixtures.
	// Use full valid fixtures; requirement-web has no blocking questions, so this just checks AssumeYes doesn't break.
	p := newTestPipeline(t)
	out := filepath.Join(t.TempDir(), "pkg")
	_, report, err := p.Run(context.Background(), domain.GoalInput{Goal: "build task board", ProjectType: domain.ProjectTypeWeb}, domain.Options{OutDir: out, AssumeYes: true})
	if err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	if !report.Passed {
		t.Fatalf("not passed: %+v", report.Findings)
	}
}
