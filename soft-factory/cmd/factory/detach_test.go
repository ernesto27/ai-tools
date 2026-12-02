package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"

	"soft-factory/internal/executionlog"
)

func TestDetachedArgs(t *testing.T) {
	for _, tt := range []struct {
		name string
		opts workflowOptions
		want []string
	}{
		{"start", workflowOptions{ConfigPath: "x y.json", TaskFile: "task file.txt", Images: []string{"a,b.png", "--detach"}},
			[]string{"--config=x y.json", "--file=task file.txt", "--image=a,b.png", "--image=--detach"}},
		{"continue", workflowOptions{Continue: true, JiraURL: "https://example.test/browse/TEST-1"},
			[]string{"continue", "--jira=https://example.test/browse/TEST-1"}},
		{"resume", workflowOptions{Continue: true, ResumePath: "/tmp/old run"},
			[]string{"resume", "/tmp/old run"}},
		{"resume with trello", workflowOptions{Continue: true, ResumePath: "/tmp/old run", TrelloURL: "https://trello.com/c/Ab12Cd34/fix-login"},
			[]string{"resume", "/tmp/old run", "--trello=https://trello.com/c/Ab12Cd34/fix-login"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := detachedArgs(tt.opts); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("detachedArgs() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestActiveStage(t *testing.T) {
	for _, tt := range []struct {
		name, record, stage, status string
	}{
		{"empty", "", "RUNNING", "PENDING"},
		{"malformed", "codeReview\n", "RUNNING", "PENDING"},
		{"unknown status", "codeReview,UNRECOGNIZED\n", "RUNNING", "PENDING"},
		{"finished implementation", "implementation,SUCCEEDED\n", "IMPLEMENTATION", "SUCCEEDED"},
		{"finished review", "codeReview,SUCCEEDED\n", "CODEREVIEW", "SUCCEEDED"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, executionlog.StageStatusFilename), []byte(tt.record), 0600))
			stage, status := activeStage(dir)
			require.Equal(t, tt.stage, stage)
			require.Equal(t, tt.status, status)
		})
	}
}
