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
	path, err := resolveProject(project)
	if err != nil {
		return ActiveRun{}, err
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
func waitInactive(run ActiveRun, timeout, interval time.Duration) error {
	return waitUnlocked(filepath.Join(run.LogDir, activityFilename), "workflow", run.PID, timeout, interval)
}

// waitUnlocked polls a lock file until its holder releases it.
// The kernel releases the lock whenever the process exits, including crashes.
func waitUnlocked(path, label string, pid int, timeout, interval time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		file, err := openActiveFile(path)
		if err != nil {
			return fmt.Errorf("check %s PID %d: %w", label, pid, err)
		}
		if file == nil {
			return nil
		}
		file.Close()
		if !time.Now().Before(deadline) {
			return fmt.Errorf("%s PID %d is still running after %s", label, pid, timeout)
		}
		time.Sleep(interval)
	}
}

// resolveProject returns the absolute project path with symlinks resolved.
func resolveProject(project string) (string, error) {
	path, err := filepath.Abs(project)
	if err != nil {
		return "", fmt.Errorf("resolve project path: %w", err)
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return "", fmt.Errorf("resolve project directory: %w", err)
	}
	return path, nil
}
