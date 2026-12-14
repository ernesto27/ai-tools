package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"soft-factory/internal/config"
	"soft-factory/internal/executionlog"
)

func TestResumeSavedInputs(t *testing.T) {
	for _, tc := range []struct {
		name, profileTask                                          string
		originalSkip, resumeSkip, laterStage, missingImage, legacy bool
	}{
		{name: "temporary query and saved verification", originalSkip: true},
		{name: "changed query and explicit verification flag", profileTask: "changed task", resumeSkip: true},
		{name: "later stages ignore missing image", laterStage: true, missingImage: true},
		{name: "missing image stops retry", missingImage: true},
		{name: "legacy recovery", profileTask: "legacy task", legacy: true},
		{name: "legacy recovery still requires a task", legacy: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home, capture := prepareResumeSandbox(t)
			const launch = `{"agentSandbox":{"branch":"main","pr":true,"run":{"query":"original task","reviewers":["alice","bob"],"image":["original-config.png"]}}}`
			require.NoError(t, os.WriteFile("launch.json", []byte(launch), 0600))
			const image = "diagram, final.png"
			require.NoError(t, os.WriteFile(image, []byte("test image"), 0600))
			absoluteImage, err := filepath.Abs(image)
			require.NoError(t, err)
			args := []string{"--config", "launch.json", "--image", image}
			if tc.originalSkip {
				args = append(args, "--no-verification")
			}
			requireResumeSandboxFailure(t, args...)
			original := readResumeCapture(t, capture)
			require.Len(t, original, 1)
			require.Equal(t, []string{"original-config.png", image}, resumeArgValues(original[0].Args, "--image"))
			run := findResumeRun(t, home)
			snapshot := filepath.Join(run, executionlog.RunInputsFilename)
			originalSnapshot, err := os.ReadFile(snapshot)
			require.NoError(t, err)
			saved, err := executionlog.NewRunInputs(run)
			require.NoError(t, err)
			require.Equal(t, &executionlog.RunInputs{
				Task: "original task", Images: []string{absoluteImage}, Reviewers: []string{"alice", "bob"},
				NoVerification: tc.originalSkip,
			}, saved)

			require.NoError(t, os.Remove("launch.json"))
			require.NoError(t, os.Remove(capture))
			t.Setenv("SOFT_FACTORY_RESUME_FAIL", "")
			if tc.missingImage {
				require.NoError(t, os.Remove(image))
			}
			status := filepath.Join(run, executionlog.StageStatusFilename)
			if tc.laterStage {
				require.NoError(t, os.WriteFile(status, []byte("implementation,SUCCEEDED\n"), 0600))
			}
			previousStatus, err := os.ReadFile(status)
			require.NoError(t, err)
			if tc.legacy {
				require.NoError(t, os.Remove(snapshot))
			}
			profile := fmt.Sprintf(`{"agentSandbox":{"branch":"main","pr":true,"run":{"query":%q,"reviewers":["different"]},"resume":{"model":"selected-resume-model"}}}`, tc.profileTask)
			require.NoError(t, os.WriteFile("profile.json", []byte(profile), 0600))
			args = []string{"resume", run, "--config", "profile.json"}
			if tc.resumeSkip {
				args = append(args, "--no-verification")
			}
			err = executeResumeWorkflow(args...)
			switch {
			case tc.missingImage && !tc.laterStage:
				require.ErrorContains(t, err, "check saved implementation image")
				require.ErrorContains(t, err, absoluteImage)
				require.NoFileExists(t, capture)
				currentStatus, err := os.ReadFile(status)
				require.NoError(t, err)
				require.Equal(t, previousStatus, currentStatus)
			case tc.legacy && tc.profileTask == "":
				require.ErrorContains(t, err, "agentSandbox.run.filePrompt")
				require.ErrorContains(t, err, "agentSandbox.run.query")
				require.NoFileExists(t, capture)
			default:
				require.NoError(t, err)
				calls := readResumeCapture(t, capture)
				wantTask, wantImages := "original task", []string{absoluteImage}
				if tc.legacy {
					wantTask, wantImages = tc.profileTask, nil
				}
				if tc.laterStage {
					require.Len(t, calls, 4)
				} else {
					require.Len(t, calls, 5)
					require.Equal(t, wantImages, resumeArgValues(calls[0].Args, "--image"))
					require.Contains(t, calls[0].Args, "--pr-ensure")
					if !tc.legacy {
						require.Equal(t, normalizeResumePrompt(original[0].Prompt), normalizeResumePrompt(calls[0].Prompt))
					}
				}
				for i, call := range calls {
					require.Equal(t, "resume", call.Args[0])
					require.Contains(t, call.Prompt, wantTask)
					require.Equal(t, []string{"selected-resume-model"}, resumeArgValues(call.Args, "--model"))
					require.Equal(t, tc.originalSkip || tc.resumeSkip, slices.Contains(call.Args, "--no-verification"))
					require.Empty(t, resumeArgValues(call.Args, "--reviewers"))
					if i != 0 || tc.laterStage {
						require.Empty(t, resumeArgValues(call.Args, "--image"))
						require.NotContains(t, call.Args, "--pr-ensure")
					}
				}
			}
			if tc.legacy {
				require.NoFileExists(t, snapshot)
			} else {
				got, err := os.ReadFile(snapshot)
				require.NoError(t, err)
				require.Equal(t, originalSnapshot, got)
			}
		})
	}
}

