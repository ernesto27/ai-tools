package sandbox

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"soft-factory/internal/config"
	"soft-factory/internal/executionlog"
)

func decodeConfig(t *testing.T, sandbox string) config.Config {
	t.Helper()
	var cfg config.Config
	require.NoError(t, json.Unmarshal([]byte(`{"agentSandbox":`+sandbox+`}`), &cfg))
	return cfg
}

func taskFileConfig(t *testing.T) config.Config {
	return decodeConfig(t, `{"run":{"filePrompt":["task.txt"]}}`)
}

func TestSandboxReviewerArgs(t *testing.T) {
	for _, tt := range []struct {
		name, settings   string
		invocation, want []string
	}{
		{"multiple reviewers", `{"run":{"reviewers":["alice","bob"]}}`, []string{"run"}, []string{"run", "--reviewers", "alice", "--reviewers", "bob"}},
		{"omitted reviewers", `{"run":{}}`, []string{"run"}, []string{"run"}},
		{"null reviewers", `{"run":{"reviewers":null}}`, []string{"run"}, []string{"run"}},
		{"empty reviewers", `{"run":{"reviewers":[]}}`, []string{"run"}, []string{"run"}},
		{"explicit override", `{"run":{"reviewers":["alice"]}}`, []string{"run", "--reviewers=bob"}, []string{"run", "--reviewers=bob"}},
		{"resume", `{"run":{"reviewers":["alice"]},"resume":{"reviewers":["bob"]}}`, []string{"resume"}, []string{"resume"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := decodeConfig(t, tt.settings)
			got, _ := sandboxArgs(ExecuteOptions{Config: cfg, Args: tt.invocation})
			require.Equal(t, tt.want, got)
		})
	}
}

func TestSandboxPREnsureArgs(t *testing.T) {
	for _, tt := range []struct {
		name, settings string
		stage          config.Stage
		args, want     []string
	}{
		{"shared PR", `{"pr":true}`, config.StageImplementation,
			[]string{"resume"}, []string{"resume", "--pr=true", "--pr-ensure"}},
		{"resume enables PR", `{"pr":false,"resume":{"pr":true}}`, config.StageImplementation,
			[]string{"resume"}, []string{"resume", "--pr=true", "--pr-ensure"}},
		{"resume disables PR", `{"pr":true,"resume":{"pr":false}}`, config.StageImplementation,
			[]string{"resume"}, []string{"resume", "--pr=false"}},
		{"PR unspecified", `{}`, config.StageImplementation,
			[]string{"resume"}, []string{"resume"}},
		{"push only", `{"resume":{"push":true}}`, config.StageImplementation,
			[]string{"resume"}, []string{"resume", "--push=true"}},
		{"fresh implementation", `{"pr":true}`, config.StageImplementation,
			[]string{"run"}, []string{"run", "--pr=true"}},
		{"ordinary code review", `{"resume":{"pr":true}}`, config.StageCodeReview,
			[]string{"resume"}, []string{"resume", "--pr=true"}},
		{"ordinary security review", `{"resume":{"pr":true}}`, config.StageSecurityReview,
			[]string{"resume"}, []string{"resume", "--pr=true"}},
		{"non-publishing stage", `{"pr":true}`, config.StageRiskClassification,
			[]string{"resume", "--push=false", "--pr=false"}, []string{"resume", "--push=false", "--pr=false"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := decodeConfig(t, tt.settings)
			got, _ := sandboxArgs(ExecuteOptions{Config: cfg, Stage: tt.stage, Args: tt.args})
			require.Equal(t, tt.want, got)
		})
	}
}

func TestRunTransportsConfiguredReviewers(t *testing.T) {
	capture := preparePromptSandbox(t)
	require.NoError(t, os.WriteFile("second task.md", []byte("second task"), 0600))
	require.NoError(t, os.WriteFile("software-factory.json", []byte(`{
		"agentSandbox": {
			"run": {
				"filePrompt": ["task.txt", "second task.md"],
				"pr": true,
				"reviewers": ["alice", "bob"]
			}
		}
	}`), 0600))
	cfg, err := config.Load("software-factory.json")
	require.NoError(t, err)

	require.NoError(t, Run(TaskContext{Config: cfg}))

	got := readPromptCapture(t, capture)
	require.Len(t, got.Args, 8)
	require.Equal(t, []string{"run", "-f", got.Args[2], "--pr=true", "--reviewers", "alice", "--reviewers", "bob"}, got.Args)
	require.Equal(t, "file task {{literal}} 100%\n\nsecond task", got.Prompt)
	assertNoConfigArtifacts(t)
}

