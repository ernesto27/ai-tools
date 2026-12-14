package sandbox

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"soft-factory/internal/config"
	"soft-factory/internal/executionlog"
	"soft-factory/skills"
)

type promptCapture struct {
	SecretInEnvironment bool
	Directory           string
	Args                []string
	Prompt              string
	Attachment          string
}

// A controlled subprocess receives the same -f file as a real sandbox.
func TestPromptSandboxHelper(t *testing.T) {
	if os.Getenv("SOFT_FACTORY_PROMPT_HELPER") != "1" {
		return
	}
	args := os.Args
	for i, arg := range args {
		if arg == "--" {
			args = args[i+1:]
			break
		}
	}
	directory, err := os.Getwd()
	require.NoError(t, err)
	capture := promptCapture{Args: args, Directory: directory}
	for _, value := range os.Environ() {
		if strings.Contains(value, "secret-run") || strings.Contains(value, "secret-resume") || strings.Contains(value, "secret-reviewer") {
			capture.SecretInEnvironment = true
		}
	}
	_, codexKeyInherited := os.LookupEnv(codexAPIKeyEnv)
	_, claudeKeyInherited := os.LookupEnv(claudeAPIKeyEnv)
	_, jiraTokenInherited := os.LookupEnv(config.JiraAPITokenEnv)
	_, trelloKeyInherited := os.LookupEnv(config.TrelloAPIKeyEnv)
	_, trelloTokenInherited := os.LookupEnv(config.TrelloAPITokenEnv)
	_, githubIssueTokenInherited := os.LookupEnv(config.GitHubIssueTokenEnv)
	capture.SecretInEnvironment = capture.SecretInEnvironment || codexKeyInherited || claudeKeyInherited ||
		jiraTokenInherited || trelloKeyInherited || trelloTokenInherited || githubIssueTokenInherited
	var interrupted chan os.Signal
	if os.Getenv("SOFT_FACTORY_PROMPT_WAIT") == "1" {
		interrupted = make(chan os.Signal, 1)
		signal.Notify(interrupted, os.Interrupt)
	}
	var promptContents []string
	for i, arg := range args {
		if (arg == "-f" || arg == "--filePrompt") && i+1 < len(args) && os.Getenv("SOFT_FACTORY_ARGS_ONLY") != "1" {
			text, err := os.ReadFile(args[i+1])
			require.NoError(t, err)
			promptContents = append(promptContents, string(text))
		}
	}
	for i, arg := range args {
		if arg == "--file" && i+1 < len(args) && filepath.Base(args[i+1]) == contextFilename {
			text, err := os.ReadFile(args[i+1])
			require.NoError(t, err)
			capture.Attachment = string(text)
		}
	}
	capture.Prompt = strings.Join(promptContents, "\n\n")
	data, err := json.Marshal(capture)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(os.Getenv("SOFT_FACTORY_CAPTURE"), data, 0600))
	if interrupted != nil {
		<-interrupted
		os.Exit(130)
	}
	if stderr := os.Getenv("SOFT_FACTORY_PROMPT_STDERR"); stderr != "" {
		fmt.Fprintln(os.Stderr, stderr)
	}
	if stdout := os.Getenv("SOFT_FACTORY_PROMPT_STDOUT"); stdout != "" {
		fmt.Fprintln(os.Stdout, stdout)
	}
	// Emulate agent-authored reports in the host worktree, never /workspace itself.
	// The reports land in the invocation directory, like a relative agent write.
	writeReports := func() {
		for _, path := range regexp.MustCompile(`/workspace/\.soft-factory-[A-Za-z0-9._-]+`).FindAllString(capture.Prompt, -1) {
			content := "No code changes made.\n"
			if strings.HasSuffix(path, "-review.txt") && os.Getenv("SOFT_FACTORY_SECURITY_REPORT") != "" {
				content = os.Getenv("SOFT_FACTORY_SECURITY_REPORT")
			}
			if strings.HasPrefix(filepath.Base(path), ".soft-factory-risk-result-") && strings.HasSuffix(path, ".json") {
				content = `{"classification":"LOW"}`
			}
			require.NoError(t, os.WriteFile(filepath.Base(path), []byte(content), 0600))
		}
	}
	if os.Getenv("SOFT_FACTORY_PROMPT_FAIL") == "1" {
		if os.Getenv("SOFT_FACTORY_PROMPT_PARTIAL_REPORT") == "1" {
			writeReports()
		}
		os.Exit(17)
	}
	writeReports()
}

