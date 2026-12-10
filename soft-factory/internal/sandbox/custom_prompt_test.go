package sandbox

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"soft-factory/internal/config"
	"soft-factory/internal/executionlog"
	"soft-factory/internal/prompts"
	"soft-factory/skills"
)

func TestLoadCustomPrompt(t *testing.T) {
	files := []string{CodeReviewPromptFile, SecurityReviewPromptFile, ReviewChangesPromptFile}
	for _, file := range files {
		other := ""
		for _, name := range files {
			if name != file {
				other = name
				break
			}
		}
		t.Run(file, func(t *testing.T) {
			tests := []struct {
				name    string
				prepare func(t *testing.T, dir string)
				want    string
				wantErr string
			}{
				{name: "missing folder", prepare: func(t *testing.T, dir string) {}},
				{name: "other names are ignored", prepare: func(t *testing.T, dir string) {
					require.NoError(t, os.Mkdir(filepath.Join(dir, CustomPromptDir), 0700))
					for _, name := range []string{"code_review.md", "codereview.md", "code-review.txt", "security_review.md", "security-review.txt", "notes.md", other} {
						require.NoError(t, os.WriteFile(filepath.Join(dir, CustomPromptDir, name), []byte("ignored"), 0600))
					}
				}},
				{name: "exact name is used", want: "Custom review prompt.\n", prepare: func(t *testing.T, dir string) {
					require.NoError(t, os.Mkdir(filepath.Join(dir, CustomPromptDir), 0700))
					require.NoError(t, os.WriteFile(filepath.Join(dir, CustomPromptDir, file), []byte("Custom review prompt.\n"), 0600))
				}},
				{name: "directory", wantErr: "must be a file", prepare: func(t *testing.T, dir string) {
					require.NoError(t, os.MkdirAll(filepath.Join(dir, CustomPromptDir, file), 0700))
				}},
				{name: "empty", wantErr: "must not be empty", prepare: func(t *testing.T, dir string) {
					require.NoError(t, os.Mkdir(filepath.Join(dir, CustomPromptDir), 0700))
					require.NoError(t, os.WriteFile(filepath.Join(dir, CustomPromptDir, file), []byte(" \n\t"), 0600))
				}},
			}
			for _, tc := range tests {
				t.Run(tc.name, func(t *testing.T) {
					dir := t.TempDir()
					tc.prepare(t, dir)
					custom, err := LoadCustomPrompt(dir, file)
					if tc.wantErr != "" {
						require.ErrorContains(t, err, tc.wantErr)
						require.ErrorContains(t, err, filepath.Join(dir, CustomPromptDir, file))
						require.Nil(t, custom)
						return
					}
					require.NoError(t, err)
					if tc.want == "" {
						require.Nil(t, custom)
						return
					}
					require.Equal(t, &CustomPrompt{Path: filepath.Join(dir, CustomPromptDir, file), Content: tc.want}, custom)
				})
			}
		})
	}
}

func TestCodeReviewCustomPromptReplacesDefaults(t *testing.T) {
	codeSkill, err := skills.ReadFile("code-review/SKILL.md")
	require.NoError(t, err)
	reviewBody, err := prompts.Render("review.txt", map[string]any{"Skill": "", "AdditionalSkill": "", "Task": ""})
	require.NoError(t, err)
	for _, withSkill := range []bool{false, true} {
		for _, logged := range []bool{false, true} {
			t.Run(map[bool]string{false: "no-skill", true: "skill"}[withSkill]+map[bool]string{false: "/no-log", true: "/log"}[logged], func(t *testing.T) {
				capturePath := preparePromptSandbox(t)
				custom := &CustomPrompt{Path: "custom-prompts/code-review.md", Content: "Custom review {{.Task}} 100%"}
				input := TaskContext{TaskOverride: "task {{literal}}", Documents: "document body", Branch: "main", CustomPrompts: CustomPrompts{CodeReview: custom}}
				var project *ProjectSkill
				if withSkill {
					project = &ProjectSkill{Name: "project", Content: "project skill"}
					input.CustomSkills.CodeReview = project
				}
				if logged {
					run, err := executionlog.NewRun("main", executionlog.CommandRun, nil)
					require.NoError(t, err)
					input.Log = run
					t.Cleanup(func() { run.Finish(nil) })
					run.StartStage(config.StageCodeReview)
				}

				_, err := Review(input)
				require.NoError(t, err)

				capture := readPromptCapture(t, capturePath)
				additional, err := customSkillPrompt(project, true)
				require.NoError(t, err)
				task, err := renderTaskPrompt(input.TaskOverride, input.Documents)
				require.NoError(t, err)
				reportPath := regexp.MustCompile(`/workspace/\.soft-factory-stage-changes-[A-Za-z0-9]+-review\.txt`).FindString(capture.Prompt)
				require.NotEmpty(t, reportPath)
				report, err := prompts.Render("review-report.txt", map[string]any{"ReportPath": reportPath})
				require.NoError(t, err)
				want := custom.Content + "\n" + additional + task + report
				if logged {
					summaryPath := regexp.MustCompile(`/workspace/\.soft-factory-stage-changes-[A-Za-z0-9]+\.txt`).FindString(capture.Prompt)
					require.NotEmpty(t, summaryPath)
					summary, err := prompts.Render("stage-changes.txt", map[string]any{"ReportPath": summaryPath})
					require.NoError(t, err)
					want += summary
				}
				require.Equal(t, want, capture.Prompt)
				require.NotContains(t, capture.Prompt, string(codeSkill))
				require.NotContains(t, capture.Prompt, strings.TrimSpace(reviewBody[:200]))
			})
		}
	}
}

