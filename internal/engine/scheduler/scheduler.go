package scheduler

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"harnfac/internal/domain"
)

const defaultMaxParallel = 3

// Scheduler implements domain.SchedulerOrchestrator over local runtime/workspaces.
type Scheduler struct {
	wm      domain.WorkspaceManager
	rt      domain.AgentRuntime
	exec    domain.AgentExecutor
	baseDir string

	mu sync.Mutex
}

// New creates a scheduler. baseDir is the approved workspace root.
func New(wm domain.WorkspaceManager, rt domain.AgentRuntime, baseDir string) *Scheduler {
	return &Scheduler{wm: wm, rt: rt, baseDir: filepath.Clean(baseDir)}
}

// WithExecutor enables prompt-based tasks. It is not required for command plans.
func (s *Scheduler) WithExecutor(exec domain.AgentExecutor) *Scheduler {
	s.exec = exec
	return s
}

// Orchestrate loads a JSON plan and executes it according to its DAG.
func (s *Scheduler) Orchestrate(ctx context.Context, req domain.OrchestrationRequest) (domain.OrchestrationReport, error) {
	if s == nil || s.wm == nil || s.rt == nil {
		return domain.OrchestrationReport{}, domain.NewError(domain.CodeInvalidInput, "scheduler dependencies are required")
	}
	if err := req.Validate(); err != nil {
		return domain.OrchestrationReport{}, err
	}
	plan, err := loadPlan(req.PlanPath)
	if err != nil {
		return domain.OrchestrationReport{}, err
	}
	if plan.ProjectID != req.ProjectID {
		return domain.OrchestrationReport{}, domain.Errorf(domain.CodeContractViolation, "plan project_id %q does not match request %q", plan.ProjectID, req.ProjectID)
	}
	stateDir := filepath.Join(filepath.Dir(filepath.Clean(req.PlanPath)), ".harnfac", "state")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return domain.OrchestrationReport{}, domain.WrapError(domain.CodeIOFailure, "create state dir", err)
	}
	release, err := acquireStateLock(stateDir)
	if err != nil {
		return domain.OrchestrationReport{}, err
	}
	defer release()
	auditPath := filepath.Join(stateDir, "audit.jsonl")
	approvals, err := loadApprovals(stateDir)
	if err != nil {
		return domain.OrchestrationReport{}, err
	}
	byID := make(map[string]domain.OrchestrationTask, len(plan.Tasks))
	for _, task := range plan.Tasks {
		byID[task.ID] = task
	}

	if err := s.appendAudit(auditPath, domain.AuditEvent{
		EventID:   eventID("orchestration-start"),
		TaskID:    "",
		Type:      "orchestration_started",
		Actor:     "scheduler",
		Timestamp: time.Now().UTC(),
		Details:   map[string]string{"project_id": plan.ProjectID, "plan": req.PlanPath, "resume": fmt.Sprintf("%t", req.Resume)},
	}); err != nil {
		return domain.OrchestrationReport{}, err
	}

	levels, err := taskLevels(plan)
	if err != nil {
		return domain.OrchestrationReport{}, err
	}
	maxParallel := req.MaxParallel
	if maxParallel <= 0 {
		maxParallel = defaultMaxParallel
	}

	done := runnableTasks(plan, true, stateDir)
	results := make(map[string]domain.AgentRunStatus, len(plan.Tasks))
	for id, st := range done {
		results[id] = st
	}

	var allApprovals []domain.ApprovalRequest
	for _, approval := range approvals {
		allApprovals = append(allApprovals, approval)
	}
	approvalByRun := approvalMap(allApprovals)

	for _, level := range levels {
		batch := make([]domain.OrchestrationTask, 0, len(level))
		for _, id := range level {
			task, ok := byID[id]
			if !ok {
				continue
			}
			if results[id].Status == domain.RunStatusSucceeded {
				continue
			}
			state, handled := s.blockedByDependency(task, results)
			if handled {
				results[id] = state
				if err := s.persistTask(stateDir, task.ID, state, 0); err != nil {
					return domain.OrchestrationReport{}, err
				}
				if err := s.auditTask(auditPath, task.ID, state); err != nil {
					return domain.OrchestrationReport{}, err
				}
				continue
			}
			if st, blocked := s.checkApproval(task, approvalByRun, stateDir, &allApprovals); blocked {
				results[id] = st
				if err := s.persistTask(stateDir, task.ID, st, 0); err != nil {
					return domain.OrchestrationReport{}, err
				}
				if err := s.auditTask(auditPath, task.ID, st); err != nil {
					return domain.OrchestrationReport{}, err
				}
				continue
			}
			batch = append(batch, task)
		}
		if len(batch) == 0 {
			continue
		}
		levelResults, err := s.runBatch(ctx, plan, batch, maxParallel, auditPath)
		if err != nil {
			return domain.OrchestrationReport{}, err
		}
		for id, st := range levelResults {
			results[id] = st
		}
		if ctx.Err() != nil {
			break
		}
	}

	report := domain.OrchestrationReport{
		ProjectID:    plan.ProjectID,
		AuditLogPath: auditPath,
	}
	for _, task := range plan.Tasks {
		st, ok := results[task.ID]
		if !ok {
			st = domain.AgentRunStatus{RunID: "run-" + task.ID, TaskID: task.ID, Status: domain.RunStatusQueued}
		}
		report.Runs = append(report.Runs, st)
	}
	report.Approvals = allApprovals
	report.Status = aggregateStatus(results)
	report.Summary = summarize(report.Runs)

	if err := s.appendAudit(auditPath, domain.AuditEvent{
		EventID:   eventID("orchestration-finish"),
		Type:      "orchestration_finished",
		Actor:     "scheduler",
		Timestamp: time.Now().UTC(),
		Details:   map[string]string{"status": string(report.Status)},
	}); err != nil {
		return domain.OrchestrationReport{}, err
	}
	if err := writeJSON(filepath.Join(stateDir, "report.json"), report); err != nil {
		return domain.OrchestrationReport{}, err
	}
	return report, nil
}