func preparePromptSandbox(t *testing.T) string {
	t.Helper()
	t.Setenv(codexAPIKeyEnv, "")
	t.Setenv(claudeAPIKeyEnv, "")
	t.Setenv("HOME", t.TempDir())
	root := t.TempDir()
	t.Chdir(root)
	t.Setenv("TMPDIR", t.TempDir())
	for _, args := range [][]string{{"init", "-b", "main"}, {"config", "user.name", "Test"}, {"config", "user.email", "test@example.com"}} {
		out, err := exec.Command("git", args...).CombinedOutput()
		require.NoError(t, err, "%s", out)
	}
	require.NoError(t, os.WriteFile("tracked.txt", []byte("base\n"), 0600))
	for _, args := range [][]string{{"add", "tracked.txt"}, {"commit", "-m", "initial"}} {
		out, err := exec.Command("git", args...).CombinedOutput()
		require.NoError(t, err, "%s", out)
	}
	require.NoError(t, os.WriteFile("task.txt", []byte("file task {{literal}} 100%"), 0600))
	bin := filepath.Join(root, "bin")
	require.NoError(t, os.Mkdir(bin, 0700))
	exe, err := os.Executable()
	require.NoError(t, err)
	script := "#!/bin/sh\nexec \"$SOFT_FACTORY_TEST_EXE\" -test.run='^TestPromptSandboxHelper$' -- \"$@\"\n"
	require.NoError(t, os.WriteFile(filepath.Join(bin, "agent-sandbox"), []byte(script), 0700))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("SOFT_FACTORY_TEST_EXE", exe)
	t.Setenv("SOFT_FACTORY_PROMPT_HELPER", "1")
	capture := filepath.Join(root, "capture.json")
	t.Setenv("SOFT_FACTORY_CAPTURE", capture)
	return capture
}

func readPromptCapture(t *testing.T, path string) promptCapture {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var capture promptCapture
	require.NoError(t, json.Unmarshal(data, &capture))
	return capture
}