func TestSandboxArgumentTransport(t *testing.T) {
	for _, tt := range []struct {
		name, settings   string
		invocation, want []string
		branch           string
		branchSet        bool
	}{
		{name: "all run settings", settings: `{"agent":"codex","model":"shared","effort":"high","baseImage":"go image","branch":"task branch","push":true,"pr":false,"hn":true,"file":["a b","$(touch forbidden);x"],"run":{"query":"do $stuff; now","filePrompt":["task path"],"commitMessage":"commit !","image":["one,two.png","two.png"],"apiKey":"secret-run"}}`, invocation: []string{"run"}, want: []string{"run", "--agent", "codex", "--model", "shared", "--effort", "high", "--baseImage", "go image", "--branch", "task branch", "--push=true", "--hn=true", "--file", "a b", "--file", "$(touch forbidden);x", "--query", "do $stuff; now", "--filePrompt", "task path", "--commitMessage", "commit !", "--image", "one,two.png", "--image", "two.png"}},
		{name: "resume explicit zeros replace shared", settings: `{"agent":"codex","model":"shared","effort":"high","baseImage":"shared","branch":"shared","push":true,"pr":true,"hn":true,"file":["shared"],"resume":{"agent":"","model":"","effort":"","baseImage":"","branch":"","push":false,"pr":false,"hn":false,"file":[],"image":[],"query":"","filePrompt":[],"commitMessage":"","apiKey":"secret-resume","reviewers":["secret-reviewer"]}}`, invocation: []string{"resume"}, want: []string{"resume", "--agent", "", "--model", "", "--effort", "", "--baseImage", "", "--branch", "", "--push=false", "--pr=false", "--hn=false", "--query", "", "--commitMessage", ""}},
		{name: "shared zeros use sandbox defaults", settings: `{"agent":"","model":"","effort":"","baseImage":"","branch":"","push":false,"pr":false,"hn":false}`, invocation: []string{"run"}, want: []string{"run"}},
		{name: "workflow controls and independent agent override", settings: `{"agent":"shared","model":"shared-model","branch":"shared","push":true,"pr":true,"resume":{"agent":"section","model":"section-model","branch":"section","query":"ignored","filePrompt":["ignored"],"file":["replacement"]}}`, invocation: []string{"resume", "--push=false", "--pr=false", "-f", "generated path", "-a", "stage"}, branch: "workflow", want: []string{"resume", "--push=false", "--pr=false", "-f", "generated path", "-a", "stage", "--model", "section-model", "--branch", "workflow", "--file", "replacement"}},
		{name: "independent model override", settings: `{"agent":"shared","resume":{"agent":"section","model":"old"}}`, invocation: []string{"resume", "-m", "stage-model"}, want: []string{"resume", "-m", "stage-model", "--agent", "section"}},
		{name: "empty workflow branch overrides resume", settings: `{"resume":{"branch":"other"}}`, invocation: []string{"resume"}, branchSet: true, want: []string{"resume", "--branch", ""}},
		{name: "explicit invocation branch is emitted once", settings: `{"branch":"shared","resume":{"branch":"section"}}`, invocation: []string{"resume", "--branch", "explicit"}, branch: "workflow", branchSet: true, want: []string{"resume", "--branch", "explicit"}},
		{name: "multiple prompt paths", settings: `{"run":{"filePrompt":["task path","a,b.md","task path"]}}`, invocation: []string{"run"}, want: []string{"run", "--filePrompt", "task path", "--filePrompt", "a,b.md", "--filePrompt", "task path"}},
		{name: "resume prompt paths", settings: `{"resume":{"filePrompt":["first","second"]}}`, invocation: []string{"resume"}, want: []string{"resume", "--filePrompt", "first", "--filePrompt", "second"}},
		{name: "null prompt paths", settings: `{"run":{"filePrompt":null}}`, invocation: []string{"run"}, want: []string{"run"}},
		{name: "omitted prompt paths", settings: `{"run":{}}`, invocation: []string{"run"}, want: []string{"run"}},
		{name: "empty prompt paths", settings: `{"run":{"filePrompt":[]}}`, invocation: []string{"run"}, want: []string{"run"}},
		{name: "short generated prompt override", settings: `{"resume":{"filePrompt":["first","second"],"query":"ignored"}}`, invocation: []string{"resume", "-f", "generated"}, want: []string{"resume", "-f", "generated"}},
		{name: "long generated prompt override", settings: `{"resume":{"filePrompt":["first","second"],"query":"ignored"}}`, invocation: []string{"resume", "--filePrompt=generated"}, want: []string{"resume", "--filePrompt=generated"}},
		{name: "query override", settings: `{"run":{"filePrompt":["first","second"],"query":"ignored"}}`, invocation: []string{"run", "--query", "override"}, want: []string{"run", "--query", "override"}},
		{name: "null sandbox", settings: `null`, invocation: []string{"run"}, want: []string{"run"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			capturePath := preparePromptSandbox(t)
			t.Setenv("SOFT_FACTORY_ARGS_ONLY", "1")
			cfg := decodeConfig(t, tt.settings)
			// Use execute to assert the actual argv boundary and unchanged cwd.
			_, err := execute(ExecuteOptions{Config: cfg, Args: tt.invocation, Branch: tt.branch, BranchSet: tt.branchSet})
			require.NoError(t, err)

			got := readPromptCapture(t, capturePath)
			require.Equal(t, tt.want, got.Args)
			cwd, _ := os.Getwd()
			require.False(t, got.SecretInEnvironment)
			require.Equal(t, cwd, got.Directory)
			assertNoConfigArtifacts(t)
		})
	}
}

