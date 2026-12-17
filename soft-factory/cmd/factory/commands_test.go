package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"soft-factory/internal/executionlog"
)

func TestRootCmdRouting(t *testing.T) {
	const issue = "https://a.atlassian.net/browse/X-1"
	const card = "https://trello.com/c/Ab12Cd34/fix-login"
	const ghIssue = "https://github.com/acme/tool/issues/42"
	tests := []struct {
		name    string
		args    []string
		want    workflowOptions
		wantRun bool
		wantErr bool
	}{
		{name: "run with GitHub issue", args: []string{"--github-issue", ghIssue}, want: workflowOptions{GitHubIssueURL: ghIssue}, wantRun: true},
		{name: "trim GitHub issue", args: []string{"--github-issue", " " + ghIssue + " "}, want: workflowOptions{GitHubIssueURL: ghIssue}, wantRun: true},
		{name: "continue with GitHub issue", args: []string{"continue", "--github-issue", ghIssue}, want: workflowOptions{Continue: true, GitHubIssueURL: ghIssue}, wantRun: true},
		{name: "blank GitHub issue", args: []string{"--github-issue", " "}, wantErr: true},
		{name: "GitHub issue with file", args: []string{"--github-issue", ghIssue, "--file", "task.txt"}, wantErr: true},
		{name: "GitHub issue with Jira", args: []string{"--github-issue", ghIssue, "--jira", issue}, wantErr: true},
		{name: "GitHub issue with Trello", args: []string{"continue", "--github-issue", ghIssue, "--trello", card}, wantErr: true},
		{name: "GitHub issue flag on resume", args: []string{"resume", ".", "--github-issue", ghIssue}, wantErr: true},
		{name: "GitHub issue flag on stage", args: []string{"stage", "implementation", "--project", ".", "--branch", "main", "--github-issue", ghIssue}, wantErr: true},
		{name: "GitHub issue flag on scheduled tasks", args: []string{"scheduled-task", "--github-issue", ghIssue}, wantErr: true},
		{name: "full workflow", args: nil, want: workflowOptions{}, wantRun: true},
		{name: "full workflow with task file", args: []string{"--file", "cron task.txt"}, want: workflowOptions{TaskFile: "cron task.txt"}, wantRun: true},
		{name: "full workflow with two task sources", args: []string{"--file", "task.txt", "--jira", issue}, wantErr: true},
		{name: "full workflow with trello", args: []string{"--trello", card}, want: workflowOptions{TrelloURL: card}, wantRun: true},
		{name: "trello with local task", args: []string{"--trello", card, "--file", "task.txt"}, wantErr: true},
		{name: "continue", args: []string{"continue"}, want: workflowOptions{Continue: true}, wantRun: true},
		{name: "continue with jira", args: []string{"continue", "--jira", issue}, want: workflowOptions{Continue: true, JiraURL: issue}, wantRun: true},
		{name: "continue with trello", args: []string{"continue", "--trello", card}, want: workflowOptions{Continue: true, TrelloURL: card}, wantRun: true},
		{name: "trello with jira", args: []string{"continue", "--trello", card, "--jira", issue}, wantErr: true},
		{name: "continue removed branch flag", args: []string{"continue", "--branch", " "}, wantErr: true},
		{name: "long config", args: []string{"--config", "x.json"}, want: workflowOptions{ConfigPath: "x.json"}, wantRun: true},
		{name: "short config", args: []string{"-c", "x.json"}, want: workflowOptions{ConfigPath: "x.json"}, wantRun: true},
		{name: "continue with config", args: []string{"continue", "-c", "x.json"}, want: workflowOptions{Continue: true, ConfigPath: "x.json"}, wantRun: true},
		{name: "empty config", args: []string{"--config", " "}, wantErr: true},
		{name: "empty jira", args: []string{"--jira", ""}, wantErr: true},
		{name: "blank trello", args: []string{"--trello", " "}, wantErr: true},
		{name: "unknown command", args: []string{"extra"}, wantErr: true},
		{name: "removed review command", args: []string{"review"}, wantErr: true},
		{name: "no verification", args: []string{"--no-verification"}, want: workflowOptions{NoVerification: true}, wantRun: true},
		{name: "explicit false no verification", args: []string{"--no-verification=false"}, want: workflowOptions{}, wantRun: true},
		{name: "continue no verification", args: []string{"continue", "--no-verification"}, want: workflowOptions{Continue: true, NoVerification: true}, wantRun: true},
		{name: "continue explicit false no verification", args: []string{"continue", "--no-verification=false"}, want: workflowOptions{Continue: true}, wantRun: true},
		{name: "audit rejects no verification", args: []string{"audit", "--log", "run.log", "--no-verification"}, wantErr: true},
		{name: "help", args: []string{"--help"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got workflowOptions
			ran := false
			cmd := newRootCmd(func(opts workflowOptions) error {
				ran = true
				got = opts
				return nil
			})
			cmd.SetArgs(tt.args)
			cmd.SetOut(io.Discard)
			cmd.SetErr(io.Discard)

			err := cmd.Execute()
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, tt.wantRun, ran)
			if ran {
				assert.Equal(t, tt.want, got)
			}
		})
	}
}