func (s *Scheduler) runBatch(ctx context.Context, plan domain.OrchestrationPlan, tasks []domain.OrchestrationTask, maxParallel int, auditPath string) (map[string]domain.AgentRunStatus, error) {
	results := make(map[string]domain.AgentRunStatus, len(tasks))
	if maxParallel > len(tasks) {
		maxParallel = len(tasks)
	}
	sem := make(chan struct{}, maxParallel)
	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, task := range tasks {
		task := task
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ctx.Err() != nil {
				mu.Lock()
				results[task.ID] = canceledStatus("run-"+task.ID, task.ID)
				mu.Unlock()
				return
			}
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				mu.Lock()
				results[task.ID] = canceledStatus("run-"+task.ID, task.ID)
				mu.Unlock()
				return
			}
			defer func() { <-sem }()
			st := s.runTask(ctx, plan, task, auditPath)
			mu.Lock()
			results[task.ID] = st
			mu.Unlock()
		}()
	}
	wg.Wait()
	return results, nil
}

func (s *Scheduler) runTask(ctx context.Context, plan domain.OrchestrationPlan, task domain.OrchestrationTask, auditPath string) domain.AgentRunStatus {
	runID := "run-" + task.ID
	stateDir := filepath.Clean(filepath.Dir(auditPath))
	ws, err := s.wm.Prepare(ctx, domain.WorkspaceRequest{
		ProjectID: plan.ProjectID,
		TaskID:    task.ID,
		BaseDir:   s.baseDir,
	})
	if err != nil {
		st := failedStatus(runID, task.ID, err)
		_ = s.persistTask(stateDir, task.ID, st, 0)
		_ = s.auditTask(auditPath, task.ID, st)
		return st
	}

	attempts := task.MaxAttempts
	if attempts < 1 {
		attempts = 1
	}
	var st domain.AgentRunStatus
	for attempt := 1; attempt <= attempts; attempt++ {
		st = s.runOnce(ctx, runID, task, ws)
		if st.Status == domain.RunStatusSucceeded {
			break
		}
		if attempt < attempts && st.Status == domain.RunStatusFailed {
			_ = s.appendAudit(auditPath, domain.AuditEvent{
				EventID:   eventID("retry-" + task.ID),
				TaskID:    task.ID,
				Type:      "task_retry",
				Actor:     "scheduler",
				Timestamp: time.Now().UTC(),
				Details:   map[string]string{"attempt": fmt.Sprintf("%d", attempt+1)},
			})
			continue
		}
		break
	}
	_ = s.persistTask(stateDir, task.ID, st, 0)
	_ = s.auditTask(auditPath, task.ID, st)
	// Workspace cleanup is deferred so run logs remain available for audit.
	return st
}

