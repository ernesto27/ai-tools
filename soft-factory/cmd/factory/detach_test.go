package main

import (
	"fmt"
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
		{"start with GitHub issue", workflowOptions{GitHubIssueURL: "https://github.com/acme/tool/issues/42"},
			[]string{"--github-issue=https://github.com/acme/tool/issues/42"}},
		{"continue with GitHub issue", workflowOptions{Continue: true, GitHubIssueURL: "https://github.com/acme/tool/issues/42"},
			[]string{"continue", "--github-issue=https://github.com/acme/tool/issues/42"}},
		{"start no verification", workflowOptions{NoVerification: true}, []string{"--no-verification"}},
		{"continue no verification", workflowOptions{Continue: true, NoVerification: true}, []string{"continue", "--no-verification"}},
		{"resume no verification", workflowOptions{Continue: true, ResumePath: "/tmp/old run", NoVerification: true},
			[]string{"resume", "/tmp/old run", "--no-verification"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := detachedArgs(tt.opts); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("detachedArgs() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDetachedArgsRoundTripNoVerification(t *testing.T) {
	resumePath := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(resumePath, executionlog.StageStatusFilename), []byte("codeReview,FAILED\n"), 0600))
	for _, tt := range []struct {
		name string
		opts workflowOptions
	}{
		{"start", workflowOptions{}},
		{"continue", workflowOptions{Continue: true}},
		{"resume", workflowOptions{Continue: true, ResumePath: resumePath}},
	} {
		for _, enabled := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/%t", tt.name, enabled), func(t *testing.T) {
				opts := tt.opts
				opts.NoVerification = enabled
				var got workflowOptions
				cmd := newRootCmd(func(parsed workflowOptions) error {
					got = parsed
					return nil
				})
				cmd.SetArgs(detachedArgs(opts))
				require.NoError(t, cmd.Execute())
				require.Equal(t, enabled, got.NoVerification)
				require.Equal(t, opts.Continue, got.Continue)
				require.Equal(t, opts.ResumePath, got.ResumePath)
			})
		}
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
