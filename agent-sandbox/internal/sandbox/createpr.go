package sandbox

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/ernesto27/ai-tools/agent-sandbox/internal/clierror"
	"github.com/ernesto27/ai-tools/agent-sandbox/internal/git"
)

// CreatePR publishes existing commits from a registered worktree.
func CreatePR(ctx context.Context, dir, branch string, out, warnings io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	found, record, err := registeredWorktree(dir, branch)
	if err != nil {
		return err
	}
	lock, err := lockWorktree(record)
	if err != nil {
		return err
	}
	defer lock.Close()

	repo := found.repo
	repo.Stdout, repo.Stderr = out, warnings
	worktree := repo.At(record.Path)
	_, repoGitDir, err := repo.WorktreeGitDirs()
	if err != nil {
		return err
	}
	_, worktreeGitDir, err := worktree.WorktreeGitDirs()
	if err != nil {
		return err
	}
	if resolvePath(repoGitDir) != resolvePath(worktreeGitDir) {
		return fmt.Errorf("registered worktree %s belongs to a different Git repository", record.Path)
	}
	current, err := worktree.CurrentBranch(ctx)
	if err != nil {
		return err
	}
	if current != branch {
		return fmt.Errorf("registered worktree must be on branch %s, found %q", branch, current)
	}

	client, err := preparePullRequest(ctx, Options{PR: true, Branch: branch}, repo, record.BaseBranch)
	if err != nil {
		return err
	}
	// Use the same checkout for preflight and Git transport so a worktree's
	// local Git configuration cannot change the validated remote.
	base, err := repo.FetchBase(ctx, record.BaseBranch)
	if err != nil {
		return fmt.Errorf("fetching the recorded PR base: %w", err)
	}
	head, changed, err := repo.ReviewableCommit(ctx, base, branch)
	if err != nil {
		return fmt.Errorf("comparing committed PR changes: %w", err)
	}
	if !changed {
		fmt.Fprintf(out, "No changes to review against %s. Skipping pull request creation.\n", record.BaseBranch)
		return nil
	}
	if err := repo.PushCommitIfNeeded(ctx, head, branch); err != nil {
		return clierror.At(clierror.Git, "Could not publish the PR branch.", err)
	}

	pr, err := client.FindOpen(ctx, branch, record.BaseBranch)
	if err != nil {
		return clierror.At(clierror.GitHub, "The branch is on origin, but GitHub PR lookup failed.", err, checkOpenPRHint)
	}
	if pr != nil {
		printExistingPR(out, pr)
		return nil
	}

	content, err := readStandalonePRContent(ctx, worktree)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		fmt.Fprintf(warnings, "Warning: could not use %s. Using the branch name and an empty description: %v\n",
			prContentFile, err)
	}
	if err != nil {
		content = prContent{Title: branch}
	}
	attachments, err := verificationFiles(filepath.Join(record.Path, verificationDir))
	if err != nil {
		return clierror.At(clierror.GitHub, "The branch is on origin, but verification files could not be collected.", err)
	}
	url, createErr := client.Create(ctx, branch, record.BaseBranch, content.Title, content.Body, nil, attachments...)
	if createErr == nil {
		fmt.Fprintf(out, "Pull request ready for review: %s\n", url)
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	// GitHub may have created a PR even when the create command failed.
	pr, lookupErr := client.FindOpen(ctx, branch, record.BaseBranch)
	if err := ctx.Err(); err != nil {
		return err
	}
	if lookupErr == nil && pr != nil {
		fmt.Fprintf(warnings, "Warning: GitHub reported a PR creation error: %v\n", createErr)
		printExistingPR(out, pr)
		return nil
	}
	if lookupErr != nil {
		createErr = fmt.Errorf("creating PR: %w; recovery lookup failed: %v", createErr, lookupErr)
	}
	return clierror.At(clierror.GitHub, "The branch is on origin, but PR creation failed.", createErr, checkOpenPRHint)
}

func readStandalonePRContent(ctx context.Context, worktree *git.Repo) (prContent, error) {
	if _, err := os.Lstat(filepath.Join(worktree.Dir, prContentFile)); err != nil {
		return prContent{}, err
	}
	if err := requireUntrackedPRContent(ctx, worktree); err != nil {
		return prContent{}, err
	}
	content, err := readPRContent(worktree.Dir)
	if err != nil {
		// An artifact that disappears after discovery is an unusable artifact.
		return prContent{}, fmt.Errorf("could not validate the PR artifact: %v", err)
	}
	return content, nil
}