func (s *Scheduler) runOnce(ctx context.Context, runID string, task domain.OrchestrationTask, ws domain.Workspace) domain.AgentRunStatus {
	req := domain.AgentRunRequest{
		RunID:          runID,
		TaskID:         task.ID,
		AgentID:        task.AgentID,
		WorkspaceID:    ws.WorkspaceID,
		WorkspacePath:  ws.Path,
		Command:        task.Command,
		Prompt:         task.Prompt,
		SystemPrompt:   task.SystemPrompt,
		Model:          task.Model,
		OutputPath:     task.OutputPath,
		TimeoutSeconds: task.TimeoutSeconds,
	}
	var (
		st  domain.AgentRunStatus
		err error
	)
	if task.Prompt != "" {
		if s.exec == nil {
			return failedStatus(runID, task.ID, domain.NewError(domain.CodeInvalidInput, "prompt task requires an llm executor"))
		}
		st, err = s.exec.Execute(ctx, req)
	} else {
		st, err = s.rt.Run(ctx, req)
	}
	if err != nil {
		return failedStatus(runID, task.ID, err)
	}
	return st
}

func (s *Scheduler) blockedByDependency(task domain.OrchestrationTask, results map[string]domain.AgentRunStatus) (domain.AgentRunStatus, bool) {
	for _, dep := range task.DependsOn {
		st, ok := results[dep]
		if !ok || st.Status == domain.RunStatusQueued || st.Status == domain.RunStatusRunning {
			return domain.AgentRunStatus{}, false
		}
		if st.Status == domain.RunStatusBlockedApproval {
			return domain.AgentRunStatus{
				RunID:      "run-" + task.ID,
				TaskID:     task.ID,
				Status:     domain.RunStatusBlockedApproval,
				ErrorCode:  "dependency_blocked",
				Message:    fmt.Sprintf("dependency %q is blocked", dep),
				FinishedAt: time.Now().UTC(),
			}, true
		}
		if st.Status != domain.RunStatusSucceeded {
			return domain.AgentRunStatus{
				RunID:      "run-" + task.ID,
				TaskID:     task.ID,
				Status:     domain.RunStatusFailed,
				ErrorCode:  "dependency_failed",
				Message:    fmt.Sprintf("dependency %q did not succeed", dep),
				FinishedAt: time.Now().UTC(),
			}, true
		}
	}
	return domain.AgentRunStatus{}, false
}

func (s *Scheduler) checkApproval(task domain.OrchestrationTask, approvals map[string]domain.ApprovalRequest, stateDir string, all *[]domain.ApprovalRequest) (domain.AgentRunStatus, bool) {
	if !task.ApprovalRequired {
		return domain.AgentRunStatus{}, false
	}
	runID := "run-" + task.ID
	if approval, ok := approvals[runID]; ok {
		switch approval.Status {
		case domain.ApprovalStatusApproved:
			return domain.AgentRunStatus{}, false
		case domain.ApprovalStatusRejected, domain.ApprovalStatusExpired:
			return domain.AgentRunStatus{
				RunID:      runID,
				TaskID:     task.ID,
				Status:     domain.RunStatusFailed,
				ErrorCode:  "approval_rejected",
				Message:    "approval " + string(approval.Status),
				FinishedAt: time.Now().UTC(),
			}, true
		case domain.ApprovalStatusPending:
			return domain.AgentRunStatus{
				RunID:     runID,
				TaskID:    task.ID,
				Status:    domain.RunStatusBlockedApproval,
				ErrorCode: "approval_required",
				Message:   "approval required",
			}, true
		}
	}
	approval := domain.ApprovalRequest{
		ApprovalID:  "appr-" + task.ID,
		RunID:       runID,
		Reason:      "task " + task.ID + " requires approval",
		Status:      domain.ApprovalStatusPending,
		RequestedAt: time.Now().UTC(),
	}
	*all = append(*all, approval)
	if err := writeJSON(filepath.Join(stateDir, "approvals.json"), *all); err != nil {
		return failedStatus(runID, task.ID, err), true
	}
	return domain.AgentRunStatus{
		RunID:     runID,
		TaskID:    task.ID,
		Status:    domain.RunStatusBlockedApproval,
		ErrorCode: "approval_required",
		Message:   "approval required",
	}, true
}