func TestResumeReplacesConfiguredImplementationImages(t *testing.T) {
	for _, images := range [][]string{nil, {"original.png"}} {
		t.Run(fmt.Sprint(images), func(t *testing.T) {
			home, capture := prepareResumeSandbox(t)
			writeResumeImplementationConfig(t, `,"run":{"query":"original task"}`)
			var args, want []string
			for _, image := range images {
				require.NoError(t, os.WriteFile(image, nil, 0600))
				args = append(args, "--image", image)
				absolute, err := filepath.Abs(image)
				require.NoError(t, err)
				want = append(want, absolute)
			}
			requireResumeSandboxFailure(t, args...)
			run := findResumeRun(t, home)

			writeResumeImplementationConfig(t, `,"resume":{"image":["profile.png"]}`)
			require.NoError(t, os.Remove(capture))
			t.Setenv("SOFT_FACTORY_RESUME_FAIL", "")
			require.NoError(t, executeResumeWorkflow("resume", run))
			calls := readResumeCapture(t, capture)
			require.Len(t, calls, 1)
			require.Equal(t, want, resumeArgValues(calls[0].Args, "--image"))
		})
	}
}

func TestResumeSavedRemoteTask(t *testing.T) {
	for _, tc := range []struct {
		flag, url, host, body string
	}{
		{"--jira", "https://example.atlassian.net/browse/ENG-123", "example.atlassian.net",
			`{"key":"ENG-123","fields":{"summary":"Fix login","description":{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Original description"}]}]}}}`},
		{"--trello", "https://trello.com/c/Ab12Cd34/fix-login", "api.trello.com", `{"name":"Fix login","desc":"Original description"}`},
	} {
		t.Run(tc.flag, func(t *testing.T) {
			home, capture := prepareResumeSandbox(t)
			t.Setenv(config.JiraEmailEnv, "test@example.com")
			t.Setenv(config.JiraAPITokenEnv, "test")
			t.Setenv(config.TrelloAPIKeyEnv, "test")
			t.Setenv(config.TrelloAPITokenEnv, "test")
			oldTransport := http.DefaultTransport
			t.Cleanup(func() { http.DefaultTransport = oldTransport })
			requests := 0
			http.DefaultTransport = resumeRoundTripper(func(req *http.Request) (*http.Response, error) {
				requests++
				require.Equal(t, tc.host, req.URL.Host)
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})
			writeResumeImplementationConfig(t, "")
			requireResumeSandboxFailure(t, tc.flag, tc.url)
			require.Equal(t, 1, requests)
			original := readResumeCapture(t, capture)
			require.Len(t, original, 1)
			run := findResumeRun(t, home)
			saved, err := executionlog.NewRunInputs(run)
			require.NoError(t, err)
			require.NotNil(t, saved)
			require.True(t, saved.Override)
			require.Contains(t, saved.Task, "Fix login")
			require.Contains(t, saved.Task, "Original description")

			http.DefaultTransport = resumeRoundTripper(func(*http.Request) (*http.Response, error) {
				return nil, fmt.Errorf("resume unexpectedly tried to fetch the remote task")
			})
			writeResumeImplementationConfig(t, `,"run":{"query":"changed task"}`)
			require.NoError(t, os.Remove(capture))
			t.Setenv("SOFT_FACTORY_RESUME_FAIL", "")
			require.NoError(t, executeResumeWorkflow("resume", run, tc.flag, tc.url))
			calls := readResumeCapture(t, capture)
			require.Len(t, calls, 1)
			require.Equal(t, normalizeResumePrompt(original[0].Prompt), normalizeResumePrompt(calls[0].Prompt))
		})
	}
}