func assertNoConfigArtifacts(t *testing.T) {
	t.Helper()
	entries, err := os.ReadDir(".")
	require.NoError(t, err)
	for _, entry := range entries {
		require.NotContains(t, entry.Name(), "agent-sandbox.json")
	}
}

func TestUnifiedTaskAndSelection(t *testing.T) {
	capture := preparePromptSandbox(t)
	cfg := decodeConfig(t, `{"agent":"shared","model":"shared-model","run":{"filePrompt":["task.txt"],"apiKey":"secret-run"},"resume":{"agent":"resume-agent","model":"resume-model","filePrompt":["missing.txt"],"apiKey":"secret-resume","reviewers":["secret-reviewer"]}}`)
	// Changing the config on disk cannot affect the already-loaded workflow.
	require.NoError(t, os.WriteFile("software-factory.json", []byte(`{"agentSandbox":{"agent":"wrong"}}`), 0600))
	log, err := executionlog.NewRun("main", executionlog.CommandContinue, nil)
	require.NoError(t, err)
	log.StartStage(config.StageImplementation)
	cfg.Stages.Implementation.Model = "stage-model"
	require.NoError(t, Run(TaskContext{Config: cfg, Continue: true, Branch: "main", Log: log}))
	log.FinishStage(nil)
	log.Finish(nil)
	got := readPromptCapture(t, capture)
	require.True(t, strings.HasPrefix(got.Prompt, "file task {{literal}} 100%"))
	selection, agent, model, _ := selectionDetails(cfg, "resume", config.StageImplementation, cfg.Stages.Implementation)
	require.Equal(t, "resume-agent", selection.Agent)
	require.Equal(t, "stage-model", selection.Model)
	require.Contains(t, agent, "software-factory.json: agentSandbox.resume.agent")
	require.Contains(t, model, "software-factory.json: stages.implementation.model")
	files, err := filepath.Glob(filepath.Join(log.Path(), "*.log"))
	require.NoError(t, err)
	for _, path := range files {
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		require.NotContains(t, string(data), "secret-")
	}
	assertNoConfigArtifacts(t)
}

