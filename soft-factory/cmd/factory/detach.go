package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"soft-factory/internal/sandbox"
)

const startupPipeEnv = "SOFT_FACTORY_STARTUP_PIPE"

type startupReply struct {
	Error string `json:"error,omitempty"`
}

func detachedArgs(opts workflowOptions) []string {
	var args []string
	switch {
	case opts.Stage != "":
		args = append(args, "stage", string(opts.Stage), "--project="+opts.Project, "--branch="+opts.Branch)
	case opts.ResumePath != "":
		args = append(args, "resume", opts.ResumePath)
	case opts.Continue:
		args = append(args, "continue")
	}
	if opts.ConfigPath != "" {
		args = append(args, "--config="+opts.ConfigPath)
	}
	if opts.JiraURL != "" {
		args = append(args, "--jira="+opts.JiraURL)
	}
	if opts.TrelloURL != "" {
		args = append(args, "--trello="+opts.TrelloURL)
	}
	if opts.GitHubIssueURL != "" {
		args = append(args, "--github-issue="+opts.GitHubIssueURL)
	}
	if opts.TaskFile != "" {
		args = append(args, "--file="+opts.TaskFile)
	}
	for _, image := range opts.Images {
		args = append(args, "--image="+image)
	}
	if opts.NoVerification {
		args = append(args, sandbox.NoVerificationFlag)
	}
	return args
}

// startDetached re-executes Software Factory in a new session. When output is not
// nil, it receives the child's stdout and stderr.
func startDetached(args []string, output *os.File) (int, error) {
	executable, err := os.Executable()
	if err != nil {
		return 0, fmt.Errorf("resolve Software Factory executable: %w", err)
	}

	reader, writer, err := os.Pipe()
	if err != nil {
		return 0, fmt.Errorf("create startup pipe: %w", err)
	}
	defer reader.Close()
	defer writer.Close()

	child := exec.Command(executable, args...)
	child.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	child.ExtraFiles = []*os.File{writer} // Inherited as descriptor 3.
	child.Env = append(child.Environ(), startupPipeEnv+"=1")
	if output != nil {
		child.Stdout, child.Stderr = output, output
	}
	if err := child.Start(); err != nil {
		return 0, fmt.Errorf("start detached workflow: %w", err)
	}
	defer child.Process.Release()
	writer.Close() // Allow EOF if the child exits before replying.

	var reply startupReply
	if err := json.NewDecoder(reader).Decode(&reply); err != nil {
		return 0, fmt.Errorf("read detached workflow startup result: %w", err)
	}
	if reply.Error != "" {
		return 0, fmt.Errorf("detached workflow startup: %s", reply.Error)
	}
	return child.Process.Pid, nil
}

func startupReporter() func(error) {
	if os.Getenv(startupPipeEnv) != "1" {
		return nil
	}
	os.Unsetenv(startupPipeEnv)

	const fd = 3
	syscall.CloseOnExec(fd) // Keep subprocesses from inheriting the pipe.
	file := os.NewFile(fd, "workflow-startup")
	return func(err error) {
		if file == nil {
			return
		}
		reply := startupReply{}
		if err != nil {
			reply.Error = err.Error()
		}
		_ = json.NewEncoder(file).Encode(reply)
		file.Close()
		file = nil
	}
}
