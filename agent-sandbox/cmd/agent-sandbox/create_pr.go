package main

import (
	"errors"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ernesto27/ai-tools/agent-sandbox/internal/sandbox"
)

func newCreatePRCmd() *cobra.Command {
	var dir, branch string
	cmd := &cobra.Command{
		Use:     commandCreatePR + " --repo <directory> -b <branch>",
		Short:   "Open a GitHub pull request from existing sandbox commits",
		Example: "  agent-sandbox create-pr --repo /path/to/project -b fix-login",
		Args:    usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if strings.TrimSpace(dir) == "" {
				return sandbox.NewUsageError(errors.New("--repo <directory> is required"))
			}
			if strings.TrimSpace(branch) == "" {
				return sandbox.NewUsageError(errors.New("-b <branch> is required"))
			}
			return sandbox.CreatePR(cmd.Context(), dir, branch, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	cmd.Flags().StringVar(&dir, "repo", "", "directory inside the repository (required)")
	cmd.Flags().StringVarP(&branch, flagBranch, "b", "", "registered worktree branch (required)")
	completeFlag(cmd, flagBranch, func(string) ([]string, error) {
		if dir == "" {
			return nil, nil
		}
		return sandbox.WorktreeBranches(dir)
	})
	return cmd
}
