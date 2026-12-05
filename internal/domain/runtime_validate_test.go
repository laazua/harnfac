package domain

import (
	"testing"
	"time"
)

func TestWorkspaceRequestValidate(t *testing.T) {
	req := WorkspaceRequest{ProjectID: "proj-1", TaskID: "task-1", BaseDir: "/tmp/ws"}
	if err := req.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	bad := req
	bad.BaseDir = "../escape"
	if err := bad.Validate(); err == nil {
		t.Fatal("expected error")
	}
}

func TestAgentRunStatusValidateTerminalRequiresFinishedAt(t *testing.T) {
	s := AgentRunStatus{RunID: "run-1", TaskID: "task-1", Status: RunStatusSucceeded}
	if err := s.Validate(); err == nil {
		t.Fatal("expected error")
	}
	s.FinishedAt = time.Now().UTC()
	if err := s.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestOrchestrationPlanValidate(t *testing.T) {
	ok := OrchestrationPlan{
		ProjectID: "proj-1",
		Tasks: []OrchestrationTask{
			{ID: "task-1", AgentID: "agent-1", Command: []string{"true"}},
			{ID: "task-2", AgentID: "agent-1", DependsOn: []string{"task-1"}, Command: []string{"true"}},
		},
	}
	if err := ok.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	unknown := ok
	unknown.Tasks[1].DependsOn = []string{"task-x"}
	if err := unknown.Validate(); err == nil {
		t.Fatal("expected unknown dependency error")
	}
	cycle := OrchestrationPlan{
		ProjectID: "proj-1",
		Tasks: []OrchestrationTask{
			{ID: "task-1", AgentID: "agent-1", DependsOn: []string{"task-2"}, Command: []string{"true"}},
			{ID: "task-2", AgentID: "agent-1", DependsOn: []string{"task-1"}, Command: []string{"true"}},
		},
	}
	if err := cycle.Validate(); err == nil {
		t.Fatal("expected cycle error")
	}
}

func TestOrchestrationTaskPromptValidation(t *testing.T) {
	ok := OrchestrationTask{ID: "task-1", AgentID: "agent-1", Prompt: "do work", OutputPath: "out.md"}
	if err := ok.Validate(); err != nil {
		t.Fatalf("prompt task: %v", err)
	}
	both := OrchestrationTask{ID: "task-1", AgentID: "agent-1", Prompt: "x", Command: []string{"true"}}
	if err := both.Validate(); err == nil {
		t.Fatal("expected command+prompt rejection")
	}
	neither := OrchestrationTask{ID: "task-1", AgentID: "agent-1"}
	if err := neither.Validate(); err == nil {
		t.Fatal("expected empty task rejection")
	}
	escape := OrchestrationTask{ID: "task-1", AgentID: "agent-1", Prompt: "x", OutputPath: "../out"}
	if err := escape.Validate(); err == nil {
		t.Fatal("expected output path escape rejection")
	}
}