func TestStagePromptIntegration(t *testing.T) {
	// Read frozen expectations before entering temporary invocation repositories.
	baseline := map[string]string{}
	for _, name := range []string{"task.txt", "supporting-context.txt", "custom-skill.txt", "reviewer-scope.txt", "review.txt", "review-report.txt", "stage-changes.txt", "risk-classification.txt", "review-changes.txt", "no-review-reports.txt", "disabled-reviews.txt"} {
		data, err := os.ReadFile(filepath.Join("..", "prompts", "testdata", name+".golden"))
		require.NoError(t, err)
		baseline[name] = string(data)
	}
	frozen := func(name string, fields map[string]string) string {
		pairs := []string{}
		for key, value := range fields {
			marker := "VALUE_" + key + " {{literal}} 100%"
			pairs = append(pairs, strconv.Quote(marker), strconv.Quote(value), marker, value)
		}
		return strings.NewReplacer(pairs...).Replace(baseline[name])
	}
	bundledSkills := map[string]string{}
	for _, name := range []string{"code-review", "security-review", "risk-classification", "review-changes"} {
		data, err := skills.ReadFile(name + "/SKILL.md")
		require.NoError(t, err)
		bundledSkills[name] = string(data)
	}
	for _, stage := range []string{"implementation", "code-review", "security-review", "risk-classification", "review-changes"} {
		for _, logged := range []bool{false, true} {
			if stage == "review-changes" && !logged {
				continue
			} // Existing contract requires a log directory.
			for _, custom := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/log=%t/custom=%t", stage, logged, custom), func(t *testing.T) {
					capturePath := preparePromptSandbox(t)
					input := TaskContext{TaskOverride: "task {{literal}} <code> 100%", Documents: "document body", Branch: "main"}
					if logged {
						run, err := executionlog.NewRun("main", executionlog.CommandRun, nil)
						require.NoError(t, err)
						input.Log = run
						t.Cleanup(func() { run.Finish(nil) })
						if stage != "review-changes" {
							run.StartStage(map[string]config.Stage{
								"implementation":      config.StageImplementation,
								"code-review":         config.StageCodeReview,
								"security-review":     config.StageSecurityReview,
								"risk-classification": config.StageRiskClassification,
							}[stage])
						}
					}
					var project *ProjectSkill
					if custom {
						project = &ProjectSkill{Name: "project", Content: "project skill {{literal}} <code> 100%"}
					}
					input.CustomSkills = ProjectSkills{Implementation: project, CodeReview: project, SecurityReview: project, RiskClassification: project, ReviewChanges: project}
					hostEvidence := ""
					if stage == "review-changes" {
						snapshot, err := changeEvidence(context.Background(), "main")
						require.NoError(t, err)
						hostEvidence = snapshot.Text
					}
					var err error
					switch stage {
					case "implementation":
						err = Run(input)
					case "code-review":
						_, err = Review(input)
					case "security-review":
						_, err = SecurityReview(input)
					case "risk-classification":
						err = RiskClassification(input, nil, []config.Stage{config.StageCodeReview, config.StageSecurityReview})
					case "review-changes":
						err = ReviewChanges(input)
					}
					require.NoError(t, err)
					capture := readPromptCapture(t, capturePath)
					task := frozen("task.txt", map[string]string{"Task": input.TaskOverride}) + frozen("supporting-context.txt", map[string]string{"Documents": input.Documents})
					additional := ""
					if custom {
						scope := ""
						if stage == "code-review" || stage == "security-review" {
							scope = baseline["reviewer-scope.txt"]
						}
						additional = frozen("custom-skill.txt", map[string]string{"Name": project.Name, "Scope": scope, "Content": project.Content})
					}
					want := task
					got := capture.Prompt
					switch stage {
					case "implementation":
						want += additional
					case "code-review", "security-review":
						want = frozen("review.txt", map[string]string{"Skill": bundledSkills[stage], "AdditionalSkill": additional, "Task": task})
						path := regexp.MustCompile(`/workspace/\.soft-factory-stage-changes-[A-Za-z0-9]+-review\.txt`).FindString(capture.Prompt)
						require.NotEmpty(t, path)
						want += frozen("review-report.txt", map[string]string{"ReportPath": path})
					case "risk-classification":
						evidence := baseline["no-review-reports.txt"] + frozen("disabled-reviews.txt", map[string]string{"Stages": "codeReview, securityReview"})
						want = frozen("risk-classification.txt", map[string]string{"ReportDirectory": "/workspace", "Skill": bundledSkills[stage], "AdditionalSkill": additional, "Task": task, "ReviewEvidence": evidence})
					case "review-changes":
						path := regexp.MustCompile(`/workspace/\.soft-factory-review-changes-[0-9]+\.md`).FindString(capture.Prompt)
						require.NotEmpty(t, path)
						want = frozen("review-changes.txt", map[string]string{"ReportPath": path, "Skill": bundledSkills[stage], "AdditionalSkill": additional, "Task": task, "HostEvidence": hostEvidence})
						report, err := os.ReadFile(filepath.Join(input.Log.Path(), "05-reviewChanges.md"))
						require.NoError(t, err)
						require.Equal(t, "No code changes made.\n", string(report))
					}
					if logged && stage == "risk-classification" {
						path := regexp.MustCompile(`/workspace/\.soft-factory-risk-result-[A-Za-z0-9]+\.json`).FindString(capture.Prompt)
						require.NotEmpty(t, path)
						require.True(t, strings.HasPrefix(capture.Prompt, want))
						resultInstructions := strings.TrimPrefix(capture.Prompt, want)
						require.Contains(t, resultInstructions, path)
						require.Contains(t, resultInstructions, `{"classification":"LOW"}`)
						got = strings.TrimSuffix(capture.Prompt, resultInstructions)
					} else if logged && stage != "review-changes" {
						path := regexp.MustCompile(`/workspace/\.soft-factory-stage-changes-[A-Za-z0-9]+\.txt`).FindString(capture.Prompt)
						require.NotEmpty(t, path)
						want += frozen("stage-changes.txt", map[string]string{"ReportPath": path})
					}
					require.Equal(t, want, got)
					mode := "resume"
					if stage == "implementation" {
						mode = "run"
					}
					wantArgs := []string{mode}
					if stage == "risk-classification" || stage == "review-changes" {
						wantArgs = append(wantArgs, "--push=false", "--pr=false")
					}
					promptPath := ""
					for i, arg := range capture.Args {
						if arg == "-f" {
							promptPath = capture.Args[i+1]
						}
					}
					wantArgs = append(wantArgs, "-f", promptPath, "--branch", "main")
					require.Equal(t, wantArgs, capture.Args)

					_, err = os.Stat(promptPath)
					require.ErrorIs(t, err, os.ErrNotExist)

					if logged && stage != "review-changes" {
						input.Log.FinishStage(nil)
						files, err := filepath.Glob(filepath.Join(input.Log.Path(), "*.log"))
						require.NoError(t, err)
						found := false
						for _, path := range files {
							text, err := os.ReadFile(path)
							require.NoError(t, err)
							if strings.Contains(string(text), capture.Prompt) {
								found = true
							}
						}
						require.True(t, found)
					}
				})
			}
		}
	}
}

