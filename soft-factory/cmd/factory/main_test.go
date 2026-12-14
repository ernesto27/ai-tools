package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"soft-factory/internal/config"
	"soft-factory/internal/executionlog"
	"soft-factory/internal/sandbox"
)

func TestWorkflowTaskFileAndGeneratedBranch(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("HOME", t.TempDir())
	output, err := exec.Command("git", "init", "-q").CombinedOutput()
	require.NoError(t, err, "%s", output)
	output, err = exec.Command("git", "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", "initial").CombinedOutput()
	require.NoError(t, err, "%s", output)

	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	const fakeSandbox = `#!/bin/sh
set -e
while [ "$#" -gt 0 ]; do
  case "$1" in
    -f) cat "$2" > "$SOFT_FACTORY_TEST_CAPTURE/prompt"; shift ;;
    --branch) printf '%s\n' "$2" > "$SOFT_FACTORY_TEST_CAPTURE/branch"; shift ;;
  esac
  shift
done
exit 23
`
	require.NoError(t, os.WriteFile(filepath.Join(bin, "agent-sandbox"), []byte(fakeSandbox), 0700))
	const taskFile = "cron task.txt"
	const overrideText = "Scheduled task prompt"
	const defaultText = "Default task prompt"
	require.NoError(t, os.WriteFile(taskFile, []byte(overrideText), 0600))
	require.NoError(t, os.WriteFile("default.txt", []byte(defaultText), 0600))

	branches := make(map[string]string)
	for _, tt := range []struct {
		name, config string
	}{
		{"configured prompt", `{"agentSandbox":{"run":{"branch":"test-cron","filePrompt":["default.txt"]}}}`},
		{"missing run section", `{"agentSandbox":{"branch":"test-cron"}}`},
		{"no configured branch", `{"agentSandbox":{}}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			capture := t.TempDir()
			t.Setenv("SOFT_FACTORY_TEST_CAPTURE", capture)
			require.NoError(t, os.WriteFile(factoryConfigFile, []byte(tt.config), 0600))
			err := runWorkflow(workflowOptions{TaskFile: taskFile})
			var exitErr *exec.ExitError
			require.ErrorAs(t, err, &exitErr)
			require.Equal(t, 23, exitErr.ExitCode())

			prompt, err := os.ReadFile(filepath.Join(capture, "prompt"))
			require.NoError(t, err)
			require.Contains(t, string(prompt), overrideText)
			require.NotContains(t, string(prompt), defaultText)

			branch, err := os.ReadFile(filepath.Join(capture, "branch"))
			require.NoError(t, err)
			name := strings.TrimSpace(string(branch))
			require.Regexp(t, `^scheduled-task-[0-9]{8}-[0-9]{6}-[a-z2-7]{26,}$`, name)
			branches[tt.name] = name
		})
	}
	require.NotEqual(t, branches["configured prompt"], branches["missing run section"])
}

func TestWorkflowConfiguredTaskSources(t *testing.T) {
	if testing.Short() {
		t.Skip("runs Git and a controlled Agent Sandbox subprocess")
	}
	for _, tc := range []struct {
		name, run, want string
	}{
		{"text only", `{"query":"  desktop task\nsecond line  "}`, "  desktop task\nsecond line  "},
		{"file only", `{"filePrompt":["task.txt","second.txt"]}`, "configured file task\n\nsecond file task"},
		{"both", `{"filePrompt":["task.txt"],"query":"discarded query"}`, "configured file task"},
		{"neither", `{}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			home := t.TempDir()
			t.Setenv("HOME", home)
			out, err := exec.Command("git", "init", "-q", "-b", "main").CombinedOutput()
			require.NoError(t, err, "%s", out)
			out, err = exec.Command("git", "-c", "user.name=Test", "-c", "user.email=test@example.com",
				"-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", "initial").CombinedOutput()
			require.NoError(t, err, "%s", out)

			bin := t.TempDir()
			capture := filepath.Join(t.TempDir(), "prompt")
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("SOFT_FACTORY_TEST_CAPTURE", capture)
			const fakeSandbox = `#!/bin/sh
set -e
: > "$SOFT_FACTORY_TEST_CAPTURE.started"
[ "$1" = run ]
shift
while [ "$#" -gt 0 ]; do
  case "$1" in
    --query|--filePrompt) exit 23 ;;
    -f) cat "$2" > "$SOFT_FACTORY_TEST_CAPTURE"; shift ;;
  esac
  shift
done
test -f "$SOFT_FACTORY_TEST_CAPTURE"
`
			require.NoError(t, os.WriteFile(filepath.Join(bin, "agent-sandbox"), []byte(fakeSandbox), 0700))
			if strings.Contains(tc.run, `"filePrompt"`) {
				require.NoError(t, os.WriteFile("task.txt", []byte("configured file task"), 0600))
				require.NoError(t, os.WriteFile("second.txt", []byte("second file task"), 0600))
			}
			settings := `{"agentSandbox":{"branch":"main","run":` + tc.run + `},"stages":{` +
				`"codeReview":{"disabled":true},"securityReview":{"disabled":true},` +
				`"riskClassification":{"disabled":true},"reviewChanges":{"disabled":true}}}`
			require.NoError(t, os.WriteFile(factoryConfigFile, []byte(settings), 0600))

			cmd := newRootCmd(runWorkflow)
			cmd.SetArgs([]string{})
			err = cmd.Execute()
			if tc.want == "" {
				require.ErrorContains(t, err, "agentSandbox.run.filePrompt")
				require.ErrorContains(t, err, "agentSandbox.run.query")
				_, statErr := os.Stat(capture + ".started")
				require.ErrorIs(t, statErr, os.ErrNotExist)
				return
			}
			require.NoError(t, err)
			prompt, err := os.ReadFile(capture)
			require.NoError(t, err)
			require.Contains(t, string(prompt), tc.want)
			require.NotContains(t, string(prompt), "discarded query")
			saved, err := executionlog.NewRunInputs(findResumeRun(t, home))
			require.NoError(t, err)
			require.NotNil(t, saved)
			require.Equal(t, tc.want, saved.Task)
			require.False(t, saved.Override)
		})
	}
}

