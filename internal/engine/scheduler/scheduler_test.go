package scheduler

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"harnfac/internal/domain"
	"harnfac/internal/engine/agentexec"
	"harnfac/internal/engine/runtime"
	"harnfac/internal/engine/workspace"
)

func newTestScheduler(t *testing.T) (*Scheduler, string) {
	t.Helper()
	base := t.TempDir()
	s := New(workspace.New(base), runtime.New(), base)
	return s, base
}

func writePlan(t *testing.T, dir string, plan domain.OrchestrationPlan) string {
	t.Helper()
	b, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "plan.json")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestOrchestrateLinearSuccess(t *testing.T) {
	s, dir := newTestScheduler(t)
	marker := filepath.Join(dir, "first.marker")
	done := filepath.Join(dir, "second.marker")
	plan := domain.OrchestrationPlan{
		ProjectID: "proj-1",
		Tasks: []domain.OrchestrationTask{
			{ID: "task-1", AgentID: "agent-1", Command: []string{"bash", "-c", "touch " + marker}},
			{ID: "task-2", AgentID: "agent-1", DependsOn: []string{"task-1"}, Command: []string{"bash", "-c", "test -f " + marker + " && touch " + done}},
		},
	}
	report, err := s.Orchestrate(context.Background(), domain.OrchestrationRequest{
		ProjectID: "proj-1",
		PlanPath:  writePlan(t, dir, plan),
	})
	if err != nil {
		t.Fatalf("Orchestrate: %v", err)
	}
	if report.Status != domain.RunStatusSucceeded {
		t.Fatalf("status=%q summary=%q", report.Status, report.Summary)
	}
	if _, err := os.Stat(done); err != nil {
		t.Fatalf("dependent task did not run: %v", err)
	}
	if _, err := os.Stat(report.AuditLogPath); err != nil {
		t.Fatalf("audit log missing: %v", err)
	}
}