func TestImplementationPromptModes(t *testing.T) {
	for _, continuing := range []bool{false, true} {
		t.Run(fmt.Sprintf("continue=%t", continuing), func(t *testing.T) {
			path := preparePromptSandbox(t)
			require.NoError(t, Run(TaskContext{Branch: "main", Continue: continuing, Config: taskFileConfig(t)}))
			got := readPromptCapture(t, path)
			want := "file task {{literal}} 100%"
			require.Equal(t, want, got.Prompt)
			mode := "run"
			if continuing {
				mode = "resume"
			}
			require.Len(t, got.Args, 5)
			require.Equal(t, []string{mode, "-f", got.Args[2], "--branch", "main"}, got.Args)
		})
	}
}

func TestImplementationCustomSkillPromptModes(t *testing.T) {
	for _, continuing := range []bool{false, true} {
		t.Run(fmt.Sprintf("continue=%t", continuing), func(t *testing.T) {
			path := preparePromptSandbox(t)
			// Resume must still use the local run task as its source.
			cfg := decodeConfig(t, `{"run":{"filePrompt":["task.txt"]},"resume":{"filePrompt":["missing-resume-task.txt"]}}`)
			require.NoError(t, Run(TaskContext{
				Branch: "main", Continue: continuing, Config: cfg,
				CustomSkills: ProjectSkills{Implementation: &ProjectSkill{
					Name: "implementation-guide", Content: "Follow project implementation guidance.",
				}},
			}))
			got := readPromptCapture(t, path)
			require.Equal(t, "file task {{literal}} 100%\n## Additional project skill: implementation-guide\n\nFollow project implementation guidance.\n", got.Prompt)
			mode := "run"
			if continuing {
				mode = "resume"
			}
			require.Len(t, got.Args, 5)
			require.Equal(t, []string{mode, "-f", got.Args[2], "--branch", "main"}, got.Args)
			_, err := os.Stat(got.Args[2])
			require.True(t, os.IsNotExist(err), "temporary prompt should be removed")
		})
	}
}

func TestPromptCleanupAfterSandboxFailure(t *testing.T) {
	path := preparePromptSandbox(t)
	t.Setenv("SOFT_FACTORY_PROMPT_FAIL", "1")

	_, err := Review(TaskContext{TaskOverride: "task", Branch: "main"})
	require.Error(t, err)

	got := readPromptCapture(t, path)
	for i, arg := range got.Args {
		if arg == "-f" {
			_, err := os.Stat(got.Args[i+1])
			require.ErrorIs(t, err, os.ErrNotExist)
		}
	}
}