func TestExecutionFailureAndCancellation(t *testing.T) {
	for _, mode := range []string{"child failure", "cancel", "setup failure"} {
		t.Run(mode, func(t *testing.T) {
			capture := preparePromptSandbox(t)
			input := TaskContext{Config: taskFileConfig(t), Continue: true, Branch: "main"}
			switch mode {
			case "child failure":
				t.Setenv("SOFT_FACTORY_PROMPT_FAIL", "1")
			case "cancel":
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				input.Context = ctx
			case "setup failure":
				t.Setenv("PATH", t.TempDir())
			}
			err := Run(input)
			require.Error(t, err)
			if mode == "cancel" {
				require.ErrorIs(t, err, context.Canceled)
			}
			if mode == "child failure" {
				var exitErr *exec.ExitError
				require.ErrorAs(t, err, &exitErr)
				require.Equal(t, 17, exitErr.ExitCode())
				got := readPromptCapture(t, capture)
				for i, arg := range got.Args {
					if arg == "-f" {
						_, err := os.Stat(got.Args[i+1])
						require.ErrorIs(t, err, os.ErrNotExist)
					}
				}
			}
			prompts, globErr := filepath.Glob(filepath.Join(os.Getenv("TMPDIR"), "factory-prompt-*.txt"))
			require.NoError(t, globErr)
			require.Len(t, prompts, 0)

			assertNoConfigArtifacts(t)
		})
	}
}

func TestResolvedTaskWins(t *testing.T) {
	for _, resolved := range []ResolvedTask{
		{Text: ""},
		{Text: "saved local task"},
		{Text: "saved remote task", Override: true},
	} {
		input := TaskContext{
			Config:       decodeConfig(t, `{"run":{"filePrompt":["missing.txt"],"query":"changed"}}`),
			TaskOverride: "replacement override",
			ResolvedTask: &resolved,
		}
		got, err := ResolveTask(input)
		require.NoError(t, err)
		require.Equal(t, resolved, got)
		text, err := taskText(input)
		require.NoError(t, err)
		require.Equal(t, resolved.Text, text)
	}
}

func TestMissingUnifiedTaskPath(t *testing.T) {
	for _, settings := range []string{
		`null`, `{}`, `{"run":{"filePrompt":[]}}`,
		`{"run":{"filePrompt":["missing task.txt"]}}`,
	} {
		t.Run(settings, func(t *testing.T) {
			t.Chdir(t.TempDir())
			require.NoError(t, os.WriteFile("agent-sandbox.json", []byte(`{"run":{"filePrompt":["legacy task.txt"]}}`), 0600))
			_, err := taskText(TaskContext{Config: decodeConfig(t, settings)})
			require.ErrorContains(t, err, "software-factory.json: agentSandbox.run.filePrompt")
			if strings.Contains(settings, "missing task.txt") {
				require.ErrorIs(t, err, os.ErrNotExist)
			} else {
				require.ErrorContains(t, err, "or agentSandbox.run.query must contain task text")
			}
			require.NotContains(t, err.Error(), "legacy task.txt")
		})
	}
}

func TestRunningChildCancellationCleanup(t *testing.T) {
	capture := preparePromptSandbox(t)
	t.Setenv("SOFT_FACTORY_PROMPT_WAIT", "1")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	cfg := taskFileConfig(t)
	go func() {
		result <- Run(TaskContext{
			Config: cfg, Continue: true, Context: ctx,
			Documents: strings.Repeat("context\n", stagePromptLimit),
		})
	}()
	deadline := time.After(5 * time.Second)
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
waiting:
	for {
		select {
		case err := <-result:
			require.FailNow(t, "child stopped before cancellation", "%v", err)
		case <-deadline:
			cancel()
			require.FailNow(t, "child never reached capture fixture")
		case <-ticker.C:
			if _, err := os.Stat(capture); err == nil {
				break waiting
			}
		}
	}
	cancel()
	select {
	case err := <-result:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(5 * time.Second):
		require.FailNow(t, "child did not stop on interruption")
	}
	got := readPromptCapture(t, capture)
	require.Contains(t, got.Args, "-f")
	require.Contains(t, got.Args, "--file")
	for i, arg := range got.Args {
		if arg == "-f" || arg == "--file" {
			_, err := os.Stat(got.Args[i+1])
			require.ErrorIs(t, err, os.ErrNotExist)
		}
	}
	assertNoConfigArtifacts(t)
}

