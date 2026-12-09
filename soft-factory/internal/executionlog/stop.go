package executionlog

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const (
	stopWaitTimeout  = 60 * time.Second
	stopPollInterval = 200 * time.Millisecond
)

// StopActive requests graceful cancellation of one matching active workflow.
func StopActive(project, branch string) error {
	_, err := requestStop(project, branch)
	return err
}

// StopActiveAndWait requests graceful cancellation of one matching active
// workflow and blocks until it exits or the wait timeout elapses.
func StopActiveAndWait(project, branch string) error {
	run, err := requestStop(project, branch)
	if err != nil {
		return err
	}
	return waitInactive(run, stopWaitTimeout, stopPollInterval)
}

func requestStop(project, branch string) (ActiveRun, error) {
	if strings.TrimSpace(project) == "" || strings.TrimSpace(branch) == "" {
		return ActiveRun{}, fmt.Errorf("project and branch must be non-empty")
	}
	path, err := filepath.Abs(project)
	if err != nil {
		return ActiveRun{}, fmt.Errorf("resolve project path: %w", err)
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return ActiveRun{}, fmt.Errorf("resolve project directory: %w", err)
	}

	runs, err := ListActive()
	if err != nil {
		return ActiveRun{}, err
	}
	var match ActiveRun
	for _, run := range runs {
		if run.Project != path || run.Branch != branch {
			continue
		}
		if match.PID != 0 {
			return ActiveRun{}, fmt.Errorf("multiple active workflows for project %q on branch %q", path, branch)
		}
		match = run
	}
	if match.PID == 0 {
		return ActiveRun{}, fmt.Errorf("no active workflow for project %q on branch %q", path, branch)
	}
	if match.PID > math.MaxInt32 {
		return ActiveRun{}, fmt.Errorf("invalid workflow PID %d", match.PID)
	}

	if err := syscall.Kill(match.PID, syscall.SIGTERM); err != nil {
		return ActiveRun{}, fmt.Errorf("request stop for PID %d: %w", match.PID, err)
	}
	return match, nil
}

// waitInactive polls the run's activity lock until the workflow releases it.
// The kernel releases the lock whenever the process exits, including crashes.
func waitInactive(run ActiveRun, timeout, interval time.Duration) error {
	path := filepath.Join(run.LogDir, activityFilename)
	deadline := time.Now().Add(timeout)
	for {
		file, err := openActiveFile(path)
		if err != nil {
			return fmt.Errorf("check workflow PID %d: %w", run.PID, err)
		}
		if file == nil {
			return nil
		}
		file.Close()
		if !time.Now().Before(deadline) {
			return fmt.Errorf("workflow PID %d is still running after %s", run.PID, timeout)
		}
		time.Sleep(interval)
	}
}