func TestMultipleTaskFilesIntegration(t *testing.T) {
	for _, mode := range []string{
		"run", "continue", "context", "custom-skill", "logged-run",
		"review", "security", "risk", "walkthrough", "override",
	} {
		t.Run(mode, func(t *testing.T) {
			capturePath := preparePromptSandbox(t)
			require.NoError(t, os.WriteFile("a,b c.md", []byte("second task\n"), 0600))
			cfg := decodeConfig(t, `{"run":{"filePrompt":["task.txt","a,b c.md"]},"resume":{"filePrompt":["missing-resume.txt"]}}`)
			input := TaskContext{Config: cfg, Branch: "main"}
			if mode == "continue" {
				input.Continue = true
			}
			if mode == "context" {
				input.Documents = "supporting context"
			}
			if mode == "custom-skill" {
				input.CustomSkills.Implementation = &ProjectSkill{Name: "project", Content: "extra instructions"}
			}
			if mode == "walkthrough" || mode == "logged-run" {
				run, err := executionlog.NewRun("main", executionlog.CommandRun, nil)
				require.NoError(t, err)
				input.Log = run
				t.Cleanup(func() { run.Finish(nil) })
				if mode == "logged-run" {
					run.StartStage(config.StageImplementation)
				}
			}
			if mode == "override" {
				input.TaskOverride = "Jira override task"
				input.Config = decodeConfig(t, `{"run":{"filePrompt":["missing-local.txt"]}}`)
			}
			var err error
			switch mode {
			case "review":
				_, err = Review(input)
			case "security":
				_, err = SecurityReview(input)
			case "risk":
				err = RiskClassification(input, nil, []config.Stage{config.StageCodeReview, config.StageSecurityReview})
			case "walkthrough":
				err = ReviewChanges(input)
			default:
				err = Run(input)
			}
			require.NoError(t, err)
			got := readPromptCapture(t, capturePath)
			combined := "file task {{literal}} 100%\n\nsecond task\n"
			if mode == "override" {
				require.Contains(t, got.Prompt, "Jira override task")
				require.NotContains(t, got.Prompt, "file task")
			} else {
				require.Contains(t, got.Prompt, combined)
			}
			require.NotContains(t, got.Args, "missing-resume.txt")
			if mode == "run" {
				require.Equal(t, combined, got.Prompt)
			}
			require.NotContains(t, got.Args, "task.txt")
			require.NotContains(t, got.Args, "a,b c.md")
			prompts := 0
			for i, arg := range got.Args {
				if arg == "-f" {
					prompts++
					_, statErr := os.Stat(got.Args[i+1])
					require.ErrorIs(t, statErr, os.ErrNotExist)
				}
			}
			require.Equal(t, 1, prompts)
			assertNoConfigArtifacts(t)
		})
	}
}

func TestInlineTaskStageIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("runs Git and a controlled Agent Sandbox subprocess")
	}
	capturePath := preparePromptSandbox(t)
	const task = "  inline task {{literal}}\nsecond line  "
	cfg := decodeConfig(t, `{"run":{"query":"  inline task {{literal}}\nsecond line  "},`+
		`"resume":{"query":"unexpected resume query","filePrompt":["missing-resume.txt"]}}`)
	input := TaskContext{Config: cfg, Branch: "main"}

	for _, continuing := range []bool{false, true} {
		input.Continue = continuing
		require.NoError(t, Run(input))
		got := readPromptCapture(t, capturePath)
		require.Equal(t, task, got.Prompt)
		require.NotContains(t, got.Args, "--query")
		require.NotContains(t, got.Args, "--filePrompt")
	}

	_, err := Review(input)
	require.NoError(t, err)
	got := readPromptCapture(t, capturePath)
	require.Contains(t, got.Prompt, task)
	require.NotContains(t, got.Args, "--query")
	require.NotContains(t, got.Args, "--filePrompt")
}

func TestMissingTaskFileStopsGeneratedStage(t *testing.T) {
	capturePath := preparePromptSandbox(t)
	cfg := decodeConfig(t, `{"run":{"filePrompt":["task.txt","missing.txt"]}}`)
	err := Run(TaskContext{Config: cfg, Continue: true, Branch: "main"})
	require.ErrorIs(t, err, os.ErrNotExist)
	require.ErrorContains(t, err, `filePrompt[1] "missing.txt"`)
	_, statErr := os.Stat(capturePath)
	require.ErrorIs(t, statErr, os.ErrNotExist)
	files, err := filepath.Glob(filepath.Join(os.Getenv("TMPDIR"), "factory-prompt-*.txt"))
	require.NoError(t, err)
	require.Empty(t, files)
}