func (s *Scheduler) persistTask(stateDir, taskID string, st domain.AgentRunStatus, attempts int) error {
	dir := filepath.Join(stateDir, "tasks")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return domain.WrapError(domain.CodeIOFailure, "create task state dir", err)
	}
	return writeJSON(filepath.Join(dir, taskID+".json"), st)
}

func (s *Scheduler) auditTask(auditPath, taskID string, st domain.AgentRunStatus) error {
	event := "task_" + string(st.Status)
	return s.appendAudit(auditPath, domain.AuditEvent{
		EventID:   eventID(event + "-" + taskID),
		TaskID:    taskID,
		Type:      event,
		Actor:     "scheduler",
		Timestamp: time.Now().UTC(),
		Details:   map[string]string{"status": string(st.Status), "error_code": st.ErrorCode},
	})
}

func (s *Scheduler) appendAudit(path string, event domain.AuditEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return domain.WrapError(domain.CodeIOFailure, "create audit dir", err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return domain.WrapError(domain.CodeIOFailure, "open audit log", err)
	}
	defer f.Close()
	b, err := json.Marshal(event)
	if err != nil {
		return domain.WrapError(domain.CodeIOFailure, "marshal audit event", err)
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		return domain.WrapError(domain.CodeIOFailure, "write audit log", err)
	}
	if err := f.Sync(); err != nil {
		return domain.WrapError(domain.CodeIOFailure, "sync audit log", err)
	}
	return nil
}

func loadPlan(path string) (domain.OrchestrationPlan, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return domain.OrchestrationPlan{}, domain.WrapError(domain.CodeIOFailure, "read orchestration plan", err).WithDetail("path", path)
	}
	var plan domain.OrchestrationPlan
	if err := json.Unmarshal(b, &plan); err != nil {
		return domain.OrchestrationPlan{}, domain.WrapError(domain.CodeInvalidInput, "parse orchestration plan", err)
	}
	if err := plan.Validate(); err != nil {
		return domain.OrchestrationPlan{}, err
	}
	return plan, nil
}