func TestWorkflowSkipsRunInputsWhenNoStageRuns(t *testing.T) {
	home, capture := prepareResumeSandbox(t)
	const settings = `{"agentSandbox":{"branch":"main"},"stages":{"implementation":{"disabled":true},"codeReview":{"disabled":true},"securityReview":{"disabled":true},"riskClassification":{"disabled":true},"reviewChanges":{"disabled":true}}}`
	require.NoError(t, os.WriteFile(factoryConfigFile, []byte(settings), 0600))
	require.NoError(t, executeResumeWorkflow())
	require.NoFileExists(t, capture)
	require.NoFileExists(t, filepath.Join(findResumeRun(t, home), executionlog.RunInputsFilename))
}

func TestWorkflowTaskWithoutExecutionLogging(t *testing.T) {
	_, capture := prepareResumeSandbox(t)
	t.Setenv("HOME", "relative-home")
	t.Setenv("SOFT_FACTORY_RESUME_FAIL", "")
	writeResumeImplementationConfig(t, `,"run":{"query":"original task"}`)
	require.NoError(t, executeResumeWorkflow())
	calls := readResumeCapture(t, capture)
	require.Len(t, calls, 1)
	require.Contains(t, calls[0].Prompt, "original task")
}

type resumeRoundTripper func(*http.Request) (*http.Response, error)

