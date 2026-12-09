package executionlog

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

const activityFilename = "active.pid"

// ActiveRun identifies a live workflow and its existing execution log.
type ActiveRun struct {
	PID     int    `json:"pid"`
	Project string `json:"project"`
	Branch  string `json:"branch"`
	LogDir  string `json:"-"`
}

// TrackActive publishes the current PID, project, and branch in the run's log folder.
// The caller keeps the returned file open until the workflow exits.
func TrackActive(dir, branch string) (*os.File, error) {
	project, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("resolve project directory: %w", err)
	}
	project, err = filepath.EvalSymlinks(project)
	if err != nil {
		return nil, fmt.Errorf("resolve project directory: %w", err)
	}

	// Serialize publication when multiple commands open the same recovery folder.
	folder, err := os.Open(dir)
	if err != nil {
		return nil, fmt.Errorf("open execution log directory: %w", err)
	}
	defer folder.Close()
	if err := syscall.Flock(int(folder.Fd()), syscall.LOCK_EX); err != nil {
		return nil, fmt.Errorf("lock execution log directory: %w", err)
	}

	path := filepath.Join(dir, activityFilename)
	previous, err := openActiveFile(path)
	if err != nil {
		return nil, err
	}
	if previous != nil {
		previous.Close()
		return nil, fmt.Errorf("execution log %q already tracks an active workflow", dir)
	}

	file, err := os.CreateTemp(dir, ".active-pid-*")
	if err != nil {
		return nil, fmt.Errorf("create activity file: %w", err)
	}
	defer os.Remove(file.Name())
	run := ActiveRun{PID: os.Getpid(), Project: project, Branch: branch}
	if err := publishActivity(file, path, run); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

func publishActivity(file *os.File, path string, run ActiveRun) error {
	return publishRecord(file, path, run)
}

// publishRecord writes record, locks file, and renames it into place.
func publishRecord(file *os.File, path string, record any) error {
	if err := json.NewEncoder(file).Encode(record); err != nil {
		return fmt.Errorf("write activity file: %w", err)
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return fmt.Errorf("lock activity file: %w", err)
	}
	// A reader sees the complete activity record as soon as the lock is visible.
	if err := os.Rename(file.Name(), path); err != nil {
		return fmt.Errorf("publish activity file: %w", err)
	}
	return nil
}

// ListActive finds locked activity files in the standard execution log tree.
func ListActive() ([]ActiveRun, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("resolve home directory: %w", err)
	}
	root, err := logsRoot(home)
	if err != nil {
		return nil, err
	}
	root, err = filepath.EvalSymlinks(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("resolve execution log directory: %w", err)
	}
	var runs []ActiveRun
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if path == root && !errors.Is(walkErr, os.ErrNotExist) {
				return walkErr
			}
			return nil
		}
		if !entry.IsDir() || strings.Count(path[len(root):], string(filepath.Separator)) != 3 {
			return nil
		}
		// The directory layout is logs/project/branch/run.
		if run, ok := readActiveRun(path); ok {
			runs = append(runs, run)
		}
		return filepath.SkipDir
	})
	if err != nil {
		return nil, fmt.Errorf("scan execution logs: %w", err)
	}
	slices.SortFunc(runs, func(a, b ActiveRun) int { return cmp.Compare(a.PID, b.PID) })
	return runs, nil
}

func readActiveRun(dir string) (ActiveRun, bool) {
	file, err := openActiveFile(filepath.Join(dir, activityFilename))
	if err != nil || file == nil {
		return ActiveRun{}, false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 64*1024))
	if err != nil {
		return ActiveRun{}, false
	}
	var run ActiveRun
	if err := json.Unmarshal(data, &run); err != nil {
		// Older workflows only record a PID and project path.
		pidText, project, ok := strings.Cut(string(data), "\n")
		pid, err := strconv.Atoi(pidText)
		if !ok || err != nil {
			return ActiveRun{}, false
		}
		run = ActiveRun{PID: pid, Project: project}
	}
	if run.PID <= 0 || !filepath.IsAbs(run.Project) {
		return ActiveRun{}, false
	}
	run.LogDir = dir
	return run, true
}

func openActiveFile(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open activity file: %w", err)
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		file.Close()
		if err != nil {
			return nil, fmt.Errorf("inspect activity file: %w", err)
		}
		return nil, fmt.Errorf("activity file %q must be a regular file", path)
	}
	// Shared probes can run concurrently. Only a workflow's exclusive lock
	// prevents them from acquiring a shared lock.
	err = syscall.Flock(int(file.Fd()), syscall.LOCK_SH|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return file, nil
	}
	file.Close()
	if err != nil {
		return nil, fmt.Errorf("check activity lock: %w", err)
	}
	return nil, nil
}
