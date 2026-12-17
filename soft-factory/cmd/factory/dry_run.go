package main

import (
	"io"

	"soft-factory/internal/config"
	"soft-factory/internal/sandbox"
)

func previewWorkflow(out io.Writer, opts workflowOptions) error {
	path := opts.ConfigPath
	if path == "" {
		path = factoryConfigFile
	}
	cfg, err := config.Load(path)
	if err != nil {
		return err
	}
	branch, branchSet := workflowBranch(cfg, opts)
	if len(opts.Images) > 0 {
		cfg = withImplementationImages(cfg, false, opts.Images, false)
	}
	return sandbox.WriteWorkflowPreview(out, cfg, sandbox.PreviewOptions{
		ConfigPath: path, Branch: branch, BranchSet: branchSet, TaskFile: opts.TaskFile,
		RemoteTask:     opts.JiraURL != "" || opts.TrelloURL != "" || opts.GitHubIssueURL != "",
		NoVerification: opts.NoVerification,
	})
}