func (f resumeRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

type resumeCapture struct {
	Args   []string
	Prompt string
}

func TestResumeSandboxHelper(t *testing.T) {
	path := os.Getenv("SOFT_FACTORY_RESUME_CAPTURE")
	if path == "" {
		return
	}
	start := slices.Index(os.Args, "--")
	require.GreaterOrEqual(t, start, 0)
	args := os.Args[start+1:]
	prompts := resumeArgValues(args, "-f")
	require.Len(t, prompts, 1)
	prompt, err := os.ReadFile(prompts[0])
	require.NoError(t, err)

	capture, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	require.NoError(t, err)
	require.NoError(t, json.NewEncoder(capture).Encode(resumeCapture{Args: args, Prompt: string(prompt)}))
	require.NoError(t, capture.Close())
	if os.Getenv("SOFT_FACTORY_RESUME_FAIL") == "1" {
		os.Exit(23)
	}

	if edited := os.Getenv("SOFT_FACTORY_TEST_TASK_REWRITE"); args[0] == "run" && edited != "" {
		require.NoError(t, os.WriteFile("task.txt", []byte(edited), 0600))
	}

	for _, report := range regexp.MustCompile(`/workspace/\.soft-factory-[A-Za-z0-9._-]+`).FindAll(prompt, -1) {
		filename := filepath.Base(string(report))
		content := "No code changes made.\n"
		if strings.HasPrefix(filename, ".soft-factory-risk-result-") {
			content = `{"classification":"LOW"}`
		}
		require.NoError(t, os.WriteFile(filename, []byte(content), 0600))
	}
}

func prepareResumeSandbox(t *testing.T) (string, string) {
	t.Helper()
	t.Chdir(t.TempDir())
	home := t.TempDir()
	t.Setenv("HOME", home)
	output, err := exec.Command("git", "init", "-q", "-b", "main").CombinedOutput()
	require.NoError(t, err, "%s", output)
	output, err = exec.Command("git", "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", "initial").CombinedOutput()
	require.NoError(t, err, "%s", output)

	bin := t.TempDir()
	exe, err := os.Executable()
	require.NoError(t, err)
	const script = "#!/bin/sh\nexec \"$SOFT_FACTORY_RESUME_EXE\" -test.run='^TestResumeSandboxHelper$' -- \"$@\"\n"
	require.NoError(t, os.WriteFile(filepath.Join(bin, "agent-sandbox"), []byte(script), 0700))
	capture := filepath.Join(t.TempDir(), "capture")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("SOFT_FACTORY_RESUME_EXE", exe)
	t.Setenv("SOFT_FACTORY_RESUME_CAPTURE", capture)
	t.Setenv("SOFT_FACTORY_RESUME_FAIL", "1")
	return home, capture
}

func executeResumeWorkflow(args ...string) error {
	cmd := newRootCmd(runWorkflow)
	cmd.SetArgs(append([]string{}, args...))
	return cmd.Execute()
}

func requireResumeSandboxFailure(t *testing.T, args ...string) {
	t.Helper()
	var exitErr *exec.ExitError
	require.ErrorAs(t, executeResumeWorkflow(args...), &exitErr)
	require.Equal(t, 23, exitErr.ExitCode())
}

func findResumeRun(t *testing.T, home string) string {
	t.Helper()
	pattern := filepath.Join(home, ".config", "software-factory", "logs", "*", "*", "run-*", executionlog.StageStatusFilename)
	paths, err := filepath.Glob(pattern)
	require.NoError(t, err)
	require.Len(t, paths, 1)
	return filepath.Dir(paths[0])
}

func readResumeCapture(t *testing.T, path string) []resumeCapture {
	t.Helper()
	file, err := os.Open(path)
	require.NoError(t, err)
	defer file.Close()
	decoder := json.NewDecoder(file)
	var calls []resumeCapture
	for {
		var call resumeCapture
		err := decoder.Decode(&call)
		if errors.Is(err, io.EOF) {
			return calls
		}
		require.NoError(t, err)
		calls = append(calls, call)
	}
}

func resumeArgValues(args []string, flag string) []string {
	var values []string
	for i, arg := range args {
		if arg == flag && i+1 < len(args) {
			values = append(values, args[i+1])
		}
	}
	return values
}

func normalizeResumePrompt(prompt string) string {
	return regexp.MustCompile(`\.soft-factory-stage-changes-[A-Za-z0-9]+\.txt`).
		ReplaceAllString(prompt, ".soft-factory-stage-changes-attempt.txt")
}

func writeResumeImplementationConfig(t *testing.T, sandboxFields string) {
	t.Helper()
	const configFormat = `{"agentSandbox":{"branch":"main"%s},"stages":{"codeReview":{"disabled":true},"securityReview":{"disabled":true},"riskClassification":{"disabled":true},"reviewChanges":{"disabled":true}}}`
	require.NoError(t, os.WriteFile(factoryConfigFile, []byte(fmt.Sprintf(configFormat, sandboxFields)), 0600))
}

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

func TestGitHubIssueWorkflowAndRecovery(t *testing.T) {
	home, capture := prepareResumeSandbox(t)
	const link = "https://github.com/acme/tool/issues/42"
	const token = "fixture-github-issue-token"
	t.Setenv(config.GitHubIssueTokenEnv, token)
	originalTransport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = originalTransport })

	requests := 0
	status := http.StatusOK
	issue := `{"title":"Fix login","body":"Original description"}`
	http.DefaultTransport = resumeRoundTripper(func(req *http.Request) (*http.Response, error) {
		requests++
		require.Equal(t, "https://api.github.com/repos/acme/tool/issues/42", req.URL.String())
		require.Equal(t, "Bearer "+token, req.Header.Get("Authorization"))
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(issue))}, nil
	})

	writeResumeImplementationConfig(t, "")
	requireResumeSandboxFailure(t, "--github-issue", link)
	runPath := findResumeRun(t, home)
	saved, err := executionlog.NewRunInputs(runPath)
	require.NoError(t, err)
	require.NotNil(t, saved)
	require.True(t, saved.Override)
	require.Equal(t, "Fix login\n\nOriginal description", saved.Task)
	require.Len(t, readResumeCapture(t, capture), 1)
	require.Equal(t, 1, requests)

	issue = `{"title":"Fix login","body":"Updated description"}`
	require.NoError(t, os.Remove(capture))
	requireResumeSandboxFailure(t, "continue", "--github-issue", link)
	calls := readResumeCapture(t, capture)
	require.Len(t, calls, 1)
	require.Equal(t, "resume", calls[0].Args[0])
	require.Contains(t, calls[0].Prompt, "Updated description")
	require.Equal(t, 2, requests)

	status = http.StatusNotFound
	require.NoError(t, os.Remove(capture))
	require.ErrorContains(t, executeResumeWorkflow("continue", "--github-issue", link), "HTTP 404")
	require.NoFileExists(t, capture)
	require.Equal(t, 3, requests)

	t.Setenv(config.GitHubIssueTokenEnv, "")
	t.Setenv("SOFT_FACTORY_RESUME_FAIL", "")
	require.NoError(t, executeResumeWorkflow("resume", runPath))
	calls = readResumeCapture(t, capture)
	require.Len(t, calls, 1)
	require.Contains(t, calls[0].Prompt, "Original description")
	require.NotContains(t, calls[0].Prompt, "Updated description")
	require.Equal(t, 3, requests)
}