func TestWorkflowKeepsResolvedTaskAcrossStages(t *testing.T) {
	home, capture := prepareResumeSandbox(t)
	const original = "original task from the file"
	const edited = "replacement text written during implementation"
	t.Setenv("SOFT_FACTORY_RESUME_FAIL", "")
	t.Setenv("SOFT_FACTORY_TEST_TASK_REWRITE", edited)
	require.NoError(t, os.WriteFile("task.txt", []byte(original), 0600))
	require.NoError(t, os.WriteFile(factoryConfigFile, []byte(
		`{"agentSandbox":{"branch":"main","run":{"filePrompt":["task.txt"]}}}`,
	), 0600))

	require.NoError(t, executeResumeWorkflow())

	current, err := os.ReadFile("task.txt")
	require.NoError(t, err)
	require.Equal(t, edited, string(current))

	saved, err := executionlog.NewRunInputs(findResumeRun(t, home))
	require.NoError(t, err)
	require.NotNil(t, saved)
	require.Equal(t, original, saved.Task)

	calls := readResumeCapture(t, capture)
	require.Len(t, calls, len(config.Stages))
	for index, call := range calls {
		require.Contains(t, call.Prompt, saved.Task, "%s prompt", config.Stages[index])
		require.NotContains(t, call.Prompt, edited, "%s prompt", config.Stages[index])
	}
}

func TestWorkflowImplementationImages(t *testing.T) {
	for _, tt := range []struct {
		mode, sandboxMode, configuredImage string
	}{
		{"default", "run", "configured run.png"},
		{"continue", "resume", "configured resume.png"},
	} {
		t.Run(tt.mode, func(t *testing.T) {
			project := t.TempDir()
			t.Chdir(project)
			t.Setenv("HOME", t.TempDir())
			output, err := exec.Command("git", "init", "-q", "-b", "factory-test").CombinedOutput()
			require.NoError(t, err, "%s", output)
			output, err = exec.Command("git", "-c", "user.name=Test", "-c", "user.email=test@example.com",
				"-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", "initial").CombinedOutput()
			require.NoError(t, err, "%s", output)

			bin := t.TempDir()
			capture := filepath.Join(t.TempDir(), "invocations")
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("SOFT_FACTORY_TEST_CAPTURE", capture)
			const fakeSandbox = `#!/bin/sh
set -e
if [ -f "$SOFT_FACTORY_TEST_CAPTURE" ]; then status=23; else status=0; fi
{
  printf 'mode=%s\n' "$1"
  printf 'cwd=%s\n' "$(pwd -P)"
  while [ "$#" -gt 0 ]; do
    if [ "$1" = --image ]; then
      printf 'image=%s\n' "$2"
      shift
    fi
    shift
  done
} >> "$SOFT_FACTORY_TEST_CAPTURE"
exit "$status"
`
			require.NoError(t, os.WriteFile(filepath.Join(bin, "agent-sandbox"), []byte(fakeSandbox), 0700))
			require.NoError(t, os.Mkdir("configs", 0700))
			const configPath = "configs/workflow.json"
			const settings = `{"agentSandbox":{"branch":"factory-test","run":{"filePrompt":["task.txt"],"image":["configured run.png"]},"resume":{"image":["configured resume.png"]}}}`
			require.NoError(t, os.WriteFile(configPath, []byte(settings), 0600))
			require.NoError(t, os.WriteFile("task.txt", []byte("Implement the task"), 0600))

			cmd := newRootCmd(runWorkflow)
			args := []string{"--config", configPath, "--image", "first,second.png", "--image", " third image.png "}
			if tt.mode == "continue" {
				args = append([]string{"continue"}, args...)
			}
			cmd.SetArgs(args)
			var exitErr *exec.ExitError
			require.ErrorAs(t, cmd.Execute(), &exitErr)
			require.Equal(t, 23, exitErr.ExitCode())

			root, err := filepath.EvalSymlinks(project)
			require.NoError(t, err)
			got, err := os.ReadFile(capture)
			require.NoError(t, err)
			require.Equal(t, "mode="+tt.sandboxMode+"\ncwd="+root+"\nimage="+tt.configuredImage+
				"\nimage=first,second.png\nimage= third image.png \nmode=resume\ncwd="+root+"\nimage=configured resume.png\n", string(got))
			stored, err := os.ReadFile(configPath)
			require.NoError(t, err)
			require.Equal(t, settings, string(stored))
		})
	}
}

