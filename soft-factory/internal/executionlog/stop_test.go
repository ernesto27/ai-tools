package executionlog

import (
	"math"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

const stopHelperEnv = "SOFT_FACTORY_STOP_HELPER_LOG_DIR"

// TestStopHelperProcess holds a workflow activity lock until it receives SIGTERM.
func TestStopHelperProcess(t *testing.T) {
	dir := os.Getenv(stopHelperEnv)
	if dir == "" {
		t.Skip("helper process only")
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM)
	file, err := TrackActive(dir, "feature/login")
	if err != nil {
		os.Exit(2)
	}
	<-signals
	time.Sleep(100 * time.Millisecond) // Simulate graceful shutdown work.
	file.Close()
	os.Exit(0)
}

func TestStopActiveRejectsAmbiguousMatch(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	project, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root, err := logsRoot(home)
	if err != nil {
		t.Fatal(err)
	}
	const branch = "feature/login"
	for idx, name := range []string{"run-1", "run-2"} {
		dir := filepath.Join(root, "project", "feature-login", name)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		file, err := os.CreateTemp(dir, ".test-active-*")
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		run := ActiveRun{PID: math.MaxInt32 - idx, Project: project, Branch: branch}
		if err := publishActivity(file, filepath.Join(dir, activityFilename), run); err != nil {
			t.Fatal(err)
		}
	}
	if err := StopActive(project, branch); err == nil || !strings.Contains(err.Error(), "multiple active workflows") {
		t.Fatalf("StopActive() = %v; want ambiguous match error", err)
	}
}

func trackTestRun(t *testing.T) (ActiveRun, *os.File) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	file, err := TrackActive(dir, "feature/login")
	if err != nil {
		t.Fatal(err)
	}
	return ActiveRun{PID: os.Getpid(), Project: dir, Branch: "feature/login", LogDir: dir}, file
}

func TestWaitInactiveReturnsWhenLockReleased(t *testing.T) {
	run, file := trackTestRun(t)
	timer := time.AfterFunc(50*time.Millisecond, func() { file.Close() })
	defer timer.Stop()

	if err := waitInactive(run, 5*time.Second, 10*time.Millisecond); err != nil {
		t.Fatalf("waitInactive() = %v; want nil after lock release", err)
	}
}

func TestWaitInactiveReturnsWhenActivityFileMissing(t *testing.T) {
	run := ActiveRun{PID: os.Getpid(), LogDir: t.TempDir()}
	if err := waitInactive(run, time.Second, 10*time.Millisecond); err != nil {
		t.Fatalf("waitInactive() = %v; want nil without activity file", err)
	}
}

func TestWaitInactiveTimesOutWhileLockHeld(t *testing.T) {
	run, file := trackTestRun(t)
	defer file.Close()

	err := waitInactive(run, 50*time.Millisecond, 10*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "is still running after 50ms") {
		t.Fatalf("waitInactive() = %v; want still running timeout error", err)
	}
}

func TestStopActiveAndWaitReturnsAfterWorkflowExits(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	project, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root, err := logsRoot(home)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "project", "feature-login", "run-1")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}

	helper := exec.Command(os.Args[0], "-test.run=^TestStopHelperProcess$")
	helper.Dir = project
	helper.Env = append(os.Environ(), stopHelperEnv+"="+dir)
	if err := helper.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- helper.Wait() }()
	defer func() {
		_ = helper.Process.Kill()
	}()

	deadline := time.Now().Add(5 * time.Second)
	for {
		runs, err := ListActive()
		if err != nil {
			t.Fatal(err)
		}
		if len(runs) == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("helper workflow never became active")
		}
		time.Sleep(10 * time.Millisecond)
	}

	if err := StopActiveAndWait(project, "feature/login"); err != nil {
		t.Fatalf("StopActiveAndWait() = %v; want nil", err)
	}
	runs, err := ListActive()
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 0 {
		t.Fatalf("ListActive() = %v; want no active workflows after wait", runs)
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
