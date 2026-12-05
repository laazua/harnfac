package scheduler

import (
	"path/filepath"
	"strings"
	"time"

	"harnfac/internal/domain"
)

// ListApprovals returns the recorded approvals for a plan, including pending ones.
func ListApprovals(planPath string) ([]domain.ApprovalRequest, error) {
	if strings.TrimSpace(planPath) == "" {
		return nil, domain.NewError(domain.CodeInvalidInput, "plan path is required")
	}
	approvals, err := loadApprovals(stateDirForPlan(planPath))
	if err != nil {
		return nil, err
	}
	if approvals == nil {
		approvals = []domain.ApprovalRequest{}
	}
	return approvals, nil
}

// ResolveApproval records a human decision for a task's approval gate.
func ResolveApproval(planPath, taskID string, approve bool, by string) (domain.ApprovalRequest, error) {
	if strings.TrimSpace(planPath) == "" {
		return domain.ApprovalRequest{}, domain.NewError(domain.CodeInvalidInput, "plan path is required")
	}
	if strings.TrimSpace(taskID) == "" {
		return domain.ApprovalRequest{}, domain.NewError(domain.CodeInvalidInput, "task id is required")
	}
	stateDir := stateDirForPlan(planPath)
	release, err := acquireStateLock(stateDir)
	if err != nil {
		return domain.ApprovalRequest{}, err
	}
	defer release()
	approvals, err := loadApprovals(stateDir)
	if err != nil {
		return domain.ApprovalRequest{}, err
	}
	runID := "run-" + taskID
	approvalID := "appr-" + taskID
	for i := range approvals {
		if approvals[i].RunID != runID && approvals[i].ApprovalID != approvalID {
			continue
		}
		if approve {
			approvals[i].Status = domain.ApprovalStatusApproved
		} else {
			approvals[i].Status = domain.ApprovalStatusRejected
		}
		approvals[i].DecidedAt = time.Now().UTC()
		if strings.TrimSpace(by) == "" {
			by = "human"
		}
		approvals[i].DecidedBy = by
		if err := approvals[i].Validate(); err != nil {
			return domain.ApprovalRequest{}, err
		}
		if err := writeJSON(filepath.Join(stateDir, "approvals.json"), approvals); err != nil {
			return domain.ApprovalRequest{}, err
		}
		return approvals[i], nil
	}
	return domain.ApprovalRequest{}, domain.Errorf(domain.CodeInvalidInput, "no pending approval for task %q", taskID)
}

func stateDirForPlan(planPath string) string {
	return filepath.Join(filepath.Dir(filepath.Clean(planPath)), ".harnfac", "state")
}