func TestWorkflowForwardsNoVerification(t *testing.T) {
	for _, tt := range []struct {
		name        string
		args        []string
		wantFlagged bool
	}{
		{"default omitted", nil, false},
		{"default enabled", []string{"--no-verification"}, true},
		{"default explicit false", []string{"--no-verification=false"}, false},
		{"continue enabled", []string{"continue", "--no-verification"}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			project := t.TempDir()
			t.Chdir(project)
			t.Setenv("HOME", t.TempDir())
			output, err := exec.Command("git", "init", "-q", "-b", "factory-test").CombinedOutput()
			require.NoError(t, err, "%s", output)
			output, err = exec.Command("git", "-c", "user.name=Test", "-c", "user.email=test@example.com",
				"-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", "initial").CombinedOutput()
			require.NoError(t, err, "%s", output)

			bin := t.TempDir()
			capture := filepath.Join(t.TempDir(), "invocations")
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("SOFT_FACTORY_TEST_CAPTURE", capture)
			const fakeSandbox = `#!/bin/sh
set -e
if [ -f "$SOFT_FACTORY_TEST_CAPTURE" ]; then status=23; else status=0; fi
flagged=false
for arg in "$@"; do
  if [ "$arg" = --no-verification ]; then flagged=true; fi
done
printf '%s %s\n' "$1" "$flagged" >> "$SOFT_FACTORY_TEST_CAPTURE"
exit "$status"
`
			require.NoError(t, os.WriteFile(filepath.Join(bin, "agent-sandbox"), []byte(fakeSandbox), 0700))
			require.NoError(t, os.WriteFile(factoryConfigFile, []byte(`{"agentSandbox":{"branch":"factory-test","run":{"filePrompt":["task.txt"]}}}`), 0600))
			require.NoError(t, os.WriteFile("task.txt", []byte("Implement the task"), 0600))

			cmd := newRootCmd(runWorkflow)
			cmd.SetArgs(tt.args)
			var exitErr *exec.ExitError
			require.ErrorAs(t, cmd.Execute(), &exitErr)
			require.Equal(t, 23, exitErr.ExitCode())

			got, err := os.ReadFile(capture)
			require.NoError(t, err)
			lines := strings.Split(strings.TrimSpace(string(got)), "\n")
			require.Len(t, lines, 2)
			for _, line := range lines {
				require.True(t, strings.HasSuffix(line, fmt.Sprintf(" %t", tt.wantFlagged)), "invocation %q", line)
			}
		})
	}
}