func TestSecurityReviewCustomPromptReplacesDefaults(t *testing.T) {
	securitySkill, err := skills.ReadFile("security-review/SKILL.md")
	require.NoError(t, err)
	reviewBody, err := prompts.Render("review.txt", map[string]any{"Skill": "", "AdditionalSkill": "", "Task": ""})
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(reviewBody, "\n"))
	defaultText := strings.TrimSpace(reviewBody[:200])
	for _, withSkill := range []bool{false, true} {
		for _, logged := range []bool{false, true} {
			t.Run(map[bool]string{false: "no-skill", true: "skill"}[withSkill]+map[bool]string{false: "/no-log", true: "/log"}[logged], func(t *testing.T) {
				capturePath := preparePromptSandbox(t)
				custom := &CustomPrompt{Path: "custom-prompts/security-review.md", Content: "Custom security {{.Task}} 100%"}
				input := TaskContext{TaskOverride: "task {{literal}}", Documents: "document body", Branch: "main", CustomPrompts: CustomPrompts{SecurityReview: custom}}
				var project *ProjectSkill
				if withSkill {
					project = &ProjectSkill{Name: "project", Content: "project skill"}
					input.CustomSkills.SecurityReview = project
				}
				if logged {
					run, err := executionlog.NewRun("main", executionlog.CommandRun, nil)
					require.NoError(t, err)
					input.Log = run
					t.Cleanup(func() { run.Finish(nil) })
					run.StartStage(config.StageSecurityReview)
				}

				_, err := SecurityReview(input)
				require.NoError(t, err)

				capture := readPromptCapture(t, capturePath)
				additional, err := customSkillPrompt(project, true)
				require.NoError(t, err)
				task, err := renderTaskPrompt(input.TaskOverride, input.Documents)
				require.NoError(t, err)
				reportPath := regexp.MustCompile(`/workspace/\.soft-factory-stage-changes-[A-Za-z0-9]+-review\.txt`).FindString(capture.Prompt)
				require.NotEmpty(t, reportPath)
				report, err := prompts.Render("review-report.txt", map[string]any{"ReportPath": reportPath})
				require.NoError(t, err)
				want := custom.Content + "\n" + additional + task + report
				if logged {
					summaryPath := regexp.MustCompile(`/workspace/\.soft-factory-stage-changes-[A-Za-z0-9]+\.txt`).FindString(capture.Prompt)
					require.NotEmpty(t, summaryPath)
					summary, err := prompts.Render("stage-changes.txt", map[string]any{"ReportPath": summaryPath})
					require.NoError(t, err)
					want += summary
				}
				require.Equal(t, want, capture.Prompt)
				require.NotContains(t, capture.Prompt, string(securitySkill))
				require.NotContains(t, capture.Prompt, defaultText)
			})
		}
	}
}

