package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ernesto27/ai-tools/agent-sandbox/internal/sandbox"
)

func TestRunArgsAcceptsFilePromptWithoutPositionalPrompt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prompt.md")
	want := "# Fix login.\n"
	require.NoError(t, os.WriteFile(path, []byte(want), 0o644))

	cmd := newRunCmd(&commandState{})
	require.NoError(t, cmd.Flags().Set("filePrompt", path))

	assert.NoError(t, runArgs(cmd, nil))
}

func TestImageFlagIsRepeatableWithQuery(t *testing.T) {
	cmd := newRunCmd(&commandState{})
	require.NoError(t, cmd.Flags().Parse([]string{"--image", "first.png", "--image", "second.png", "-q", "describe them"}))

	images, err := cmd.Flags().GetStringArray("image")
	require.NoError(t, err)
	require.Equal(t, []string{"first.png", "second.png"}, images)
	require.Empty(t, cmd.Flags().Args())
	{
		query, err := cmd.Flags().GetString("query")
		require.NoError(t, err)
		require.Equal(t, "describe them", query)
	}
}

func TestRunArgsRejectsBothFlagPromptSources(t *testing.T) {
	cmd := newRunCmd(&commandState{})
	require.NoError(t, cmd.Flags().Set("filePrompt", "prompt.md"))
	require.NoError(t, cmd.Flags().Set("query", "different task"))

	err := runArgs(cmd, nil)
	assertUsageError(t, err)
}

func TestRunArgsRejectsMissingPromptSource(t *testing.T) {
	cmd := newRunCmd(&commandState{})
	assertUsageError(t, runArgs(cmd, nil))
}

func TestResumeRequiresBranch(t *testing.T) {
	cmd, _ := newRootCmd()
	cmd.SetArgs([]string{"resume", "-a", "codex", "-q", "continue"})

	assertUsageError(t, cmd.Execute())
}

func TestNoVerificationExecutionCommands(t *testing.T) {
	t.Chdir(t.TempDir())
	stop := errors.New("stop before sandbox execution")
	for _, name := range []string{"run", "resume", "run-tui", "resume-tui"} {
		for _, tc := range []struct {
			name, flag string
			want       bool
		}{
			{name: "default"},
			{name: "bare flag", flag: "--no-verification", want: true},
			{name: "explicit false", flag: "--no-verification=false"},
		} {
			t.Run(name+"/"+tc.name, func(t *testing.T) {
				root, _ := newRootCmd()
				cmd, _, err := root.Find([]string{name})
				require.NoError(t, err)
				require.Equal(t, name, cmd.Name())
				cmd.RunE = func(cmd *cobra.Command, _ []string) error {
					got, err := cmd.Flags().GetBool("no-verification")
					require.NoError(t, err)
					require.Equal(t, tc.want, got)
					return stop
				}
				args := []string{name, "-b", "feature", "-a", "codex", "-q", "inspect"}
				if tc.flag != "" {
					args = append(args, tc.flag)
				}
				root.SetArgs(args)
				require.ErrorIs(t, root.Execute(), stop)
			})
		}
	}
}

func assertUsageError(t *testing.T, err error) {
	t.Helper()
	var usageErr sandbox.UsageError
	require.ErrorAs(t, err, &usageErr)
}

func TestCreatePRRequiresRepositoryAndBranch(t *testing.T) {
	for _, args := range [][]string{
		{"create-pr", "-b", "feature"},
		{"create-pr", "--repo", "."},
		{"create-pr", "--repo", "", "-b", "feature"},
		{"create-pr", "--repo", ".", "-b", ""},
		{"create-pr", "--repo", ".", "-b", "feature", "extra"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			cmd, _ := newRootCmd()
			cmd.SetArgs(args)
			assertUsageError(t, cmd.Execute())
		})
	}
}