func TestWorkflowImplementationPREnsure(t *testing.T) {
	for _, tt := range []struct {
		name, command, savedStatus, want string
	}{
		{"fresh implementation", "run", "", "run\n--pr=true\n"},
		{"continue", "continue", "", "resume\n--pr=true\n--pr-ensure\n"},
		{"retry implementation", "resume", "FAILED", "resume\n--pr=true\n--pr-ensure\n"},
		{"resume at code review", "resume", "SUCCEEDED", "resume\n--pr=true\n"},
		{"implementation stage", "stage", "", "resume\n--pr=true\n--pr-ensure\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			project := t.TempDir()
			t.Chdir(project)
			t.Setenv("HOME", t.TempDir())
			output, err := exec.Command("git", "init", "-q", "-b", "factory-test").CombinedOutput()
			require.NoError(t, err, "%s", output)
			output, err = exec.Command("git", "-c", "user.name=Test", "-c", "user.email=test@example.com",
				"-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", "initial").CombinedOutput()
			require.NoError(t, err, "%s", output)

			bin := t.TempDir()
			capture := filepath.Join(t.TempDir(), "invocation")
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("SOFT_FACTORY_TEST_CAPTURE", capture)
			const fakeSandbox = `#!/bin/sh
set -e
{
  printf '%s\n' "$1"
  for arg in "$@"; do
    case "$arg" in
      --pr|--pr=*|--pr-ensure) printf '%s\n' "$arg" ;;
    esac
  done
} >> "$SOFT_FACTORY_TEST_CAPTURE"
exit 23
`
			require.NoError(t, os.WriteFile(filepath.Join(bin, "agent-sandbox"), []byte(fakeSandbox), 0700))
			const settings = `{"agentSandbox":{"branch":"factory-test","pr":true,"run":{"filePrompt":["task.txt"]}}}`
			require.NoError(t, os.WriteFile(factoryConfigFile, []byte(settings), 0600))
			require.NoError(t, os.WriteFile("task.txt", []byte("Implement the task"), 0600))

			args := []string{}
			switch tt.command {
			case "continue":
				args = []string{"continue"}
			case "resume":
				path := t.TempDir()
				require.NoError(t, os.WriteFile(filepath.Join(path, "summary.log"), []byte("Original run\n"), 0600))
				status := []byte("implementation," + tt.savedStatus + "\n")
				require.NoError(t, os.WriteFile(filepath.Join(path, executionlog.StageStatusFilename), status, 0600))
				args = []string{"resume", path}
			case "stage":
				args = []string{"stage", "implementation", "--project", project, "--branch", "factory-test"}
			}
			cmd := newRootCmd(runWorkflow)
			cmd.SetArgs(args)
			var exitErr *exec.ExitError
			require.ErrorAs(t, cmd.Execute(), &exitErr)
			require.Equal(t, 23, exitErr.ExitCode())
			got, err := os.ReadFile(capture)
			require.NoError(t, err)
			require.Equal(t, tt.want, string(got))
		})
	}
}

func TestMissingSkillStopsBeforeImplementation(t *testing.T) {
	for _, stage := range []string{"codeReview", "securityReview", "riskClassification", "reviewChanges"} {
		t.Run(stage, func(t *testing.T) {
			t.Chdir(t.TempDir())
			t.Setenv("PATH", t.TempDir())
			data := `{"agentSandbox":{},"stages":{"` + stage + `":{"customSkill":"missing"}}}`
			require.NoError(t, os.WriteFile(factoryConfigFile, []byte(data), 0644))
			require.NoError(t, os.WriteFile("config.json", []byte(`{`), 0644))

			err := runWorkflow(workflowOptions{})
			want := "stages." + stage + `.customSkill: project skill "missing" not found`
			require.ErrorContains(t, err, want)
		})
	}
}

func TestCustomPromptLoadedOnlyWhenStageRuns(t *testing.T) {
	for _, prompt := range []struct {
		name, file, otherName string
		stage, other          config.Stage
	}{
		{name: "codeReview", file: "code-review.md", otherName: "securityReview", stage: config.StageCodeReview, other: config.StageSecurityReview},
		{name: "securityReview", file: "security-review.md", otherName: "codeReview", stage: config.StageSecurityReview, other: config.StageCodeReview},
		{name: "reviewChanges", file: "review-changes.md", otherName: "codeReview", stage: config.StageReviewChanges, other: config.StageCodeReview},
	} {
		t.Run(prompt.name, func(t *testing.T) {
			for _, tc := range []struct {
				name, config string
				opts         workflowOptions
				read         bool
			}{
				{name: "enabled", config: `{"agentSandbox":{}}`, read: true},
				{name: "disabled", config: `{"agentSandbox":{},"stages":{"` + prompt.name + `":{"disabled":true}}}`},
				{name: "other stage selected", config: `{"agentSandbox":{}}`, opts: workflowOptions{Stage: prompt.other}},
			} {
				t.Run(tc.name, func(t *testing.T) {
					t.Chdir(t.TempDir())
					t.Setenv("PATH", t.TempDir())
					require.NoError(t, os.WriteFile(factoryConfigFile, []byte(tc.config), 0644))
					// A directory makes any read attempt fail with a recognizable error.
					require.NoError(t, os.MkdirAll(filepath.Join("custom-prompts", prompt.file), 0755))

					err := runWorkflow(tc.opts)
					require.Error(t, err)
					if tc.read {
						require.ErrorContains(t, err, "custom-prompts/"+prompt.file)
						require.ErrorContains(t, err, "must be a file")
					} else {
						require.NotContains(t, err.Error(), "custom-prompts")
					}
				})
			}
		})
	}
}

