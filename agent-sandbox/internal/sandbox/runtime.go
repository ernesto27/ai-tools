package sandbox

import (
	"context"
	"fmt"
	"io"
	"os"

	agentsandbox "github.com/ernesto27/ai-tools/agent-sandbox"
	"github.com/ernesto27/ai-tools/agent-sandbox/internal/clierror"
	"github.com/ernesto27/ai-tools/agent-sandbox/internal/docker"
	"github.com/ernesto27/ai-tools/agent-sandbox/internal/git"
	"github.com/ernesto27/ai-tools/agent-sandbox/internal/github"
)

// Event reports known execution facts without exposing credentials or process
// environments. A nil observer leaves ordinary terminal execution unchanged.
type Event struct {
	Phase, Repository, BaseBranch, Worktree, Image, Version string
}

// Runtime supplies presentation choices, not a second execution workflow.
// ViewOwnsTerminal routes all output through the view and leaves keyboard and
// raw-mode ownership there; otherwise Docker retains its direct host streams.
type Runtime struct {
	Output           io.Writer
	Sizes            <-chan docker.TerminalSize
	Observe          func(Event)
	ViewOwnsTerminal bool
	// FormatStdout receives the actual worktree branch. Its optional status
	// function is called after stdout drains if the container exits zero.
	FormatStdout func(io.Writer, string) (io.WriteCloser, func() int)
}

func (r Runtime) withDefaults() Runtime {
	if r.Output == nil {
		r.Output = os.Stdout
	}
	return r
}

func (r Runtime) emit(event Event) {
	if r.Observe != nil {
		r.Observe(event)
	}
}

func (r Runtime) route(repo *git.Repo) {
	if r.ViewOwnsTerminal {
		repo.Stdout, repo.Stderr = r.Output, r.Output
	}
}

func (r Runtime) prepareImage(ctx context.Context, opts Options) (*docker.Client, error) {
	var options []docker.Option
	if r.ViewOwnsTerminal {
		options = append(options, docker.WithStreams(r.Output, r.Sizes))
	}
	image := sandboxImageName(opts)
	client, err := docker.New(image, agentsandbox.Dockerfile, options...)
	if err != nil {
		return nil, err
	}
	r.emit(Event{Phase: "Preparing image", Image: image})
	if err := ensureImage(ctx, client, opts, image, r); err != nil {
		client.Close()
		return nil, err
	}
	if err := ensureCommitGit(ctx, client, opts); err != nil {
		client.Close()
		return nil, err
	}
	return client, nil
}

// Creation and resume share execution only after resolving their worktree.
// Keeping that boundary preserves registration and locking while sharing the
// container, publication, exit-status, and event behavior across all commands.
func (r Runtime) execute(ctx context.Context, opts Options, record worktreeRecord, repo *git.Repo, client *docker.Client, githubClient *github.Client) (int, error) {
	opts.plainDiagnostics = !r.ViewOwnsTerminal
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if opts.PR {
		worktree := repo.At(record.Path)
		if err := checkPRContentPath(ctx, worktree); err != nil {
			return 0, err
		}
		if !opts.prResume || opts.PREnsure {
			base, err := worktree.FetchBase(ctx, record.BaseBranch)
			if err != nil {
				return 0, fmt.Errorf("fetching PR base before agent execution: %w", err)
			}
			opts.prBase = base
		}
	}
	runOpts, err := containerOptions(opts, record.Path)
	if err != nil {
		return 0, err
	}
	var finalStatus func() int
	if r.FormatStdout != nil {
		runOpts.FormatStdout = func(out io.Writer) io.WriteCloser {
			var writer io.WriteCloser
			writer, finalStatus = r.FormatStdout(out, record.Branch)
			return writer
		}
	}
	r.emit(Event{Phase: "Running agent"})
	status, err := client.Run(ctx, runOpts)
	if IsTimeout(err) {
		r.emit(Event{Phase: "Timed out"})
		return 0, StatusError{Status: ExitTimeout, err: &clierror.Error{
			Category: clierror.General,
			Summary:  fmt.Sprintf("Agent execution timed out after %s.", opts.Timeout),
			Details:  []clierror.Detail{{Label: "Worktree", Value: record.Path}},
			Hints:    []string{fmt.Sprintf("Resume with agent-sandbox resume -b %s and your agent and prompt options.", record.Branch)},
			Cause:    err,
		}}
	}
	if err != nil {
		return 0, err
	}
	// Docker.Run drains and closes the writer before returning a normal exit.
	// Pi JSON mode can exit zero after a final model failure.
	if status == 0 && finalStatus != nil {
		status = finalStatus()
	}
	if opts.PR || opts.Push {
		r.emit(Event{Phase: "Publishing"})
	}
	if err := publishResult(ctx, opts, record, repo, githubClient, status, r.Output); err != nil {
		return 0, err
	}
	phase := "Completed"
	if status != 0 {
		phase = "Failed"
		if opts.plainDiagnostics && !opts.PR && !opts.Push {
			fmt.Fprintf(r.Output, "Agent exited with status %d. Review the agent output and changes left in %s.\n", status, record.Path)
		}
	}
	r.emit(Event{Phase: phase})
	return status, nil
}
