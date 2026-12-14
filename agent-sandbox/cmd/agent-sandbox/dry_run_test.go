package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDryRunCLI(t *testing.T) {
	for _, tt := range []struct {
		name, config, wantPrompt, wantError string
		args, wantDetails, absentDetails    []string
	}{
		{
			name:       "PR query ends with a newline",
			args:       []string{"run", "--dry-run", "-a", "codex", "--pr", "-q", "Inspect the project"},
			wantPrompt: "Inspect the project\n",
			wantDetails: []string{"<generated at runtime>", "Create or reuse an open PR into <base branch>",
				"Commit message    chosen by agent"},
		},
		{
			name:          "query preserves whitespace",
			args:          []string{"run", "--dry-run", "-a", "pi", "-q", "  inspect\nthen report  ", "-c", "Unused"},
			wantPrompt:    "  inspect\nthen report  \n",
			wantDetails:   []string{"agent configuration", "host configuration", "Leave changes uncommitted"},
			absentDetails: []string{"Commit message", "Unused"},
		},
		{
			name:          "Pi reads a configured OpenRouter key",
			config:        `{"run":{"agent":"pi","model":"openrouter/openai/gpt-6-luna","apiKey":"pi-preview-key","query":"inspect"}}`,
			args:          []string{"run", "--dry-run"},
			wantPrompt:    "inspect\n",
			wantDetails:   []string{"openrouter/openai/gpt-6-luna", "provider API key"},
			absentDetails: []string{"pi-preview-key"},
		},
		{
			name:          "Pi clears a configured key for subscription login",
			config:        `{"run":{"agent":"pi","apiKey":"pi-preview-key","query":"inspect"}}`,
			args:          []string{"run", "--dry-run", "--apiKey=", "-m", "openai-codex/gpt-6-luna"},
			wantPrompt:    "inspect\n",
			wantDetails:   []string{"openai-codex/gpt-6-luna", "host configuration"},
			absentDetails: []string{"pi-preview-key"},
		},
		{
			name:      "Pi API key needs a qualified model",
			args:      []string{"run", "--dry-run", "-a", "pi", "--apiKey", "pi-preview-key", "-q", "inspect"},
			wantError: "requires a model in provider/model format",
		},
		{
			name:      "Pi API key rejects the subscription provider",
			args:      []string{"run", "--dry-run", "-a", "pi", "--apiKey", "pi-preview-key", "-m", "openai-codex/gpt-6-luna", "-q", "inspect"},
			wantError: `API-key authentication is unsupported for provider "openai-codex"`,
		},
		{
			name:   "fresh PR with config and ordered prompt files",
			config: `{"run":{"query":"config prompt","apiKey":"secret-preview-key","pr":true,"reviewers":["alice"]}}`,
			args: []string{"run", "--dry-run", "-a", "codex", "-m", "cli-model",
				"-f", "first.md", "-f", "second.md", "--file", "first.md", "--folder", ".",
				"--cpus", "1.25", "--memory", "16MiB", "--timeout", "2m"},
			wantPrompt: "first instruction\n\nsecond instruction\n",
			wantDetails: []string{"cli-model", "provider API key", "1.25 cores", "16777216 bytes", "2m0s",
				"File attachment", "first.md", "Folder attachment", "Request on new PR: alice"},
			absentDetails: []string{"secret-preview-key"},
		},
		{
			name: "push only with exact commit message",
			args: []string{"run", "--dry-run", "-a", "claude", "-b", "task", "--push", "-q", "fix it",
				"-c", "Fix the task", "--apiKey", "secret-cli-key"},
			wantPrompt:    "fix it\n",
			wantDetails:   []string{"provider API key", "Push to origin/task", `Commit message    "Fix the task"`},
			absentDetails: []string{"secret-cli-key", "Pull request"},
		},
		{
			name:   "resumed PR reads configured query without a worktree",
			config: `{"run":{"query":"start"},"resume":{"query":"continue"}}`,
			args: []string{"resume", "--dry-run", "-a", "codex", "-b", "task", "--push", "--pr",
				"--reviewers", "alice"},
			wantPrompt:    "continue\n",
			wantDetails:   []string{"Push to origin/task", "Requires an open PR", "prepare a session summary and checklist", "appends the session text"},
			absentDetails: []string{"alice", "Create or reuse"},
		},
		{
			name:        "resume reads ordered prompt files from config",
			config:      `{"resume":{"branch":"task","agent":"codex","filePrompt":["second.md","first.md"]}}`,
			args:        []string{"resume", "--dry-run"},
			wantPrompt:  "second instruction\n\n\nfirst instruction\n",
			wantDetails: []string{"task", "Leave changes uncommitted"},
		},
		{
			name:      "ensure requires PR",
			args:      []string{"resume", "--dry-run", "-a", "codex", "-b", "retry", "-q", "continue", "--pr-ensure"},
			wantError: "--pr-ensure requires --pr",
		},
		{
			name:        "ensure accepts configured PR",
			config:      `{"resume":{"pr":true}}`,
			args:        []string{"resume", "--dry-run", "-a", "codex", "-b", "retry", "-q", "continue", "--pr-ensure"},
			wantPrompt:  "continue\n",
			wantDetails: []string{"After agent success", "recorded base", "reviewable changes"},
		},
		{
			name:      "explicit PR false wins",
			config:    `{"resume":{"pr":true}}`,
			args:      []string{"resume", "--dry-run", "-a", "codex", "-b", "retry", "-q", "continue", "--pr-ensure", "--pr=false"},
			wantError: "--pr-ensure requires --pr",
		},
		{
			name:      "ensure is unavailable on run",
			args:      []string{"run", "--dry-run", "--pr-ensure"},
			wantError: "unknown flag: --pr-ensure",
		},
		{
			name:      "ensure is unavailable on resume TUI",
			args:      []string{"resume-tui", "--pr-ensure"},
			wantError: "unknown flag: --pr-ensure",
		},
		{
			name:      "resume requires branch",
			args:      []string{"resume", "--dry-run", "-a", "codex", "-q", "continue"},
			wantError: "-b <branch-name> is required",
		},
		{
			name:      "dry-run is CLI only",
			config:    `{"run":{"dry-run":true}}`,
			args:      []string{"run", "--dry-run", "-a", "codex", "-q", "inspect"},
			wantError: "unknown field run.dry-run",
		},
		{
			name:      "missing prompt file",
			args:      []string{"run", "--dry-run", "-a", "codex", "-f", "missing.md"},
			wantError: "missing.md",
		},
		{
			name:      "missing attachment",
			args:      []string{"run", "--dry-run", "-a", "codex", "-q", "inspect", "--file", "missing.txt"},
			wantError: "must be an existing regular file",
		},
		{
			name:      "false takes the ordinary run path",
			args:      []string{"run", "--dry-run=false", "-a", "codex", "-q", "inspect"},
			wantError: "git",
		},
		{
			name:      "TUI rejects flag",
			args:      []string{"run-tui", "--dry-run"},
			wantError: "unknown flag: --dry-run",
		},
		{
			name:      "resume TUI rejects flag",
			args:      []string{"resume-tui", "--dry-run"},
			wantError: "unknown flag: --dry-run",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			t.Setenv("PATH", t.TempDir())
			t.Setenv("HOME", dir)
			t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "uncreated-config"))
			t.Setenv("DOCKER_HOST", "unix:///nonexistent-agent-sandbox-preview.sock")
			require.NoError(t, os.WriteFile("first.md", []byte("first instruction"), 0o600))
			require.NoError(t, os.WriteFile("second.md", []byte("second instruction\n"), 0o600))
			if tt.config != "" {
				require.NoError(t, os.WriteFile(localConfigFile, []byte(tt.config), 0o600))
			}

			var out, stderr bytes.Buffer
			root, state := newRootCmd()
			root.SetArgs(tt.args)
			root.SetOut(&out)
			root.SetErr(&stderr)
			err := root.Execute()
			if tt.wantError != "" {
				require.ErrorContains(t, err, tt.wantError)
				require.Empty(t, out.String())
				return
			}

			require.NoError(t, err)
			require.Zero(t, state.status)
			require.Empty(t, stderr.String())
			require.NoDirExists(t, filepath.Join(dir, "uncreated-config"))
			details, prompt, found := strings.Cut(out.String(), "\nUser prompt\n─────────────────\n")
			require.True(t, found, "missing user prompt section")
			require.Equal(t, tt.wantPrompt, prompt)
			require.True(t, strings.HasPrefix(details, "Dry run\n\nAgent settings\n"))
			require.Contains(t, details, "\nPlanned publication\n")
			for _, want := range tt.wantDetails {
				require.Contains(t, details, want)
			}
			for _, absent := range tt.absentDetails {
				require.NotContains(t, details, absent)
			}
			require.LessOrEqual(t, strings.Count(details, "Push to origin/"), 1)
		})
	}
}

func TestDryRunOutputError(t *testing.T) {
	t.Chdir(t.TempDir())
	root, _ := newRootCmd()
	root.SetArgs([]string{"run", "--dry-run", "-a", "codex", "-q", "inspect"})
	root.SetOut(closedPreviewWriter{})
	require.ErrorIs(t, root.Execute(), io.ErrClosedPipe)
}

type closedPreviewWriter struct{}

func (closedPreviewWriter) Write([]byte) (int, error) {
	return 0, io.ErrClosedPipe
}
