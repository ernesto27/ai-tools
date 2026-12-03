package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"soft-factory/internal/config"
	"soft-factory/internal/executionlog"
)

func TestResumeStartingStage(t *testing.T) {
	const card = "https://trello.com/c/Ab12Cd34/fix-login"
	for _, tc := range []struct {
		status string
		want   config.Stage
	}{
		{"FAILED", config.StageCodeReview},
		{"RUNNING", config.StageCodeReview},
		{"SUCCEEDED", config.StageSecurityReview},
	} {
		t.Run(tc.status, func(t *testing.T) {
			path := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(path, executionlog.StageStatusFilename), []byte("codeReview,"+tc.status+"\n"), 0600))
			called := false
			cmd := newRootCmd(func(opts workflowOptions) error {
				called = true
				assert.Equal(t, tc.want, opts.StartStage)
				assert.Equal(t, path, opts.ResumePath)
				assert.True(t, opts.Continue)
				assert.Equal(t, card, opts.TrelloURL)
				return nil
			})
			cmd.SetArgs([]string{"resume", path, "--trello", card})
			require.NoError(t, cmd.Execute())
			require.True(t, called)
		})
	}
}

func TestResumeNoVerification(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want bool
	}{
		{nil, false},
		{[]string{"--no-verification"}, true},
		{[]string{"--no-verification=false"}, false},
	} {
		t.Run(fmt.Sprint(tc.args), func(t *testing.T) {
			path := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(path, executionlog.StageStatusFilename), []byte("codeReview,FAILED\n"), 0600))
			called := false
			cmd := newRootCmd(func(opts workflowOptions) error {
				called = true
				assert.Equal(t, tc.want, opts.NoVerification)
				assert.Equal(t, path, opts.ResumePath)
				return nil
			})
			cmd.SetArgs(append([]string{"resume", path}, tc.args...))
			require.NoError(t, cmd.Execute())
			require.True(t, called)
		})
	}
}