func loadApprovals(stateDir string) ([]domain.ApprovalRequest, error) {
	b, err := os.ReadFile(filepath.Join(stateDir, "approvals.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, domain.WrapError(domain.CodeIOFailure, "read approvals", err)
	}
	var approvals []domain.ApprovalRequest
	if err := json.Unmarshal(b, &approvals); err != nil {
		return nil, domain.WrapError(domain.CodeInvalidInput, "parse approvals", err)
	}
	for i, approval := range approvals {
		if err := approval.Validate(); err != nil {
			return nil, fmt.Errorf("approvals[%d]: %w", i, err)
		}
	}
	return approvals, nil
}

func approvalMap(approvals []domain.ApprovalRequest) map[string]domain.ApprovalRequest {
	m := make(map[string]domain.ApprovalRequest, len(approvals))
	for _, approval := range approvals {
		m[approval.RunID] = approval
	}
	return m
}

func runnableTasks(plan domain.OrchestrationPlan, resume bool, stateDir string) map[string]domain.AgentRunStatus {
	out := make(map[string]domain.AgentRunStatus, len(plan.Tasks))
	if !resume {
		return out
	}
	for _, task := range plan.Tasks {
		b, err := os.ReadFile(filepath.Join(stateDir, "tasks", task.ID+".json"))
		if err != nil {
			continue
		}
		var st domain.AgentRunStatus
		if json.Unmarshal(b, &st) == nil {
			out[task.ID] = st
		}
	}
	return out
}

func taskLevels(plan domain.OrchestrationPlan) ([][]string, error) {
	byID := make(map[string]domain.OrchestrationTask, len(plan.Tasks))
	for _, task := range plan.Tasks {
		byID[task.ID] = task
	}
	level := make(map[string]int, len(plan.Tasks))
	var visit func(string, map[string]bool) (int, error)
	visit = func(id string, stack map[string]bool) (int, error) {
		if l, ok := level[id]; ok {
			return l, nil
		}
		if stack[id] {
			return 0, domain.NewError(domain.CodeContractViolation, "orchestration plan contains a dependency cycle")
		}
		stack[id] = true
		defer delete(stack, id)
		task := byID[id]
		max := 0
		for _, dep := range task.DependsOn {
			if _, ok := byID[dep]; !ok {
				return 0, domain.Errorf(domain.CodeContractViolation, "unknown dependency %q", dep)
			}
			l, err := visit(dep, stack)
			if err != nil {
				return 0, err
			}
			if l+1 > max {
				max = l + 1
			}
		}
		level[id] = max
		return max, nil
	}
	for _, task := range plan.Tasks {
		if _, err := visit(task.ID, map[string]bool{}); err != nil {
			return nil, err
		}
	}
	maxLevel := 0
	for _, l := range level {
		if l > maxLevel {
			maxLevel = l
		}
	}
	levels := make([][]string, maxLevel+1)
	for id, l := range level {
		levels[l] = append(levels[l], id)
	}
	for i := range levels {
		sort.Strings(levels[i])
	}
	return levels, nil
}

func aggregateStatus(results map[string]domain.AgentRunStatus) domain.RunStatus {
	status := domain.RunStatusSucceeded
	for _, st := range results {
		switch st.Status {
		case domain.RunStatusBlockedApproval:
			return domain.RunStatusBlockedApproval
		case domain.RunStatusFailed, domain.RunStatusTimedOut, domain.RunStatusCanceled:
			status = domain.RunStatusFailed
		}
	}
	return status
}

func summarize(runs []domain.AgentRunStatus) string {
	var ok, failed, blocked int
	for _, st := range runs {
		switch st.Status {
		case domain.RunStatusSucceeded:
			ok++
		case domain.RunStatusBlockedApproval:
			blocked++
		default:
			failed++
		}
	}
	return fmt.Sprintf("succeeded=%d failed=%d blocked=%d", ok, failed, blocked)
}

func canceledStatus(runID, taskID string) domain.AgentRunStatus {
	return domain.AgentRunStatus{
		RunID:      runID,
		TaskID:     taskID,
		Status:     domain.RunStatusCanceled,
		ErrorCode:  "canceled",
		Message:    "orchestration canceled",
		FinishedAt: time.Now().UTC(),
	}
}

func failedStatus(runID, taskID string, err error) domain.AgentRunStatus {
	code := string(domain.CodeOf(err))
	if code == "" {
		code = string(domain.CodeIOFailure)
	}
	return domain.AgentRunStatus{
		RunID:      runID,
		TaskID:     taskID,
		Status:     domain.RunStatusFailed,
		ErrorCode:  code,
		Message:    err.Error(),
		FinishedAt: time.Now().UTC(),
	}
}

func eventID(prefix string) string {
	prefix = strings.ReplaceAll(strings.ToLower(prefix), "_", "-")
	return fmt.Sprintf("ev-%s-%d", prefix, time.Now().UnixNano())
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return domain.WrapError(domain.CodeIOFailure, "marshal json", err)
	}
	b = append(b, '\n')
	return writeFileAtomic(path, b)
}

// writeFileAtomic writes a temp file and renames it so a crash never leaves a
// half-written state file.
func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return domain.WrapError(domain.CodeIOFailure, "create temp file", err).WithDetail("path", path)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return domain.WrapError(domain.CodeIOFailure, "write temp file", err).WithDetail("path", path)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return domain.WrapError(domain.CodeIOFailure, "sync temp file", err).WithDetail("path", path)
	}
	if err := tmp.Close(); err != nil {
		return domain.WrapError(domain.CodeIOFailure, "close temp file", err).WithDetail("path", path)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return domain.WrapError(domain.CodeIOFailure, "chmod temp file", err).WithDetail("path", path)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return domain.WrapError(domain.CodeIOFailure, "rename temp file", err).WithDetail("path", path)
	}
	syncDir(dir)
	return nil
}

func syncDir(dir string) {
	d, err := os.Open(dir)
	if err != nil {
		return
	}
	defer d.Close()
	_ = d.Sync()
}
