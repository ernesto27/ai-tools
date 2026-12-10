package sandbox

import (
	"fmt"
	"io"
	"path/filepath"
	"slices"

	"github.com/ernesto27/ai-tools/agent-sandbox/internal/git"
)

// WorktreeList prints branch and path in reverse registration order, newest first.
// Stale records remain visible so users can find and clean them up with the
// worktree management commands.
func WorktreeList(dir string, projectOnly bool, out io.Writer) error {
	worktrees, err := listWorktrees(dir, projectOnly)
	if err != nil {
		return err
	}

	slices.Reverse(worktrees)
	printWorktrees(out, worktrees)
	return nil
}

// WorktreeEntry identifies a registered branch and its recorded worktree path.
type WorktreeEntry struct {
	Branch string
	Path   string
}

// WorktreeEntries returns registered branches and paths, newest registered first.
// Paths are returned as recorded so stale worktrees remain visible for cleanup.
func WorktreeEntries(dir string, projectOnly bool) ([]WorktreeEntry, error) {
	worktrees, err := listWorktrees(dir, projectOnly)
	if err != nil {
		return nil, err
	}

	entries := make([]WorktreeEntry, 0, len(worktrees))
	for _, worktree := range worktrees {
		entries = append(entries, WorktreeEntry{Branch: worktree.Branch, Path: worktree.Path})
	}
	slices.Reverse(entries)
	return entries, nil
}

// WorktreeBranches returns registered branch names for the repository containing dir.
// Branches are in reverse registration order, newest first.
func WorktreeBranches(dir string) ([]string, error) {
	found, err := sandboxWorktrees(dir)
	if err != nil {
		return nil, err
	}

	var branches []string
	slices.Reverse(found.worktrees)
	for _, worktree := range found.worktrees {
		branches = append(branches, worktree.Branch)
	}
	return branches, nil
}

func listWorktrees(dir string, projectOnly bool) ([]worktreeRecord, error) {
	found, err := sandboxWorktrees(dir)
	if err != nil {
		return nil, err
	}
	var project string
	if projectOnly {
		absoluteDir, err := filepath.Abs(dir)
		if err != nil {
			return nil, err
		}
		project = resolvePath(absoluteDir)
	}

	return slices.DeleteFunc(found.worktrees, func(record worktreeRecord) bool {
		return record.Project == "" || (projectOnly && record.Project != project)
	}), nil
}

// repoWorktrees is a repository and the worktrees the sandbox created in it,
// kept together because deleting one needs the repository it belongs to.
type repoWorktrees struct {
	repo      *git.Repo
	worktrees []worktreeRecord
}

// sandboxWorktrees finds registered worktrees for the repository containing dir.
// Only the ones the sandbox created are there to find: a worktree the user made
// by hand was never written down, so no verb here can reach it.
func sandboxWorktrees(dir string) (repoWorktrees, error) {
	absoluteDir, err := filepath.Abs(dir)
	if err != nil {
		return repoWorktrees{}, err
	}

	repo, err := git.Open(absoluteDir)
	if err != nil {
		return repoWorktrees{}, err
	}

	records, err := recordedWorktrees(repo.Dir)
	if err != nil {
		return repoWorktrees{}, err
	}
	return repoWorktrees{repo: repo, worktrees: records}, nil
}

// printWorktrees writes the branch and path of each worktree in aligned
// columns. worktree-delete-all shows the same table before it asks.
func printWorktrees(out io.Writer, worktrees []worktreeRecord) {
	width := 0
	for _, worktree := range worktrees {
		if length := len(worktree.Branch); length > width {
			width = length
		}
	}
	for _, worktree := range worktrees {
		fmt.Fprintf(out, "%-*s  %s\n", width, worktree.Branch, worktree.Path)
	}
}