func TestStageEffortArguments(t *testing.T) {
	high, empty := "high", ""
	for _, mode := range []string{"run", "resume"} {
		for _, tc := range []struct {
			name, settings string
			effort         *string
			want           []string
		}{
			{"stage", `{"effort":"low","run":{"effort":"medium"},"resume":{"effort":"medium"}}`, &high, []string{mode, "--effort", "high"}},
			{"empty stage", `{"effort":"low","run":{"effort":"medium"},"resume":{"effort":"medium"}}`, &empty, []string{mode, "--effort", ""}},
			{"section", `{"effort":"low","run":{"effort":"medium"},"resume":{"effort":"medium"}}`, nil, []string{mode, "--effort", "medium"}},
			{"empty section", `{"effort":"low","run":{"effort":""},"resume":{"effort":""}}`, nil, []string{mode, "--effort", ""}},
			{"shared", `{"effort":"low"}`, nil, []string{mode, "--effort", "low"}},
			{"defaults", `{}`, nil, []string{mode}},
		} {
			t.Run(mode+"/"+tc.name, func(t *testing.T) {
				args := appendStageArgs([]string{mode}, config.StageConfig{Effort: tc.effort})
				got, _ := sandboxArgs(ExecuteOptions{Config: decodeConfig(t, tc.settings), Args: args})
				require.Equal(t, tc.want, got)
			})
		}
	}
	settings := config.StageConfig{Agent: "claude", Model: "existing-model", Effort: &high}
	require.Equal(t, []string{"resume", "-a", "claude", "-m", "existing-model", "--effort", "high"}, appendStageArgs([]string{"resume"}, settings))
}

func TestStageEffortIntegration(t *testing.T) {
	for _, stage := range []string{"implementation", "implementation-resume", "codeReview", "securityReview", "securityReview-findings", "riskClassification", "reviewChanges"} {
		for _, tc := range []struct {
			name, property, want string
		}{
			{"stage", `"effort":"high"`, "high"},
			{"empty", `"effort":""`, ""},
			{"omitted", ``, ""},
			{"null", `"effort":null`, ""},
			{"literal", `"effort":"$(touch forbidden); value"`, "$(touch forbidden); value"},
		} {
			t.Run(stage+"/"+tc.name, func(t *testing.T) {
				capture := preparePromptSandbox(t)
				key := stage
				if stage == "implementation-resume" {
					key = "implementation"
				}
				if stage == "securityReview-findings" {
					key = "securityReview"
				}
				property := tc.property
				if stage == "securityReview-findings" {
					if property != "" {
						property += ","
					}
					property += `"saveFindings":true`
				}
				data := `{"agentSandbox":{"effort":"low","run":{"filePrompt":["task.txt"],"effort":"run-effort"},"resume":{"effort":"resume-effort"}},"stages":{"` + key + `":{` + property + `}}}`
				require.NoError(t, os.WriteFile("software-factory.json", []byte(data), 0600))
				cfg, err := config.Load("software-factory.json")
				require.NoError(t, err)
				input := TaskContext{Config: cfg, Branch: "main", Continue: stage == "implementation-resume"}
				switch stage {
				case "implementation", "implementation-resume":
					err = Run(input)
				case "codeReview":
					_, err = Review(input)
				case "securityReview", "securityReview-findings":
					_, err = SecurityReview(input)
				case "riskClassification":
					err = RiskClassification(input, nil, nil)
				case "reviewChanges":
					input.Log, err = executionlog.NewRun("main", executionlog.CommandRun, nil)
					require.NoError(t, err)
					t.Cleanup(func() { input.Log.Finish(nil) })
					err = ReviewChanges(input)
				}
				require.NoError(t, err)
				got := readPromptCapture(t, capture)
				mode := "resume"
				if stage == "implementation" {
					mode = "run"
				}
				require.Equal(t, mode, got.Args[0])
				want := tc.want
				if tc.name == "omitted" || tc.name == "null" {
					want = mode + "-effort"
				}
				var values []string
				for i, arg := range got.Args {
					if arg == "--effort" {
						require.Less(t, i+1, len(got.Args))
						values = append(values, got.Args[i+1])
					}
				}
				require.Equal(t, []string{want}, values)
				cwd, err := os.Getwd()
				require.NoError(t, err)
				require.Equal(t, cwd, got.Directory)
				_, err = os.Stat("forbidden")
				require.ErrorIs(t, err, os.ErrNotExist)
				assertNoConfigArtifacts(t)
			})
		}
	}
}