func TestOrchestrateApprovalBlockAndResume(t *testing.T) {
	s, dir := newTestScheduler(t)
	marker := filepath.Join(dir, "approved.marker")
	plan := domain.OrchestrationPlan{
		ProjectID: "proj-1",
		Tasks: []domain.OrchestrationTask{
			{ID: "task-1", AgentID: "agent-1", ApprovalRequired: true, Command: []string{"bash", "-c", "touch " + marker}},
		},
	}
	planPath := writePlan(t, dir, plan)

	report, err := s.Orchestrate(context.Background(), domain.OrchestrationRequest{ProjectID: "proj-1", PlanPath: planPath})
	if err != nil {
		t.Fatalf("Orchestrate: %v", err)
	}
	if report.Status != domain.RunStatusBlockedApproval {
		t.Fatalf("status=%q", report.Status)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("task executed before approval")
	}

	stateDir := filepath.Join(dir, ".harnfac", "state")
	approved := []domain.ApprovalRequest{{
		ApprovalID:  "appr-task-1",
		RunID:       "run-task-1",
		Reason:      "approved in test",
		Status:      domain.ApprovalStatusApproved,
		RequestedAt: time.Now().UTC(),
		DecidedAt:   time.Now().UTC(),
		DecidedBy:   "tester",
	}}
	b, _ := json.Marshal(approved)
	if err := os.WriteFile(filepath.Join(stateDir, "approvals.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}

	report, err = s.Orchestrate(context.Background(), domain.OrchestrationRequest{ProjectID: "proj-1", PlanPath: planPath, Resume: true})
	if err != nil {
		t.Fatalf("resume: %v", err)
	}
	if report.Status != domain.RunStatusSucceeded {
		t.Fatalf("status=%q summary=%q", report.Status, report.Summary)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("approved task did not run: %v", err)
	}
}

func TestOrchestrateRetry(t *testing.T) {
	s, dir := newTestScheduler(t)
	marker := filepath.Join(dir, "retry.marker")
	plan := domain.OrchestrationPlan{
		ProjectID: "proj-1",
		Tasks: []domain.OrchestrationTask{{
			ID: "task-1", AgentID: "agent-1", MaxAttempts: 2,
			Command: []string{"bash", "-c", "if [ ! -f " + marker + " ]; then touch " + marker + "; exit 1; fi"},
		}},
	}
	report, err := s.Orchestrate(context.Background(), domain.OrchestrationRequest{ProjectID: "proj-1", PlanPath: writePlan(t, dir, plan)})
	if err != nil {
		t.Fatalf("Orchestrate: %v", err)
	}
	if report.Status != domain.RunStatusSucceeded {
		t.Fatalf("status=%q summary=%q", report.Status, report.Summary)
	}
}

func TestOrchestrateResumeSkipsSucceeded(t *testing.T) {
	s, dir := newTestScheduler(t)
	counter := filepath.Join(dir, "count.txt")
	plan := domain.OrchestrationPlan{
		ProjectID: "proj-1",
		Tasks: []domain.OrchestrationTask{{
			ID: "task-1", AgentID: "agent-1",
			Command: []string{"bash", "-c", "echo x >> " + counter},
		}},
	}
	planPath := writePlan(t, dir, plan)
	if _, err := s.Orchestrate(context.Background(), domain.OrchestrationRequest{ProjectID: "proj-1", PlanPath: planPath}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Orchestrate(context.Background(), domain.OrchestrationRequest{ProjectID: "proj-1", PlanPath: planPath, Resume: true}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(counter)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(b), "x"); got != 1 {
		t.Fatalf("task ran %d times, want 1", got)
	}
}

func TestOrchestrateRejectsCycle(t *testing.T) {
	s, dir := newTestScheduler(t)
	plan := domain.OrchestrationPlan{
		ProjectID: "proj-1",
		Tasks: []domain.OrchestrationTask{
			{ID: "task-1", AgentID: "agent-1", DependsOn: []string{"task-2"}, Command: []string{"true"}},
			{ID: "task-2", AgentID: "agent-1", DependsOn: []string{"task-1"}, Command: []string{"true"}},
		},
	}
	if _, err := s.Orchestrate(context.Background(), domain.OrchestrationRequest{ProjectID: "proj-1", PlanPath: writePlan(t, dir, plan)}); err == nil {
		t.Fatal("expected cycle error")
	}
}

func TestOrchestrateRespectsMaxParallel(t *testing.T) {
	s, dir := newTestScheduler(t)
	const n = 4
	tasks := make([]domain.OrchestrationTask, 0, n)
	for i := 0; i < n; i++ {
		id := "task-" + string(rune('1'+i))
		out := filepath.Join(dir, id+".times")
		tasks = append(tasks, domain.OrchestrationTask{
			ID: id, AgentID: "agent-1",
			Command: []string{"bash", "-c", "s=$(date +%s%N); sleep 0.5; e=$(date +%s%N); echo \"$s $e\" > " + out},
		})
	}
	plan := domain.OrchestrationPlan{ProjectID: "proj-1", Tasks: tasks}
	report, err := s.Orchestrate(context.Background(), domain.OrchestrationRequest{
		ProjectID: "proj-1", PlanPath: writePlan(t, dir, plan), MaxParallel: 2,
	})
	if err != nil {
		t.Fatalf("Orchestrate: %v", err)
	}
	if report.Status != domain.RunStatusSucceeded {
		t.Fatalf("status=%q summary=%q", report.Status, report.Summary)
	}
	type interval struct{ s, e int64 }
	intervals := make([]interval, 0, n)
	for _, task := range tasks {
		b, err := os.ReadFile(filepath.Join(dir, task.ID+".times"))
		if err != nil {
			t.Fatalf("read times: %v", err)
		}
		var s, e int64
		if _, err := fmt.Sscanf(strings.TrimSpace(string(b)), "%d %d", &s, &e); err != nil {
			t.Fatalf("parse times %q: %v", string(b), err)
		}
		intervals = append(intervals, interval{s, e})
	}
	events := make([]struct {
		ts    int64
		delta int
	}, 0, 2*n)
	for _, iv := range intervals {
		events = append(events, struct {
			ts    int64
			delta int
		}{iv.s, 1}, struct {
			ts    int64
			delta int
		}{iv.e, -1})
	}
	sort.Slice(events, func(i, j int) bool {
		if events[i].ts == events[j].ts {
			return events[i].delta < events[j].delta
		}
		return events[i].ts < events[j].ts
	})
	cur, max := 0, 0
	for _, ev := range events {
		cur += ev.delta
		if cur > max {
			max = cur
		}
	}
	if max > 2 {
		t.Fatalf("max concurrency %d exceeds limit 2", max)
	}
	if max < 2 {
		t.Fatalf("max concurrency %d: tasks did not run in parallel", max)
	}
}

func TestOrchestrateRejectsConcurrentRun(t *testing.T) {
	s, dir := newTestScheduler(t)
	planPath := writePlan(t, dir, domain.OrchestrationPlan{
		ProjectID: "proj-1",
		Tasks: []domain.OrchestrationTask{
			{ID: "task-1", AgentID: "agent-1", Command: []string{"true"}},
		},
	})
	release, err := acquireStateLock(filepath.Join(dir, ".harnfac", "state"))
	if err != nil {
		t.Fatalf("acquire lock: %v", err)
	}
	if _, err := s.Orchestrate(context.Background(), domain.OrchestrationRequest{ProjectID: "proj-1", PlanPath: planPath}); err == nil {
		t.Fatal("expected lock conflict")
	}
	release()
	report, err := s.Orchestrate(context.Background(), domain.OrchestrationRequest{ProjectID: "proj-1", PlanPath: planPath})
	if err != nil {
		t.Fatalf("Orchestrate after release: %v", err)
	}
	if report.Status != domain.RunStatusSucceeded {
		t.Fatalf("status=%q", report.Status)
	}
}

func TestOrchestrateCanceledContext(t *testing.T) {
	s, dir := newTestScheduler(t)
	planPath := writePlan(t, dir, domain.OrchestrationPlan{
		ProjectID: "proj-1",
		Tasks: []domain.OrchestrationTask{
			{ID: "task-1", AgentID: "agent-1", Command: []string{"true"}},
		},
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	report, err := s.Orchestrate(ctx, domain.OrchestrationRequest{ProjectID: "proj-1", PlanPath: planPath})
	if err != nil {
		t.Fatalf("Orchestrate: %v", err)
	}
	if len(report.Runs) != 1 || report.Runs[0].Status != domain.RunStatusCanceled {
		t.Fatalf("runs=%+v", report.Runs)
	}
}

type staticLLM struct{}

func (staticLLM) Complete(context.Context, domain.LLMRequest) (domain.LLMResponse, error) {
	return domain.LLMResponse{Content: "agent says hi", Model: "static"}, nil
}

func TestOrchestratePromptTask(t *testing.T) {
	s, dir := newTestScheduler(t)
	s.WithExecutor(agentexec.New(staticLLM{}))
	plan := domain.OrchestrationPlan{
		ProjectID: "proj-1",
		Tasks: []domain.OrchestrationTask{{
			ID: "task-1", AgentID: "agent-1", Prompt: "do work", OutputPath: "out.md",
		}},
	}
	report, err := s.Orchestrate(context.Background(), domain.OrchestrationRequest{ProjectID: "proj-1", PlanPath: writePlan(t, dir, plan)})
	if err != nil {
		t.Fatalf("Orchestrate: %v", err)
	}
	if report.Status != domain.RunStatusSucceeded {
		t.Fatalf("status=%q summary=%q", report.Status, report.Summary)
	}
	matches, err := filepath.Glob(filepath.Join(dir, "proj-1", "task-1", "*", "out.md"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("output missing: %v %v", matches, err)
	}
}

func TestOrchestratePromptWithoutExecutorFails(t *testing.T) {
	s, dir := newTestScheduler(t)
	plan := domain.OrchestrationPlan{
		ProjectID: "proj-1",
		Tasks:     []domain.OrchestrationTask{{ID: "task-1", AgentID: "agent-1", Prompt: "do work"}},
	}
	report, err := s.Orchestrate(context.Background(), domain.OrchestrationRequest{ProjectID: "proj-1", PlanPath: writePlan(t, dir, plan)})
	if err != nil {
		t.Fatalf("Orchestrate: %v", err)
	}
	if report.Status != domain.RunStatusFailed {
		t.Fatalf("status=%q", report.Status)
	}
}