func TestOversizedStagePrompts(t *testing.T) {
	for _, tc := range []struct {
		stage    config.Stage
		resume   bool
		findings bool
		run      func(TaskContext) error
	}{
		{stage: config.StageImplementation, run: Run},
		{stage: config.StageImplementation, resume: true, run: Run},
		{stage: config.StageCodeReview, run: func(input TaskContext) error { _, err := Review(input); return err }},
		{stage: config.StageSecurityReview, run: func(input TaskContext) error { _, err := SecurityReview(input); return err }},
		{stage: config.StageSecurityReview, findings: true, run: func(input TaskContext) error { _, err := SecurityReview(input); return err }},
		{stage: config.StageRiskClassification, run: func(input TaskContext) error { return RiskClassification(input, nil, nil) }},
		{stage: config.StageReviewChanges, run: ReviewChanges},
	} {
		t.Run(fmt.Sprintf("%s/resume=%t/findings=%t", tc.stage, tc.resume, tc.findings), func(t *testing.T) {
			capturePath := preparePromptSandbox(t)
			patch := strings.Repeat("long tracked source change\n", 7000)
			require.NoError(t, os.WriteFile("tracked.txt", []byte(patch), 0600))
			const attachment = "existing.txt"
			require.NoError(t, os.WriteFile(attachment, []byte("existing"), 0600))
			cfg := decodeConfig(t, `{"file":["existing.txt"],"run":{"filePrompt":["task.txt"]}}`)
			cfg.Stages.SecurityReview.SaveFindings = tc.findings
			run, err := executionlog.NewRun("main", executionlog.CommandRun, nil)
			require.NoError(t, err)
			defer run.Finish(nil)
			run.StartStage(tc.stage)
			const task = "Original task and required plan"
			documents := strings.Repeat("supplementary evidence\n", 7000)
			input := TaskContext{Config: cfg, Log: run, Branch: "main", Continue: tc.resume, TaskOverride: task, Documents: documents}
			require.NoError(t, tc.run(input))
			got := readPromptCapture(t, capturePath)
			require.LessOrEqual(t, len(got.Prompt), stagePromptLimit)
			require.Contains(t, got.Prompt, task)
			require.Contains(t, got.Prompt, "/agent-sandbox-files/2/factory-context.txt")
			require.Contains(t, got.Attachment, documents)
			require.Contains(t, got.Args, attachment)
			mount := got.Args[len(got.Args)-2:]
			require.Equal(t, "--file", mount[0])
			require.Equal(t, contextFilename, filepath.Base(mount[1]))
			_, err = os.Stat(mount[1])
			require.ErrorIs(t, err, os.ErrNotExist)
			for i, arg := range got.Args {
				if arg == "-f" {
					_, err = os.Stat(got.Args[i+1])
					require.ErrorIs(t, err, os.ErrNotExist)
				}
			}
			if tc.findings || tc.stage == config.StageReviewChanges {
				require.Contains(t, got.Prompt, "Git status (one entry per file):")
				require.Contains(t, got.Attachment, "Tracked file patch against base:")
				require.Contains(t, got.Attachment, strings.Repeat("+long tracked source change\n", 7000))
			}
			if tc.stage == config.StageReviewChanges {
				_, err = os.Stat(filepath.Join(run.Path(), "05-reviewChanges.md"))
				require.NoError(t, err)
			}
			run.FinishStage(nil)
			logPaths, err := filepath.Glob(filepath.Join(run.Path(), "*.log"))
			require.NoError(t, err)
			require.NotEmpty(t, logPaths)
			var logs strings.Builder
			for _, path := range logPaths {
				data, err := os.ReadFile(path)
				require.NoError(t, err)
				logs.Write(data)
			}
			require.Contains(t, logs.String(), "Moved to read-only attachment:")
			require.Contains(t, logs.String(), "supplementary documents")
			if tc.findings || tc.stage == config.StageReviewChanges {
				require.Contains(t, logs.String(), "Moved to read-only attachment: host Git evidence, supplementary documents")
			}
			require.NoError(t, os.Remove(capturePath))
			input.TaskOverride = strings.Repeat("ñ", stagePromptLimit)
			require.ErrorContains(t, tc.run(input), "stage prompt exceeds budget")
			_, err = os.Stat(capturePath)
			require.ErrorIs(t, err, os.ErrNotExist)
		})
	}
}