func TestReviewChangesCustomPromptReplacesDefaults(t *testing.T) {
	skill, err := skills.ReadFile("review-changes/SKILL.md")
	require.NoError(t, err)
	defaultBody, err := prompts.Render("review-changes.txt", map[string]any{
		"ReportPath": "report.md", "Skill": "", "AdditionalSkill": "", "Task": "", "HostEvidence": "evidence",
	})
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(defaultBody, "\nTeach a novice how the final code works"))
	defaultText := strings.TrimSpace(defaultBody[:200])
	for _, withSkill := range []bool{false, true} {
		t.Run(map[bool]string{false: "no-skill", true: "skill"}[withSkill], func(t *testing.T) {
			capturePath := preparePromptSandbox(t)
			snapshot, err := changeEvidence(context.Background(), "main")
			require.NoError(t, err)
			custom := &CustomPrompt{Path: "custom-prompts/review-changes.md", Content: "Custom walkthrough {{.Task}} 100%"}
			run, err := executionlog.NewRun("main", executionlog.CommandRun, nil)
			require.NoError(t, err)
			t.Cleanup(func() { run.Finish(nil) })
			input := TaskContext{
				TaskOverride: "task {{literal}}", Documents: "document body", Branch: "main",
				CustomPrompts: CustomPrompts{ReviewChanges: custom}, Log: run,
			}
			var project *ProjectSkill
			if withSkill {
				project = &ProjectSkill{Name: "project", Content: "project skill"}
				input.CustomSkills.ReviewChanges = project
			}

			require.NoError(t, ReviewChanges(input))

			capture := readPromptCapture(t, capturePath)
			additional, err := customSkillPrompt(project, false)
			require.NoError(t, err)
			task, err := renderTaskPrompt(input.TaskOverride, input.Documents)
			require.NoError(t, err)
			reportPath := regexp.MustCompile(`/workspace/\.soft-factory-review-changes-[0-9]+\.md`).FindString(capture.Prompt)
			require.NotEmpty(t, reportPath)
			frame, err := prompts.Render("custom-review-changes.txt", map[string]any{
				"AdditionalSkill": additional, "Task": task, "HostEvidence": snapshot.Text, "ReportPath": reportPath,
			})
			require.NoError(t, err)
			require.Equal(t, custom.Content+"\n"+frame, capture.Prompt)
			require.NotContains(t, capture.Prompt, string(skill))
			require.NotContains(t, capture.Prompt, defaultText)

			archived, err := os.ReadFile(filepath.Join(run.Path(), "05-reviewChanges.md"))
			require.NoError(t, err)
			require.Equal(t, "No code changes made.\n", string(archived))
		})
	}
}

func TestCustomPromptsStayPerStage(t *testing.T) {
	custom := &CustomPrompt{Path: "custom-prompts/override.md", Content: "Custom review only."}
	tests := []struct {
		name   string
		prompt CustomPrompts
		log    bool
		prefix string
		run    func(TaskContext) error
	}{
		{
			name:   "code review override does not change security review",
			prompt: CustomPrompts{CodeReview: custom},
			prefix: "\nYou coordinate reviews and corrections.\n",
			run: func(input TaskContext) error {
				_, err := SecurityReview(input)
				return err
			},
		},
		{
			name:   "security review override does not change code review",
			prompt: CustomPrompts{SecurityReview: custom},
			prefix: "\nYou coordinate reviews and corrections.\n",
			run: func(input TaskContext) error {
				_, err := Review(input)
				return err
			},
		},
		{
			name:   "review changes override does not change code review",
			prompt: CustomPrompts{ReviewChanges: custom},
			prefix: "\nYou coordinate reviews and corrections.\n",
			run: func(input TaskContext) error {
				_, err := Review(input)
				return err
			},
		},
		{
			name:   "code review override does not change review changes",
			prompt: CustomPrompts{CodeReview: custom},
			log:    true,
			prefix: "\nTeach a novice how the final code works",
			run:    ReviewChanges,
		},
		{
			name:   "security review override does not change review changes",
			prompt: CustomPrompts{SecurityReview: custom},
			log:    true,
			prefix: "\nTeach a novice how the final code works",
			run:    ReviewChanges,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			capturePath := preparePromptSandbox(t)
			input := TaskContext{TaskOverride: "task", Branch: "main", CustomPrompts: tc.prompt}
			if tc.log {
				logRun, err := executionlog.NewRun("main", executionlog.CommandRun, nil)
				require.NoError(t, err)
				input.Log = logRun
				t.Cleanup(func() { logRun.Finish(nil) })
			}
			require.NoError(t, tc.run(input))

			capture := readPromptCapture(t, capturePath)
			require.NotContains(t, capture.Prompt, custom.Content)
			require.True(t, strings.HasPrefix(capture.Prompt, tc.prefix))
		})
	}
}
