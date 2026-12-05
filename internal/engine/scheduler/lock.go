package scheduler

import (
	"os"
	"path/filepath"
	"syscall"

	"harnfac/internal/domain"
)

// acquireStateLock takes an exclusive non-blocking lock for a plan's state dir.
// The lock is released by the returned function or when the process exits.
func acquireStateLock(stateDir string) (func(), error) {
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return nil, domain.WrapError(domain.CodeIOFailure, "create state dir", err)
	}
	f, err := os.OpenFile(filepath.Join(stateDir, "orchestrate.lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, domain.WrapError(domain.CodeIOFailure, "open state lock", err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, domain.NewError(domain.CodeInvalidInput, "another orchestrate/approve is already running for this plan")
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}