func TestWorkflowLoadsCustomConfig(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PATH", t.TempDir())
	require.NoError(t, os.WriteFile(factoryConfigFile, []byte(`{`), 0644))
	require.NoError(t, os.Mkdir("configs", 0755))
	custom := filepath.Join("configs", "staging.json")
	data := `{"agentSandbox":{},"stages":{"codeReview":{"customSkill":"missing"}}}`
	require.NoError(t, os.WriteFile(custom, []byte(data), 0644))

	err := runWorkflow(workflowOptions{ConfigPath: custom})
	require.ErrorContains(t, err, `stages.codeReview.customSkill: project skill "missing" not found`)

	err = runWorkflow(workflowOptions{ConfigPath: "absent.json"})
	require.ErrorIs(t, err, os.ErrNotExist)
	require.ErrorContains(t, err, "absent.json")
}

func TestWorkflowDoesNotFallBackToLegacyConfig(t *testing.T) {
	for _, invalid := range []bool{false, true} {
		name := "missing"
		if invalid {
			name = "invalid"
		}
		t.Run(name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			t.Setenv("PATH", t.TempDir())
			require.NoError(t, os.WriteFile("config.json", []byte(`{"customSkills":{"codeReview":"missing"}}`), 0644))
			if invalid {
				require.NoError(t, os.WriteFile(factoryConfigFile, []byte(`{`), 0644))
			}
			err := runWorkflow(workflowOptions{})
			if invalid {
				require.ErrorContains(t, err, "parse factory configuration")
			} else {
				require.ErrorIs(t, err, os.ErrNotExist)
				require.ErrorContains(t, err, factoryConfigFile)
			}
		})
	}
}

func TestWorkflowSkipsIneligibleCustomSkills(t *testing.T) {
	for _, tc := range []struct {
		name, disabled string
		start          config.Stage
	}{
		{"disabled", `,"disabled":true`, ""},
		{"before resume start", "", config.StageSecurityReview},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			t.Setenv("PATH", t.TempDir())
			data := `{"agentSandbox":{},"stages":{"codeReview":{"customSkill":"skip-missing"` + tc.disabled + `},"securityReview":{"customSkill":"eligible-missing"}}}`
			require.NoError(t, os.WriteFile(factoryConfigFile, []byte(data), 0600))
			err := runWorkflow(workflowOptions{StartStage: tc.start})
			require.ErrorContains(t, err, `stages.securityReview.customSkill: project skill "eligible-missing" not found`)
			require.NotContains(t, err.Error(), "skip-missing")
		})
	}
}

func TestWorkflowIgnoresTopLevelCustomSkill(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PATH", t.TempDir())
	data := `{"agentSandbox":{},"customSkills":{"codeReview":"old-missing"},"stages":{"securityReview":{"customSkill":"nested-missing"}}}`
	require.NoError(t, os.WriteFile(factoryConfigFile, []byte(data), 0600))
	err := runWorkflow(workflowOptions{})
	require.ErrorContains(t, err, `stages.securityReview.customSkill: project skill "nested-missing" not found`)
	require.NotContains(t, err.Error(), "old-missing")
}

func TestLoadedDisabledStageControlsWorkflow(t *testing.T) {
	for _, stage := range config.Stages {
		for _, disabled := range []bool{false, true} {
			name := string(stage) + "/enabled"
			if disabled {
				name = string(stage) + "/disabled"
			}
			t.Run(name, func(t *testing.T) {
				data, err := json.Marshal(map[string]any{
					"agentSandbox": map[string]any{},
					"stages": map[string]any{
						string(stage): map[string]any{"disabled": disabled},
					},
				})
				require.NoError(t, err)
				path := filepath.Join(t.TempDir(), "software-factory.json")
				require.NoError(t, os.WriteFile(path, data, 0600))
				cfg, err := config.Load(path)
				require.NoError(t, err)
				planned := plannedStages(cfg)
				if disabled {
					require.NotContains(t, planned, stage)
				} else {
					require.Equal(t, config.Stages, planned)
				}
				called := false
				input := sandbox.TaskContext{Context: context.Background(), Config: cfg}
				require.NoError(t, runStage(input, cfg, stage, "test stage", func() error {
					called = true
					return nil
				}))
				require.Equal(t, !disabled, called)
			})
		}
	}
}