func TestGitHubIssueTaskSharedAcrossStages(t *testing.T) {
	_, capture := prepareResumeSandbox(t)
	t.Setenv("SOFT_FACTORY_RESUME_FAIL", "")
	const token = "fixture-dotenv-issue-token"
	t.Setenv(config.GitHubIssueTokenEnv, "")
	require.NoError(t, os.Unsetenv(config.GitHubIssueTokenEnv))
	require.NoError(t, os.WriteFile(".env", []byte(config.GitHubIssueTokenEnv+"="+token+"\n"), 0600))
	require.NoError(t, os.WriteFile(factoryConfigFile, []byte(`{"agentSandbox":{"branch":"main","run":{"query":"local task"}}}`), 0600))
	originalTransport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = originalTransport })
	requests := 0
	http.DefaultTransport = resumeRoundTripper(func(req *http.Request) (*http.Response, error) {
		requests++
		require.Equal(t, "Bearer "+token, req.Header.Get("Authorization"))
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"title":"Issue task","body":"Shared Markdown"}`))}, nil
	})
	require.NoError(t, executeResumeWorkflow("--github-issue", "https://github.com/another/repo/issues/7"))
	require.Equal(t, 1, requests)
	calls := readResumeCapture(t, capture)
	require.Len(t, calls, 5)
	for _, call := range calls {
		require.Contains(t, call.Prompt, "Issue task\n\nShared Markdown")
		require.NotContains(t, call.Prompt, token)
		require.NotContains(t, call.Prompt, "local task")
		for _, arg := range call.Args {
			require.NotContains(t, arg, token)
		}
	}
}

func TestGitHubIssueStartupWaitsForTask(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusNotFound} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			_, capture := prepareResumeSandbox(t)
			writeResumeImplementationConfig(t, "")
			originalTransport := http.DefaultTransport
			t.Cleanup(func() { http.DefaultTransport = originalTransport })
			started := false
			requests := 0
			http.DefaultTransport = resumeRoundTripper(func(*http.Request) (*http.Response, error) {
				requests++
				require.False(t, started, "detached startup must wait for the provider")
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(`{"title":"Issue task"}`))}, nil
			})
			err := runWorkflow(workflowOptions{
				GitHubIssueURL: "https://github.com/acme/tool/issues/42",
				reportStartup: func(err error) {
					require.NoError(t, err)
					require.Equal(t, 1, requests)
					require.NoFileExists(t, capture, "startup reply must precede stage execution")
					started = true
				},
			})
			require.Error(t, err) // The controlled sandbox fails after a successful lookup.
			require.Equal(t, status == http.StatusOK, started)
			if status == http.StatusNotFound {
				require.ErrorContains(t, err, "HTTP 404")
				require.NoFileExists(t, capture)
			}
		})
	}
}

func TestExistingRemoteTaskStartupTiming(t *testing.T) {
	_, capture := prepareResumeSandbox(t)
	writeResumeImplementationConfig(t, "")
	t.Setenv(config.TrelloAPIKeyEnv, "test")
	t.Setenv(config.TrelloAPITokenEnv, "test")
	originalTransport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = originalTransport })
	started := false
	http.DefaultTransport = resumeRoundTripper(func(*http.Request) (*http.Response, error) {
		require.True(t, started, "existing providers acknowledge startup before fetching")
		return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader(""))}, nil
	})
	err := runWorkflow(workflowOptions{
		TrelloURL:     "https://trello.com/c/Ab12Cd34",
		reportStartup: func(err error) { require.NoError(t, err); started = true },
	})
	require.ErrorContains(t, err, "HTTP 404")
	require.True(t, started)
	require.NoFileExists(t, capture)
}
