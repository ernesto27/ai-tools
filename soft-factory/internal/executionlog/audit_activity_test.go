package executionlog

import (
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

const auditHelperEnv = "SOFT_FACTORY_AUDIT_HELPER_LOG"

// TestAuditHelperProcess holds an audit lock until it receives SIGTERM.
func TestAuditHelperProcess(t *testing.T) {
	logPath := os.Getenv(auditHelperEnv)
	if logPath == "" {
		t.Skip("helper process only")
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM)
	file, err := TrackAudit("feature/login", logPath)
	if err != nil {
		os.Exit(2)
	}
	<-signals
	time.Sleep(100 * time.Millisecond) // Simulate sandbox shutdown.
	file.Close()
	os.Exit(0)
}

func auditTestProject(t *testing.T) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	project, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(project)
	return project
}

func TestAuditDirectorySanitizesBranch(t *testing.T) {
	project := auditTestProject(t)
	dir, err := auditDirectory(project, "feature/login")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(dir) != "feature-login" {
		t.Fatalf("auditDirectory() = %q; want branch folder feature-login", dir)
	}
	for _, branch := range []string{".", ".."} {
		if _, err := auditDirectory(project, branch); err == nil {
			t.Fatalf("auditDirectory(%q) = nil error; want invalid branch", branch)
		}
	}
}

func TestTrackAuditAllowsOneAuditPerBranch(t *testing.T) {
	auditTestProject(t)
	first, err := TrackAudit("feature/login", "/logs/a.log")
	if err != nil {
		t.Fatal(err)
	}
	_, err = TrackAudit("feature/login", "/logs/b.log")
	want := "an audit is already running for branch \"feature/login\""
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("second TrackAudit() = %v; want %q", err, want)
	}
	other, err := TrackAudit("main", "/logs/c.log")
	if err != nil {
		t.Fatalf("TrackAudit(main) = %v; want independent branch lock", err)
	}
	other.Close()
	first.Close()
	again, err := TrackAudit("feature/login", "/logs/b.log")
	if err != nil {
		t.Fatalf("TrackAudit() after release = %v; want nil", err)
	}
	again.Close()
}

func TestTrackAuditRejectsEmptyBranch(t *testing.T) {
	auditTestProject(t)
	if _, err := TrackAudit(" ", "/logs/a.log"); err == nil {
		t.Fatal("TrackAudit() = nil error; want branch required")
	}
}

func TestListAuditsReportsOnlyLockedRecords(t *testing.T) {
	project := auditTestProject(t)
	held, err := TrackAudit("feature/login", "/logs/a.log")
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	stale, err := TrackAudit("main", "/logs/b.log")
	if err != nil {
		t.Fatal(err)
	}
	stale.Close() // Leaves an unlocked audit.pid behind.

	audits, err := ListAudits()
	if err != nil {
		t.Fatal(err)
	}
	want := ActiveAudit{PID: os.Getpid(), Project: project, Branch: "feature/login", Log: "/logs/a.log"}
	if len(audits) != 1 || audits[0] != want {
		t.Fatalf("ListAudits() = %+v; want [%+v]", audits, want)
	}
}

func TestAuditLockIsInvisibleToWorkflowCommands(t *testing.T) {
	project := auditTestProject(t)
	held, err := TrackAudit("feature/login", "/logs/a.log")
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	if runs, err := ListActive(); err != nil || len(runs) != 0 {
		t.Fatalf("ListActive() = %v, %v; want no workflows", runs, err)
	}
	if err := StopActive(project, "feature/login"); err == nil || !strings.Contains(err.Error(), "no active workflow") {
		t.Fatalf("StopActive() = %v; want no active workflow", err)
	}
}

func TestStopAuditErrors(t *testing.T) {
	auditTestProject(t)
	for _, branch := range []string{"feature/x", "main"} {
		held, err := TrackAudit(branch, "/logs/shared.log")
		if err != nil {
			t.Fatal(err)
		}
		defer held.Close()
	}
	tests := []struct {
		name, log, want string
	}{
		{"empty log", " ", "must be non-empty"},
		{"no audit", "/logs/other.log", "no active audit for log \"/logs/other.log\""},
		{"ambiguous log", "/logs/shared.log", "multiple active audits"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := StopAudit(tt.log); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("StopAudit() = %v; want %q", err, tt.want)
			}
		})
	}
}

func TestStopAuditAndWaitReturnsAfterAuditExits(t *testing.T) {
	project := auditTestProject(t)
	helper := exec.Command(os.Args[0], "-test.run=^TestAuditHelperProcess$")
	helper.Dir = project
	helper.Env = append(os.Environ(), auditHelperEnv+"=/logs/a.log")
	if err := helper.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- helper.Wait() }()
	defer func() { _ = helper.Process.Kill() }()

	deadline := time.Now().Add(5 * time.Second)
	for {
		audits, err := ListAudits()
		if err != nil {
			t.Fatal(err)
		}
		if len(audits) == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("helper audit never became active")
		}
		time.Sleep(10 * time.Millisecond)
	}

	if err := StopAuditAndWait("/logs/a.log"); err != nil {
		t.Fatalf("StopAuditAndWait() = %v; want nil", err)
	}
	if audits, err := ListAudits(); err != nil || len(audits) != 0 {
		t.Fatalf("ListAudits() = %v, %v; want none after wait", audits, err)
	}
	select {
	case err := <-exited:
		if err != nil {
			t.Fatalf("helper exit = %v; want graceful exit", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("helper process did not exit")
	}
}