func TestImageFlagRouting(t *testing.T) {
	const issue = "https://a.atlassian.net/browse/X-1"
	for _, mode := range []string{"default", "continue"} {
		t.Run(mode, func(t *testing.T) {
			for _, tt := range []struct {
				name    string
				images  []string
				wantErr bool
			}{
				{"jira and repeated images", []string{"--image", "a,b.png", "--image", " c d.png "}, false},
				{"empty image", []string{"--image="}, true},
				{"blank image after valid image", []string{"--image", "a.png", "--image", " \t"}, true},
			} {
				t.Run(tt.name, func(t *testing.T) {
					args := []string{"--jira", issue}
					if mode == "continue" {
						args = append(args, mode)
					}
					called := false
					cmd := newRootCmd(func(opts workflowOptions) error {
						called = true
						require.Equal(t, issue, opts.JiraURL)
						require.Equal(t, mode == "continue", opts.Continue)
						return nil
					})
					var output bytes.Buffer
					cmd.SetOut(&output)
					cmd.SetErr(&output)
					cmd.SetArgs(append(args, tt.images...))
					if tt.wantErr {
						require.EqualError(t, cmd.Execute(), "--image requires a non-empty file path")
					} else {
						require.NoError(t, cmd.Execute())
					}
					require.Equal(t, !tt.wantErr, called)
					require.Empty(t, output.String())
				})
			}
		})
	}
	cmd := newRootCmd(func(workflowOptions) error {
		t.Fatal("recovery must not accept --image")
		return nil
	})
	cmd.SetArgs([]string{"resume", "saved-run", "--image", "a.png"})
	require.EqualError(t, cmd.Execute(), "unknown flag: --image")
}

func TestHelpShowsConfigFlags(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"continue", "--help"}, {"resume", "--help"}, {"audit", "--help"}, {"stage", "--help"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var output bytes.Buffer
			cmd := newRootCmd(func(workflowOptions) error {
				require.FailNow(t, "help invoked the workflow")
				return nil
			})
			cmd.SetArgs(args)
			cmd.SetOut(&output)
			cmd.SetErr(io.Discard)
			require.NoError(t, cmd.Execute())
			require.Contains(t, output.String(), "-c, --config")
			require.Contains(t, output.String(), factoryConfigFile)
		})
	}
}

func TestHelpShowsNoVerificationFlag(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"continue", "--help"}, {"resume", "--help"}, {"stage", "--help"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var output bytes.Buffer
			cmd := newRootCmd(func(workflowOptions) error {
				require.FailNow(t, "help invoked the workflow")
				return nil
			})
			cmd.SetArgs(args)
			cmd.SetOut(&output)
			cmd.SetErr(io.Discard)
			require.NoError(t, cmd.Execute())
			require.Contains(t, output.String(), "--no-verification")
			require.Contains(t, output.String(), "Skip automatic Agent Sandbox verification instructions.")
		})
	}
}

