package sandbox

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/ernesto27/ai-tools/agent-sandbox/internal/clierror"
	"github.com/ernesto27/ai-tools/agent-sandbox/internal/git"
	"github.com/ernesto27/ai-tools/agent-sandbox/internal/github"
)

// preparePullRequest runs before image work or worktree creation. The recorded
// base is deliberately required on resume: a current or default branch would
// silently change the target of a previously started sandbox.
func preparePullRequest(ctx context.Context, opts Options, repo *git.Repo, base string) (*github.Client, error) {
	if !opts.PR {
		return nil, nil
	}
	if base == "" {
		return nil, fmt.Errorf("--pr requires a named, recorded base branch; detached starts and legacy worktree records without base_branch cannot publish a PR")
	}
	if opts.Branch == base {
		return nil, fmt.Errorf("pull request head and base must differ: %s", base)
	}
	if err := git.CheckBranchName(opts.Branch); err != nil {
		return nil, StatusError{Status: ExitUsage, err: clierror.At(clierror.Usage, "The PR branch name is invalid.", err,
			"Choose a valid Git branch name with --branch.")}
	}
	if err := git.CheckBranchName(base); err != nil {
		return nil, fmt.Errorf("invalid recorded PR base: %w", err)
	}
	fetch, push, err := repo.OriginURLs(ctx)
	if err != nil {
		return nil, clierror.At(clierror.Git, "Could not read the PR remote.", fmt.Errorf("checking PR origin: %w", err))
	}
	client, err := github.New(repo.Dir, fetch)
	if err != nil {
		return nil, err
	}
	if !client.MatchesRemote(push) {
		return nil, clierror.At(clierror.GitHub, "The origin fetch and push URLs point to different repositories.",
			fmt.Errorf("--pr requires origin fetch and push URLs to identify the same GitHub repository"),
			"Inspect both origin URLs with git remote -v.")
	}
	if err := client.Validate(ctx); err != nil {
		return nil, err
	}
	if _, err := repo.RemoteBranch(ctx, base); err != nil {
		return nil, err
	}
	return client, nil
}

// publishResult only publishes a completed agent session. Both publishing
// modes require the agent to commit first; PR mode additionally creates a PR.
func publishResult(ctx context.Context, opts Options, record worktreeRecord, repo *git.Repo, githubClient *github.Client, status int, out io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if status != 0 && (opts.PR || opts.Push) {
		fmt.Fprintf(out, "Agent exited with status %d. Skipping publication; changes left in %s\n", status, record.Path)
		if opts.plainDiagnostics {
			fmt.Fprintln(out, "Review the agent output and worktree before retrying.")
		}
		return nil
	}
	if !opts.PR {
		return publish(ctx, opts, record.Path, repo, out)
	}
	if opts.PREnsure {
		pr, err := githubClient.FindOpen(ctx, opts.Branch, record.BaseBranch)
		if err != nil {
			return clierror.At(clierror.GitHub, "Could not look up the pull request after the resumed session.",
				fmt.Errorf("finding open PR for %s into %s: %w", opts.Branch, record.BaseBranch, err))
		}
		if pr == nil {
			return publishPullRequest(ctx, opts, record, repo, githubClient, out)
		}
		opts.prURL = pr.URL
	}
	if opts.prResume {
		return publishResumedPR(ctx, opts, record, repo, githubClient, out)
	}
	return publishPullRequest(ctx, opts, record, repo, githubClient, out)
}