func TestSandboxEffectiveAgent(t *testing.T) {
	for _, tt := range []struct {
		name, settings, want string
		args                 []string
	}{
		{"shared", `{"agent":"codex"}`, "codex", []string{"run"}},
		{"run section", `{"agent":"codex","run":{"agent":"claude"}}`, "claude", []string{"run"}},
		{"resume section", `{"agent":"codex","resume":{"agent":"claude"}}`, "claude", []string{"resume"}},
		{"stage override", `{"resume":{"agent":"claude"}}`, "codex", []string{"resume", "-a", "codex"}},
		{"inline override", `{"run":{"agent":"claude"}}`, "codex", []string{"run", "--agent=codex"}},
		{"empty section", `{"agent":"codex","run":{"agent":""}}`, "", []string{"run"}},
		{"empty invocation", `{"agent":"codex"}`, "", []string{"run", "--agent="}},
		{"agent text in prompt", `{"agent":"codex"}`, "codex", []string{"run", "--query", "--agent=claude"}},
		{"left to sandbox", `{}`, "", []string{"resume"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, agent := sandboxArgs(ExecuteOptions{Config: decodeConfig(t, tt.settings), Args: tt.args})
			require.Equal(t, tt.want, agent)
		})
	}
}

func TestSandboxRoutesAPIKeysAcrossStages(t *testing.T) {
	if testing.Short() {
		t.Skip("uses a controlled sandbox subprocess")
	}
	capturePath := preparePromptSandbox(t)
	const codexKey = "fixture-codex key=1"
	const claudeKey = "fixture-claude key=2"
	t.Setenv(codexAPIKeyEnv, codexKey)
	t.Setenv(claudeAPIKeyEnv, claudeKey)
	t.Setenv(config.JiraAPITokenEnv, "fixture-jira-token")
	t.Setenv(config.TrelloAPIKeyEnv, "fixture-trello-key")
	t.Setenv(config.TrelloAPITokenEnv, "fixture-trello-token")
	t.Setenv(config.GitHubIssueTokenEnv, "fixture-github-issue-token")

	cfg := decodeConfig(t, `{"agent":"codex","run":{"filePrompt":["task.txt"]},"resume":{"agent":"codex"}}`)
	cfg.Stages.CodeReview.Agent = "claude"
	log, err := executionlog.NewRun("main", executionlog.CommandRun, nil)
	require.NoError(t, err)
	t.Cleanup(func() { log.Finish(nil) })
	input := TaskContext{Config: cfg, Branch: "main", Log: log}

	assertCapture := func(mode, key, otherKey string) {
		t.Helper()
		got := readPromptCapture(t, capturePath)
		require.Equal(t, mode, got.Args[0])
		var keyArgs []string
		for _, arg := range got.Args {
			if strings.HasPrefix(arg, "--apiKey=") {
				keyArgs = append(keyArgs, arg)
			}
			require.NotContains(t, arg, otherKey)
		}
		require.Equal(t, []string{"--apiKey=" + key}, keyArgs)
		require.False(t, got.SecretInEnvironment)
		require.NotContains(t, got.Prompt, key)
	}

	log.StartStage(config.StageImplementation)
	err = Run(input)
	log.FinishStage(err)
	require.NoError(t, err)
	assertCapture("run", codexKey, claudeKey)

	log.StartStage(config.StageCodeReview)
	_, err = Review(input)
	log.FinishStage(err)
	log.Finish(err)
	require.NoError(t, err)
	assertCapture("resume", claudeKey, codexKey)

	paths, err := filepath.Glob(filepath.Join(log.Path(), "*.log"))
	require.NoError(t, err)
	var logs strings.Builder
	for _, path := range paths {
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		logs.Write(data)
	}
	require.Contains(t, logs.String(), "Command:")
	require.NotContains(t, logs.String(), "--apiKey")
	require.NotContains(t, logs.String(), codexKey)
	require.NotContains(t, logs.String(), claudeKey)
	require.NotContains(t, logs.String(), "fixture-github-issue-token")
	assertNoConfigArtifacts(t)
}

