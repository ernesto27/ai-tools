package executionlog

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