func publishPullRequest(ctx context.Context, opts Options, record worktreeRecord, repo *git.Repo, githubClient *github.Client, out io.Writer) error {
	worktree := repo.At(record.Path)
	branch, err := worktree.CurrentBranch(ctx)
	if err != nil {
		return fmt.Errorf("checking PR head before publishing; branch has not been pushed: %w", err)
	}
	if branch != opts.Branch {
		return fmt.Errorf("PR worktree must remain on branch %s, found %q; branch has not been pushed", opts.Branch, branch)
	}
	content, err := consumePRContent(ctx, worktree)
	if err != nil {
		return clierror.At(clierror.GitHub, "Could not read the agent's PR summary.",
			fmt.Errorf("reading agent PR text; branch has not been pushed: %w", err))
	}
	if err := requireCommittedWorktree(worktree); err != nil {
		return err
	}
	// Execution fetched this snapshot before the agent started so its summary
	// and the host comparison use the same base even if origin advances.
	base := opts.prBase
	if base == "" {
		return fmt.Errorf("missing PR base snapshot; branch has not been pushed")
	}
	_, changed, err := worktree.ReviewComparison(ctx, base)
	if err != nil {
		return fmt.Errorf("comparing PR changes; branch has not been pushed: %w", err)
	}
	if !changed {
		fmt.Fprintf(out, "No changes to review against %s. Skipping pull request creation.\n", record.BaseBranch)
		return nil
	}
	if opts.PREnsure {
		if content.HasChanges == nil {
			return fmt.Errorf("resume PR artifact must include a boolean has_changes decision")
		}
		content.Body = strings.TrimSpace(content.BranchBody)
		if content.Body == "" {
			return fmt.Errorf("resume PR artifact must include a full branch description in branch_body; branch has not been pushed")
		}
	}
	if err := worktree.PushHead(ctx); err != nil {
		return clierror.At(clierror.Git, "Could not complete the PR branch push.",
			fmt.Errorf("pushing PR branch; push did not complete successfully: %w", err))
	}
	if !opts.PREnsure {
		pr, err := githubClient.FindOpen(ctx, opts.Branch, record.BaseBranch)
		if err != nil {
			return clierror.At(clierror.GitHub, "The branch was pushed, but GitHub PR lookup failed.",
				fmt.Errorf("looking up PR after successful push: %w", err), checkOpenPRHint)
		}
		if pr != nil {
			printExistingPR(out, pr)
			return nil
		}
	}

	attachments, err := verificationFiles(
		filepath.Join(record.Path, verificationDir),
	)
	if err != nil {
		return clierror.At(clierror.GitHub, "The branch was pushed, but verification files could not be collected.",
			fmt.Errorf("collecting verification files: %w", err))
	}

	prURL, createErr := githubClient.Create(ctx, opts.Branch, record.BaseBranch, content.Title, content.Body, opts.Reviewers, attachments...)
	if createErr == nil {
		fmt.Fprintf(out, "Pull request ready for review: %s\n", prURL)
		if err := clearVerificationFiles(record.Path); err != nil {
			fmt.Fprintf(out, "Warning: PR created, but verification cleanup failed: %v\n", err)
			if opts.plainDiagnostics {
				fmt.Fprintf(out, "Check the verification files and permissions under %s.\n", filepath.Join(record.Path, verificationDir))
			}
		}
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// A concurrent publisher or a lost HTTP response may have created the PR.
	// Rechecking the exact repository/head/base avoids reporting a false failure.
	pr, lookupErr := githubClient.FindOpen(ctx, opts.Branch, record.BaseBranch)
	if lookupErr != nil {
		return clierror.At(clierror.GitHub, "The branch was pushed, but GitHub PR creation could not be confirmed.",
			fmt.Errorf("creating PR after successful push: %w; recovery lookup failed: %v", createErr, lookupErr), checkOpenPRHint)
	}
	if pr != nil {
		if len(opts.Reviewers) > 0 {
			missing, err := githubClient.MissingReviewers(ctx, pr.URL, opts.Reviewers)
			if err != nil {
				return clierror.At(clierror.GitHub, "The pull request exists, but its review requests could not be verified.",
					fmt.Errorf("creating PR after successful push: %w; checking reviewers on %s: %w", createErr, pr.URL, err),
					"Open the pull request and check the requested reviewers.")
			}
			if len(missing) > 0 {
				return clierror.At(clierror.GitHub, "The pull request exists, but some review requests are missing.",
					fmt.Errorf("creating PR after successful push: %w; PR %s exists but review requests are missing for: %s", createErr, pr.URL, strings.Join(missing, ", ")),
					"Open the pull request and request reviews from the missing reviewers.")
			}
		}
		printExistingPR(out, pr)
		return nil
	}
	return clierror.At(clierror.GitHub, "The branch was pushed, but GitHub PR creation failed.",
		fmt.Errorf("creating PR after successful push: %w", createErr), checkOpenPRHint)
}

const checkOpenPRHint = "Check the repository's open pull requests for the pushed branch before trying to create one."

// requireCommittedWorktree prevents publication of a partial agent result.
// A clean branch may already hold commits from an earlier session, so it does
// not require this particular invocation to have created another commit.
func requireCommittedWorktree(worktree *git.Repo) error {
	clean, err := worktree.IsClean()
	if err != nil {
		return fmt.Errorf("checking PR worktree after agent commit: %w", err)
	}
	if !clean {
		return clierror.At(clierror.Worktree, "The agent left uncommitted changes.",
			fmt.Errorf("agent left uncommitted changes in %s; branch has not been pushed", worktree.Dir),
			"Review the changes in the worktree before attempting publication again.")
	}
	return nil
}

func printExistingPR(out io.Writer, pr *github.PullRequest) {
	state := ""
	if pr.IsDraft {
		state = " (draft)"
	}
	fmt.Fprintf(out, "Existing pull request%s: %s\n", state, strings.TrimSpace(pr.URL))
}

func verificationFiles(folder string) ([]string, error) {
	root, err := filepath.Abs(folder)
	if err != nil {
		return nil, err
	}

	var files []string
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			// Verification is optional, so a missing evidence folder must not block publication.
			if path == root && errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		// Keep the hidden evidence root, but exclude dotfiles and hidden subdirectories.
		if path != root && strings.HasPrefix(entry.Name(), ".") {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type().IsRegular() {
			files = append(files, path)
		}
		return nil
	})
	return files, err
}