func TestSandboxAPIKeyFallback(t *testing.T) {
	if testing.Short() {
		t.Skip("uses a controlled sandbox subprocess")
	}
	capturePath := preparePromptSandbox(t)
	t.Setenv("SOFT_FACTORY_ARGS_ONLY", "1")
	t.Setenv(codexAPIKeyEnv, "")
	t.Setenv(claudeAPIKeyEnv, "fixture-claude")
	for _, settings := range []string{
		`{"agent":"codex","run":{"apiKey":"secret-run"}}`,
		`{"agent":"opencode"}`,
		`{}`,
	} {
		_, err := execute(ExecuteOptions{Config: decodeConfig(t, settings), Args: []string{"run"}})
		require.NoError(t, err)
		got := readPromptCapture(t, capturePath)
		for _, arg := range got.Args {
			require.NotContains(t, arg, "--apiKey")
			require.NotContains(t, arg, "secret-run")
		}
		require.False(t, got.SecretInEnvironment)
	}

	// t.Setenv above restores the original value after the test.
	require.NoError(t, os.Unsetenv(codexAPIKeyEnv))
	_, err := execute(ExecuteOptions{
		Config: decodeConfig(t, `{"agent":"codex"}`),
		Args:   []string{"resume"},
	})
	require.NoError(t, err)
	require.Equal(t, []string{"resume", "--agent", "codex"}, readPromptCapture(t, capturePath).Args)
}

func TestSandboxNoVerificationArgs(t *testing.T) {
	for _, mode := range []string{"run", "resume"} {
		for _, enabled := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/%t", mode, enabled), func(t *testing.T) {
				got, _ := sandboxArgs(ExecuteOptions{Config: decodeConfig(t, `{}`), Args: []string{mode}, NoVerification: enabled})
				want := []string{mode}
				if enabled {
					want = append(want, "--no-verification")
				}
				require.Equal(t, want, got)
			})
		}
	}
	cfg := decodeConfig(t, `{}`)
	cfg.Stages.SecurityReview.SaveFindings = true
	got, _ := sandboxArgs(ExecuteOptions{Config: cfg, Stage: config.StageSecurityReview, Args: []string{"resume", "-f", "p"}, NoVerification: true})
	require.Equal(t, []string{"resume", "-f", "p", "--no-verification", "--push=false", "--pr=false"}, got)
}

func TestNoVerificationAcrossStages(t *testing.T) {
	for _, stage := range []string{"implementation", "implementation-resume", "codeReview", "securityReview", "securityReview-findings", "riskClassification", "reviewChanges"} {
		for _, enabled := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/%t", stage, enabled), func(t *testing.T) {
				capture := preparePromptSandbox(t)
				stages := `{}`
				if stage == "securityReview-findings" {
					stages = `{"securityReview":{"saveFindings":true}}`
				}
				data := `{"agentSandbox":{},"stages":` + stages + `}`
				require.NoError(t, os.WriteFile("software-factory.json", []byte(data), 0600))
				cfg, err := config.Load("software-factory.json")
				require.NoError(t, err)
				input := TaskContext{
					Config: cfg, Branch: "main", Continue: stage == "implementation-resume", NoVerification: enabled,
					ResolvedTask: &ResolvedTask{Text: "saved task across stages"},
				}
				switch stage {
				case "implementation", "implementation-resume":
					err = Run(input)
				case "codeReview":
					_, err = Review(input)
				case "securityReview", "securityReview-findings":
					_, err = SecurityReview(input)
				case "riskClassification":
					err = RiskClassification(input, nil, nil)
				case "reviewChanges":
					input.Log, err = executionlog.NewRun("main", executionlog.CommandRun, nil)
					require.NoError(t, err)
					t.Cleanup(func() { input.Log.Finish(nil) })
					err = ReviewChanges(input)
				}
				require.NoError(t, err)
				got := readPromptCapture(t, capture)
				require.Contains(t, got.Prompt, "saved task across stages")
				want := 0
				if enabled {
					want = 1
				}
				count := 0
				for _, arg := range got.Args {
					if strings.HasPrefix(arg, "--no-verification") {
						count++
					}
				}
				require.Equal(t, want, count, "args: %q", got.Args)
			})
		}
	}
}
