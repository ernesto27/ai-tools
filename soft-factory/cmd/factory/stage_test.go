package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"soft-factory/internal/config"
)

func TestStageCmdRouting(t *testing.T) {
	const issue = "https://a.atlassian.net/browse/X-1"
	base := []string{"--project", "/work/app", "--branch", "feature-x"}
	stageOptions := func(stage config.Stage) workflowOptions {
		return workflowOptions{Stage: stage, Project: "/work/app", Branch: "feature-x", Continue: true}
	}
	for _, stage := range config.Stages {
		t.Run(string(stage), func(t *testing.T) {
			got, ran, err := executeStage(append([]string{"stage", string(stage)}, base...))
			require.NoError(t, err)
			require.True(t, ran)
			assert.Equal(t, stageOptions(stage), got)
		})
	}

	withFlags := stageOptions(config.StageImplementation)
	withFlags.ConfigPath, withFlags.JiraURL, withFlags.NoVerification = "x.json", issue, true
	withFlags.Images = []string{"a.png", "b.png"}
	got, ran, err := executeStage(append([]string{"stage", "implementation", "-c", "x.json", "--jira", issue,
		"--no-verification", "--image", "a.png", "--image", "b.png"}, base...))
	require.NoError(t, err)
	require.True(t, ran)
	assert.Equal(t, withFlags, got)
}

func TestStageCmdErrors(t *testing.T) {
	const issue = "https://a.atlassian.net/browse/X-1"
	const card = "https://trello.com/c/Ab12Cd34/fix-login"
	base := []string{"--project", "/work/app", "--branch", "feature-x"}
	for _, tt := range []struct {
		name, want string
		args       []string
	}{
		{"unknown stage", `unknown stage "review"; valid stages: implementation, codeReview, securityReview, riskClassification, reviewChanges`,
			append([]string{"stage", "review"}, base...)},
		{"stage names are case-sensitive", `unknown stage "codereview"; valid stages: implementation, codeReview, securityReview, riskClassification, reviewChanges`,
			append([]string{"stage", "codereview"}, base...)},
		{"missing stage", "accepts 1 arg(s), received 0", append([]string{"stage"}, base...)},
		{"two stages", "accepts 1 arg(s), received 2", append([]string{"stage", "codeReview", "securityReview"}, base...)},
		{"missing project", `required flag(s) "project" not set`, []string{"stage", "codeReview", "--branch", "feature-x"}},
		{"missing branch", `required flag(s) "branch" not set`, []string{"stage", "codeReview", "--project", "/work/app"}},
		{"blank project", "--project requires a non-empty directory", []string{"stage", "codeReview", "--project", " ", "--branch", "feature-x"}},
		{"blank branch", "--branch requires a non-empty branch name", []string{"stage", "codeReview", "--project", "/work/app", "--branch", " "}},
		{"image outside implementation", "--image is only supported for the implementation stage",
			append([]string{"stage", "codeReview", "--image", "a.png"}, base...)},
		{"empty image", "--image requires a non-empty file path", append([]string{"stage", "implementation", "--image="}, base...)},
		{"jira with trello", "--jira and --trello are mutually exclusive",
			append([]string{"stage", "codeReview", "--jira", issue, "--trello", card}, base...)},
		{"blank config", "--config requires a non-empty file path", append([]string{"stage", "codeReview", "--config", " "}, base...)},
		{"no file flag", "unknown flag: --file", append([]string{"stage", "codeReview", "--file", "task.txt"}, base...)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, ran, err := executeStage(tt.args)
			require.EqualError(t, err, tt.want)
			require.False(t, ran)
		})
	}
}

func TestStageHelp(t *testing.T) {
	var output bytes.Buffer
	cmd := newRootCmd(func(workflowOptions) error {
		require.FailNow(t, "help invoked the workflow")
		return nil
	})
	cmd.SetArgs([]string{"stage", "--help"})
	cmd.SetOut(&output)
	cmd.SetErr(io.Discard)
	require.NoError(t, cmd.Execute())
	help := output.String()
	for _, want := range []string{
		"stage <name> --project <dir> --branch <name>",
		"implementation, codeReview, securityReview, riskClassification, reviewChanges",
		"--project string", "--branch string", "-c, --config", "--detach", "--no-verification", "--image",
	} {
		require.Contains(t, help, want)
	}

	output.Reset()
	cmd.SetArgs([]string{"--help"})
	require.NoError(t, cmd.Execute())
	require.Contains(t, output.String(), "stage ")
}

func TestStageDetachedArgs(t *testing.T) {
	opts := workflowOptions{Stage: config.StageCodeReview, Project: "/work/my app", Branch: "feature x", Continue: true,
		ConfigPath: "x.json", NoVerification: true}
	want := []string{"stage", "codeReview", "--project=/work/my app", "--branch=feature x", "--config=x.json", "--no-verification"}
	if got := detachedArgs(opts); !reflect.DeepEqual(got, want) {
		t.Fatalf("detachedArgs() = %q, want %q", got, want)
	}

	opts = workflowOptions{Stage: config.StageImplementation, Project: "/work/app", Branch: "b", Continue: true, Images: []string{"a.png"}}
	got, ran, err := executeStage(detachedArgs(opts))
	require.NoError(t, err)
	require.True(t, ran)
	require.Equal(t, opts, got)
}

