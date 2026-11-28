package executionlog

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"syscall"
)

// StopActive requests graceful cancellation of one matching active workflow.
func StopActive(project, branch string) error {
	if strings.TrimSpace(project) == "" || strings.TrimSpace(branch) == "" {
		return fmt.Errorf("project and branch must be non-empty")
	}
	path, err := filepath.Abs(project)
	if err != nil {
		return fmt.Errorf("resolve project path: %w", err)
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return fmt.Errorf("resolve project directory: %w", err)
	}

	runs, err := ListActive()
	if err != nil {
		return err
	}
	var pid int
	for _, run := range runs {
		if run.Project != path || run.Branch != branch {
			continue
		}
		if pid != 0 {
			return fmt.Errorf("multiple active workflows for project %q on branch %q", path, branch)
		}
		pid = run.PID
	}
	if pid == 0 {
		return fmt.Errorf("no active workflow for project %q on branch %q", path, branch)
	}
	if pid > math.MaxInt32 {
		return fmt.Errorf("invalid workflow PID %d", pid)
	}

	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		return fmt.Errorf("request stop for PID %d: %w", pid, err)
	}
	return nil
}