func TestAuditLoadsCustomConfig(t *testing.T) {
	t.Chdir(t.TempDir())
	cmd := newRootCmd(func(workflowOptions) error {
		require.FailNow(t, "audit invoked the workflow")
		return nil
	})
	cmd.SetArgs([]string{"audit", "--log", "run.log", "--config", "absent.json"})
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)

	err := cmd.Execute()
	require.ErrorIs(t, err, os.ErrNotExist)
	require.ErrorContains(t, err, "absent.json")
}

func TestVersionFlags(t *testing.T) {
	const releaseTag = "software-factory-v9.8.7"
	for _, flag := range []string{"-v", "--version"} {
		t.Run(flag, func(t *testing.T) {
			var output bytes.Buffer
			ran := false
			cmd := newRootCmd(func(workflowOptions) error {
				ran = true
				return nil
			})
			cmd.Version = releaseTag
			cmd.SetArgs([]string{flag})
			cmd.SetOut(&output)
			cmd.SetErr(io.Discard)

			require.NoError(t, cmd.Execute())
			assert.False(t, ran)

			got, want := output.String(), releaseTag+"\n"
			assert.Equal(t, want, got)
		})
	}
}

func TestDetachedAuditArgs(t *testing.T) {
	require.Equal(t, []string{"audit", "--log=/l/run.log"}, detachedAuditArgs("/l/run.log", ""))
	require.Equal(t, []string{"audit", "--log=/l/run.log", "--config=alt.json"}, detachedAuditArgs("/l/run.log", "alt.json"))
}

func TestAuditSubcommands(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	project := t.TempDir()
	tests := []struct {
		name    string
		args    []string
		wantOut string
		wantErr string
	}{
		{name: "detach rejects relative log", args: []string{"audit", "--log", "run.log", "--detach"}, wantErr: "absolute log path"},
		{name: "stop requires log", args: []string{"audit", "stop"}, wantErr: "log"},
		{name: "stop without audit", args: []string{"audit", "stop", "--log", filepath.Join(project, "run.log")}, wantErr: "no active audit"},
		{name: "ps without audits", args: []string{"audit", "ps"}, wantOut: "No active audits.\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var output bytes.Buffer
			cmd := newRootCmd(func(workflowOptions) error {
				require.FailNow(t, "audit invoked the workflow")
				return nil
			})
			cmd.SetArgs(tt.args)
			cmd.SetOut(&output)
			cmd.SetErr(io.Discard)
			err := cmd.Execute()
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.wantOut, output.String())
		})
	}
}

func TestProcessesJSON(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	project, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	t.Chdir(project)

	run := func(args ...string) string {
		t.Helper()
		var output bytes.Buffer
		cmd := newRootCmd(func(workflowOptions) error {
			require.FailNow(t, "ps invoked the workflow")
			return nil
		})
		cmd.SetArgs(args)
		cmd.SetOut(&output)
		cmd.SetErr(io.Discard)
		require.NoError(t, cmd.Execute())
		return output.String()
	}

	require.Equal(t, "[]\n", run("ps", "--json"))
	require.Equal(t, "[]\n", run("audit", "ps", "--json"))

	dir := filepath.Join(home, ".config", "software-factory", "logs", "project", "branch", "run")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	lease, err := executionlog.TrackActive(dir, "feature/login")
	require.NoError(t, err)
	t.Cleanup(func() { _ = lease.Close() })

	var runs []map[string]any
	require.NoError(t, json.Unmarshal([]byte(run("ps", "--json")), &runs))
	require.Equal(t, []map[string]any{{
		"pid": float64(os.Getpid()), "project": project, "branch": "feature/login",
	}}, runs)

	audit, err := executionlog.TrackAudit("feature/login", "/logs/run.log")
	require.NoError(t, err)
	t.Cleanup(func() { _ = audit.Close() })

	var audits []map[string]any
	require.NoError(t, json.Unmarshal([]byte(run("audit", "ps", "--json")), &audits))
	require.Equal(t, []map[string]any{{
		"pid": float64(os.Getpid()), "project": project, "branch": "feature/login", "log": "/logs/run.log",
	}}, audits)
}