func TestOversizedConfiguredTaskDoesNotLaunch(t *testing.T) {
	capturePath := preparePromptSandbox(t)
	require.NoError(t, os.WriteFile("supplemental-task.txt", []byte(strings.Repeat("x", stagePromptLimit)), 0600))
	cfg := decodeConfig(t, `{"run":{"filePrompt":["task.txt","supplemental-task.txt"]}}`)
	require.ErrorContains(t, Run(TaskContext{Config: cfg, Branch: "main"}), "stage prompt exceeds budget")
	_, err := os.Stat(capturePath)
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestWalkthroughKeepsSandboxStderrOnFailure(t *testing.T) {
	preparePromptSandbox(t)
	t.Setenv("SOFT_FACTORY_PROMPT_FAIL", "1")
	t.Setenv("SOFT_FACTORY_PROMPT_STDERR", "fixture sandbox error")
	t.Setenv("SOFT_FACTORY_PROMPT_STDOUT", "fixture sandbox stdout")
	run, err := executionlog.NewRun("main", executionlog.CommandRun, nil)
	require.NoError(t, err)
	defer run.Finish(nil)
	run.StartStage(config.StageReviewChanges)
	err = ReviewChanges(TaskContext{Config: taskFileConfig(t), Branch: "main", Log: run})
	require.ErrorContains(t, err, "exit status 17")
	require.NotContains(t, err.Error(), "lstat")
	run.FinishStage(err)
	data, err := os.ReadFile(filepath.Join(run.Path(), "05-reviewChanges.log"))
	require.NoError(t, err)
	require.Contains(t, string(data), "--- OUTPUT (stderr) ---\nfixture sandbox error")
	// The walkthrough streams its own stdout to the terminal only.
	require.NotContains(t, string(data), "fixture sandbox stdout")
	_, err = os.Stat(filepath.Join(run.Path(), "05-reviewChanges.md"))
	require.ErrorIs(t, err, os.ErrNotExist)
}

// Stages other than the walkthrough keep sandbox stdout in the stage log, where
// execution-log parsing reads token usage and cost.
func TestImplementationKeepsSandboxStdout(t *testing.T) {
	preparePromptSandbox(t)
	t.Setenv("SOFT_FACTORY_PROMPT_STDERR", "fixture sandbox error")
	t.Setenv("SOFT_FACTORY_PROMPT_STDOUT", "fixture sandbox stdout")
	run, err := executionlog.NewRun("main", executionlog.CommandRun, nil)
	require.NoError(t, err)
	defer run.Finish(nil)
	run.StartStage(config.StageImplementation)
	require.NoError(t, Run(TaskContext{Config: taskFileConfig(t), Branch: "main", Log: run}))
	run.FinishStage(nil)
	data, err := os.ReadFile(filepath.Join(run.Path(), "01-implementation.log"))
	require.NoError(t, err)
	require.Contains(t, string(data), "--- OUTPUT ---\nfixture sandbox stdout")
	require.Contains(t, string(data), "--- OUTPUT (stderr) ---\nfixture sandbox error")
}

// A failed walkthrough removes its partial report from the project directory,
// not only from the worktree root.
func TestFailedWalkthroughRemovesProjectReport(t *testing.T) {
	preparePromptSandbox(t)
	root, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Mkdir(filepath.Join(root, "project"), 0o700))
	t.Chdir(filepath.Join(root, "project"))
	t.Setenv("SOFT_FACTORY_PROMPT_FAIL", "1")
	t.Setenv("SOFT_FACTORY_PROMPT_PARTIAL_REPORT", "1")
	run, err := executionlog.NewRun("main", executionlog.CommandRun, nil)
	require.NoError(t, err)
	defer run.Finish(nil)
	run.StartStage(config.StageReviewChanges)
	err = ReviewChanges(TaskContext{TaskOverride: "task", Branch: "main", Log: run})
	require.ErrorContains(t, err, "exit status 17")
	run.FinishStage(err)
	for _, directory := range []string{root, filepath.Join(root, "project")} {
		left, globErr := filepath.Glob(filepath.Join(directory, ".soft-factory-review-changes-*.md"))
		require.NoError(t, globErr)
		require.Empty(t, left, "partial walkthrough left in %s", directory)
	}
}
