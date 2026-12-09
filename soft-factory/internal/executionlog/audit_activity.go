package executionlog

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

const auditFilename = "audit.pid"

// ActiveAudit identifies a live audit and the execution log it reads.
type ActiveAudit struct {
	PID     int    `json:"pid"`
	Project string `json:"project"`
	Branch  string `json:"branch"`
	Log     string `json:"log"`
}

// TrackAudit publishes the current audit in its branch log folder. Only one
// audit may hold a project and branch; the caller keeps the returned file
// open until the audit exits.
func TrackAudit(branch, logPath string) (*os.File, error) {
	if strings.TrimSpace(branch) == "" {
		return nil, fmt.Errorf("audit requires a branch")
	}
	workingDirectory, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("resolve project directory: %w", err)
	}
	project, err := resolveProject(workingDirectory)
	if err != nil {
		return nil, err
	}
	dir, err := auditDirectory(project, branch)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, fmt.Errorf("create audit log directory: %w", err)
	}

	// Serialize concurrent audit starts for the same branch.
	folder, err := os.Open(dir)
	if err != nil {
		return nil, fmt.Errorf("open audit log directory: %w", err)
	}
	defer folder.Close()
	if err := syscall.Flock(int(folder.Fd()), syscall.LOCK_EX); err != nil {
		return nil, fmt.Errorf("lock audit log directory: %w", err)
	}

	path := filepath.Join(dir, auditFilename)
	current, held, err := readAudit(path)
	if err != nil {
		return nil, err
	}
	if held {
		return nil, fmt.Errorf("an audit is already running for branch %q (PID %d)", branch, current.PID)
	}

	file, err := os.CreateTemp(dir, ".audit-pid-*")
	if err != nil {
		return nil, fmt.Errorf("create audit activity file: %w", err)
	}
	defer os.Remove(file.Name())
	record := ActiveAudit{PID: os.Getpid(), Project: project, Branch: branch, Log: logPath}
	if err := publishRecord(file, path, record); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

// ListAudits finds locked audit records in the standard execution log tree.
func ListAudits() ([]ActiveAudit, error) {
	entries, err := listAudits()
	if err != nil {
		return nil, err
	}
	audits := make([]ActiveAudit, 0, len(entries))
	for _, entry := range entries {
		audits = append(audits, entry.audit)
	}
	return audits, nil
}

// auditEntry pairs a live audit with the record file it holds.
type auditEntry struct {
	audit ActiveAudit
	path  string
}

func listAudits() ([]auditEntry, error) {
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
	var entries []auditEntry
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if path == root && !errors.Is(walkErr, os.ErrNotExist) {
				return walkErr
			}
			return nil
		}
		if !entry.IsDir() || strings.Count(path[len(root):], string(filepath.Separator)) != 2 {
			return nil
		}
		// The directory layout is logs/project/branch.
		record := filepath.Join(path, auditFilename)
		if audit, held, err := readAudit(record); err == nil && held {
			entries = append(entries, auditEntry{audit: audit, path: record})
		}
		return filepath.SkipDir
	})
	if err != nil {
		return nil, fmt.Errorf("scan execution logs: %w", err)
	}
	slices.SortFunc(entries, func(a, b auditEntry) int { return cmp.Compare(a.audit.PID, b.audit.PID) })
	return entries, nil
}

// StopAudit requests graceful cancellation of the audit reading logPath.
func StopAudit(logPath string) error {
	_, err := requestAuditStop(logPath)
	return err
}

// StopAuditAndWait requests graceful cancellation and blocks until the audit
// exits or the wait timeout elapses.
func StopAuditAndWait(logPath string) error {
	entry, err := requestAuditStop(logPath)
	if err != nil {
		return err
	}
	return waitUnlocked(entry.path, "audit", entry.audit.PID, stopWaitTimeout, stopPollInterval)
}

func requestAuditStop(logPath string) (auditEntry, error) {
	if strings.TrimSpace(logPath) == "" {
		return auditEntry{}, fmt.Errorf("log path must be non-empty")
	}
	absolute, err := filepath.Abs(logPath)
	if err != nil {
		return auditEntry{}, fmt.Errorf("resolve log path: %w", err)
	}
	entries, err := listAudits()
	if err != nil {
		return auditEntry{}, err
	}
	var match auditEntry
	for _, entry := range entries {
		if entry.audit.Log != absolute {
			continue
		}
		if match.audit.PID != 0 {
			return auditEntry{}, fmt.Errorf("multiple active audits for log %q", absolute)
		}
		match = entry
	}
	if match.audit.PID == 0 {
		return auditEntry{}, fmt.Errorf("no active audit for log %q", absolute)
	}
	if match.audit.PID > math.MaxInt32 {
		return auditEntry{}, fmt.Errorf("invalid audit PID %d", match.audit.PID)
	}
	if err := syscall.Kill(match.audit.PID, syscall.SIGTERM); err != nil {
		return auditEntry{}, fmt.Errorf("request audit stop for PID %d: %w", match.audit.PID, err)
	}
	return match, nil
}

// auditDirectory returns the branch log folder that holds audit.pid.
func auditDirectory(project, branch string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	root, projectName, err := projectLogPath(home, project)
	if err != nil {
		return "", err
	}
	branchName := sanitizeBranch(branch)
	if branchName == "." || branchName == ".." {
		return "", fmt.Errorf("invalid branch directory %q", branchName)
	}
	return filepath.Join(root, projectName, branchName), nil
}

// readAudit reports the audit record at path when its holder is still alive.
func readAudit(path string) (ActiveAudit, bool, error) {
	file, err := openActiveFile(path)
	if err != nil || file == nil {
		return ActiveAudit{}, false, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 64*1024))
	if err != nil {
		return ActiveAudit{}, false, fmt.Errorf("read audit record: %w", err)
	}
	var audit ActiveAudit
	if err := json.Unmarshal(data, &audit); err != nil || audit.PID <= 0 {
		return ActiveAudit{}, false, fmt.Errorf("invalid audit record %q", path)
	}
	return audit, true, nil
}
