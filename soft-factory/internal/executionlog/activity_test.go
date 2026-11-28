package executionlog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestListActiveFromRunLogs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(t.TempDir())
	root, err := logsRoot(home)
	if err != nil {
		t.Fatal(err)
	}
	requireRuns := func(want int) []ActiveRun {
		t.Helper()
		runs, err := ListActive()
		if err != nil || len(runs) != want {
			t.Fatalf("ListActive() = %v, %v; want %d runs", runs, err, want)
		}
		return runs
	}
	requireRuns(0)

	dir := filepath.Join(root, "project", "branch", "run")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, activityFilename)
	if err := os.WriteFile(path, []byte("123\n/previous/project"), 0600); err != nil {
		t.Fatal(err)
	}
	requireRuns(0)

	legacy, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = legacy.Close() })
	if err := syscall.Flock(int(legacy.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	if got := requireRuns(1)[0]; got != (ActiveRun{PID: 123, Project: "/previous/project", LogDir: dir}) {
		t.Fatalf("legacy run = %+v", got)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}

	const branch = "feature/login"
	lease, err := TrackActive(dir, branch)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lease.Close() })
	project, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	project, err = filepath.EvalSymlinks(project)
	if err != nil {
		t.Fatal(err)
	}
	want := ActiveRun{PID: os.Getpid(), Project: project, Branch: branch, LogDir: dir}
	if got := requireRuns(1)[0]; got != want {
		t.Fatalf("active run = %+v; want %+v", got, want)
	}
	if duplicate, err := TrackActive(dir, branch); err == nil {
		duplicate.Close()
		t.Fatal("replaced an active marker")
	}
	if err := lease.Close(); err != nil {
		t.Fatal(err)
	}
	requireRuns(0)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved ActiveRun
	want.LogDir = ""
	if err := json.Unmarshal(data, &saved); err != nil || saved != want {
		t.Fatalf("inactive PID file = %+v, %v; want %+v", saved, err, want)
	}
}