func TestStageWorkflowRunsOnlySelectedStageInProject(t *testing.T) {
	if testing.Short() {
		t.Skip("runs Git and a controlled Agent Sandbox subprocess")
	}
	t.Setenv("HOME", t.TempDir())
	project := t.TempDir()
	git := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = project
		output, err := cmd.CombinedOutput()
		require.NoError(t, err, "%s", output)
	}
	git("init", "-q", "-b", "main")
	git("-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false",
		"commit", "--allow-empty", "-qm", "initial")
	require.NoError(t, os.WriteFile(filepath.Join(project, "task.txt"), []byte("Stage task"), 0600))
	// Stages run on an existing branch worktree, as created by an earlier workflow.
	git("worktree", "add", "-q", "-b", "feature-x", filepath.Join(t.TempDir(), "feature-x"))

	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	const fakeSandbox = `#!/bin/sh
printf '%s %s\n' "$1" "$(pwd -P)" >> "$SOFT_FACTORY_TEST_CAPTURE"
while [ "$#" -gt 0 ]; do
  if [ "$1" = -f ]; then cat "$2" >> "$SOFT_FACTORY_TEST_CAPTURE.prompt"; fi
  shift
done
exit 23
`
	require.NoError(t, os.WriteFile(filepath.Join(bin, "agent-sandbox"), []byte(fakeSandbox), 0700))
	wantProject, err := filepath.EvalSymlinks(project)
	require.NoError(t, err)

	for _, tt := range []struct {
		name, config string
		stage        config.Stage
		wantErr      string
		wantCalls    []string
		wantPrompt   string
	}{
		{"code review only", `{"agentSandbox":{"run":{"filePrompt":["task.txt"]}}}`, config.StageCodeReview, "",
			[]string{"resume " + wantProject}, ""},
		// Without reviews in the same call, risk classification states that no review evidence exists.
		{"risk classification only", `{"agentSandbox":{"run":{"filePrompt":["task.txt"]}}}`, config.StageRiskClassification, "",
			[]string{"resume " + wantProject}, "No review reports are available for this run."},
		{"disabled stage still runs", `{"agentSandbox":{"run":{"filePrompt":["task.txt"]}},"stages":{"codeReview":{"disabled":true}}}`,
			config.StageCodeReview, "", []string{"resume " + wantProject}, ""},
		{"disabled risk classification still runs", `{"agentSandbox":{"run":{"filePrompt":["task.txt"]}},"stages":{"riskClassification":{"disabled":true}}}`,
			config.StageRiskClassification, "", []string{"resume " + wantProject}, ""},
		{"disabled review changes still runs", `{"agentSandbox":{"run":{"filePrompt":["task.txt"]}},"stages":{"reviewChanges":{"disabled":true}}}`,
			config.StageReviewChanges, "", []string{"resume " + wantProject}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			capture := filepath.Join(t.TempDir(), "calls")
			t.Setenv("SOFT_FACTORY_TEST_CAPTURE", capture)
			require.NoError(t, os.WriteFile(filepath.Join(project, factoryConfigFile), []byte(tt.config), 0600))

			err := runWorkflow(workflowOptions{Stage: tt.stage, Project: project, Branch: "feature-x", Continue: true})
			if tt.wantErr != "" {
				require.EqualError(t, err, tt.wantErr)
			} else {
				var exitErr *exec.ExitError
				require.ErrorAs(t, err, &exitErr)
				require.Equal(t, 23, exitErr.ExitCode())
			}

			calls, readErr := os.ReadFile(capture)
			if tt.wantCalls == nil {
				require.ErrorIs(t, readErr, os.ErrNotExist)
				return
			}
			require.NoError(t, readErr)
			require.Equal(t, tt.wantCalls, strings.Split(strings.TrimSpace(string(calls)), "\n"))
			if tt.wantPrompt != "" {
				prompt, err := os.ReadFile(capture + ".prompt")
				require.NoError(t, err)
				require.Contains(t, string(prompt), tt.wantPrompt)
			}
		})
	}

	t.Run("missing project", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "absent")
		err := runWorkflow(workflowOptions{Stage: config.StageCodeReview, Project: missing, Branch: "feature-x", Continue: true})
		require.ErrorIs(t, err, os.ErrNotExist)
		require.ErrorContains(t, err, "change to project directory")
	})
}

func executeStage(args []string) (workflowOptions, bool, error) {
	var got workflowOptions
	ran := false
	cmd := newRootCmd(func(opts workflowOptions) error {
		ran = true
		got = opts
		return nil
	})
	cmd.SetArgs(args)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	err := cmd.Execute()
	return got, ran, err
}
