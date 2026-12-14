package main

import (
	"encoding/json"
	"errors"
	"io"

	"github.com/spf13/cobra"

	"github.com/ernesto27/ai-tools/agent-sandbox/internal/sandbox"
)

// newResumeCmd runs another agent session in a sandbox worktree named by its
// branch. The run command keeps creating worktrees, so reuse remains an
// explicit operation and cannot happen by accident on a normal run.
func newResumeCmd(state *commandState) *cobra.Command {
	var flags runFlags

	cmd := &cobra.Command{
		Use:   commandResume + " -b <branch-name> -a <agent> [flags] (-q <query> | -f <prompt-file>...)",
		Short: "Resume a sandbox worktree with plain terminal output",
		Long: "Run a coding agent with plain output in a worktree recorded for this repository.\n" +
			"The branch name is shown by worktree-list; its committed and uncommitted\n" +
			"work stays in place for the new session.",
		Example: "  agent-sandbox resume -b fix-login -a codex -q \"add a regression test\"\n" +
			"  agent-sandbox resume -b fix-login -a claude --push -f next-task.md",
		Args: configRunArgs(commandResume, &flags),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if flags.Branch == "" {
				return sandbox.NewUsageError(errors.New("-b <branch-name> is required"))
			}
			if flags.dryRun {
				return writeDryRun(cmd.OutOrStdout(), flags.Options, true)
			}
			opts, err := sandbox.NewOptions(flags.Options)
			if err != nil {
				return err
			}

			state.status, err = sandbox.Resume(cmd.Context(), opts, sandbox.Runtime{
				Output: cmd.OutOrStdout(), FormatStdout: agentOutputFormatter(opts.Agent.Name()),
			})
			return err
		},
	}

	cmd.Flags().StringVarP(&flags.Branch, flagBranch, "b", "", "recorded worktree branch name to resume")
	flags.bind(cmd)
	flags.bindDryRun(cmd)
	cmd.Flags().BoolVar(&flags.PREnsure, "pr-ensure", false,
		"after success, update an open pull request or create one if the branch has reviewable changes (requires --pr)")

	completeFlag(cmd, flagBranch, func(string) ([]string, error) {
		return sandbox.WorktreeBranches(".")
	})
	return cmd
}

// newWorktreeListCmd lists registered worktrees for the selected repository.
func newWorktreeListCmd() *cobra.Command {
	var repoDir string
	var jsonOutput bool
	var projectOnly bool
	cmd := &cobra.Command{
		Use:   commandWorktreeList + " [--repo <directory>] [--project] [--json]",
		Short: "List the worktrees the sandbox added to a repository",
		Long: "List sandbox worktrees for the repository containing the current directory\n" +
			"or --repo. Text output shows branch and path, including stale records.\n" +
			"Both formats use reverse registration order, newest registered first.\n" +
			"With --project, list worktrees started from the selected directory.\n" +
			"Both modes require a recorded project.\n" +
			"With --json, return registered records as objects containing branch and path.\n" +
			"No matches returns []. Worktree directories are not checked when listing.",
		Args: usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !jsonOutput {
				return sandbox.WorktreeList(repoDir, projectOnly, cmd.OutOrStdout())
			}
			entries, err := sandbox.WorktreeEntries(repoDir, projectOnly)
			if err != nil {
				return err
			}
			return writeWorktreeEntriesJSON(cmd.OutOrStdout(), entries)
		},
	}
	cmd.Flags().StringVar(&repoDir, "repo", ".", "directory inside the repository to list (defaults to current directory)")
	cmd.Flags().BoolVar(&projectOnly, "project", false, "only list worktrees owned by the selected directory")
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "output registered branch and path objects as a JSON array")
	return cmd
}

func writeWorktreeEntriesJSON(out io.Writer, entries []sandbox.WorktreeEntry) error {
	type entryRecord struct {
		Branch string `json:"branch"`
		Path   string `json:"path"`
	}
	records := make([]entryRecord, 0, len(entries))
	for _, entry := range entries {
		records = append(records, entryRecord{Branch: entry.Branch, Path: entry.Path})
	}
	return json.NewEncoder(out).Encode(records)
}

// newWorktreeDeleteCmd is the verb that cleans one of them up, freeing the
// branch name for another run.
func newWorktreeDeleteCmd() *cobra.Command {
	var (
		branch string
		force  bool
	)

	cmd := &cobra.Command{
		Use:   commandWorktreeDelete + " -b <branch-name>",
		Short: "Remove a sandbox worktree and delete the branch with it",
		Args:  usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if branch == "" {
				return sandbox.NewUsageError(errors.New("-b <branch-name> is required"))
			}
			return sandbox.WorktreeDelete(branch, force, cmd.OutOrStdout())
		},
	}

	cmd.Flags().StringVarP(&branch, flagBranch, "b", "", "branch whose worktree to delete")
	cmd.Flags().BoolVar(&force, "force", false, "delete even if the worktree has uncommitted changes")

	completeFlag(cmd, flagBranch, func(string) ([]string, error) {
		return sandbox.WorktreeBranches(".")
	})

	return cmd
}

// newWorktreeDeleteAllCmd is the verb that cleans all of them up at once. It
// always deletes, uncommitted changes and all, so it asks first.
func newWorktreeDeleteAllCmd() *cobra.Command {
	var assumeYes bool

	cmd := &cobra.Command{
		Use:   commandWorktreeDeleteAll,
		Short: "Remove every sandbox worktree and delete their branches, uncommitted changes and all",
		Args:  usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			return sandbox.WorktreeDeleteAll(assumeYes, cmd.InOrStdin(), cmd.OutOrStdout())
		},
	}

	cmd.Flags().BoolVarP(&assumeYes, "yes", "y", false, "skip the confirmation prompt")

	return cmd
}

func newWorktreeEditorOpenCmd() *cobra.Command {
	var branch string

	cmd := &cobra.Command{
		Use:   commandWorktreeEditor,
		Short: "Open vscode editor for specific worktree -b <branch-name>",
		Args:  usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if branch == "" {
				return sandbox.NewUsageError(errors.New("-b <branch-name> is required"))
			}
			return sandbox.OpenWorktree(branch)
		},
	}

	cmd.Flags().StringVarP(&branch, flagBranch, "b", "", "branch whose worktree to open")

	return cmd
}
