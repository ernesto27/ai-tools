package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ernesto27/ai-tools/agent-sandbox/internal/sandbox"
)

func (f *runFlags) bindDryRun(cmd *cobra.Command) {
	cmd.Flags().BoolVar(&f.dryRun, flagDryRun, false, "preview settings, publication, and the user prompt")
}

func writeDryRun(out io.Writer, input sandbox.Options, resume bool) error {
	opts, err := sandbox.NewPreviewOptions(input)
	if err != nil {
		return err
	}

	branch := opts.Branch
	if branch == "" {
		branch = "<generated at runtime>"
	}
	model := opts.Model
	if model == "" {
		model = "agent configuration"
	}
	baseImage := opts.BaseImage
	if baseImage == "" {
		baseImage = "sandbox default"
	}
	auth := "host configuration"
	if opts.APIKey != "" {
		auth = "provider API key"
	}
	network := "Docker default"
	if opts.HostNetwork {
		network = "host"
	}

	var preview strings.Builder
	preview.WriteString("Dry run\n\nAgent settings\n")
	fmt.Fprintf(&preview, "  %-17s %s\n", "Agent", opts.Agent.Name())
	fmt.Fprintf(&preview, "  %-17s %s\n", "Model", model)
	fmt.Fprintf(&preview, "  %-17s %s\n", "Effort", opts.Effort)
	fmt.Fprintf(&preview, "  %-17s %s\n", "Authentication", auth)
	fmt.Fprintf(&preview, "  %-17s %s\n", "Branch", branch)
	fmt.Fprintf(&preview, "  %-17s %s\n", "Base image", baseImage)
	fmt.Fprintf(&preview, "  %-17s %s\n", "Network", network)
	if opts.NanoCPUs > 0 {
		cores := fmt.Sprintf("%d.%09d", opts.NanoCPUs/1e9, opts.NanoCPUs%1e9)
		fmt.Fprintf(&preview, "  %-17s %s cores\n", "CPU limit", strings.TrimRight(strings.TrimRight(cores, "0"), "."))
	}
	if opts.MemoryBytes > 0 {
		fmt.Fprintf(&preview, "  %-17s %d bytes\n", "Memory limit", opts.MemoryBytes)
	}
	if opts.Timeout > 0 {
		fmt.Fprintf(&preview, "  %-17s %s\n", "Timeout", opts.Timeout)
	}
	if opts.Agent.SupportsImages() {
		for _, path := range opts.Images {
			fmt.Fprintf(&preview, "  %-17s %q\n", "Image attachment", path)
		}
	}
	for _, path := range opts.Files {
		fmt.Fprintf(&preview, "  %-17s %q\n", "File attachment", path)
	}
	for _, path := range opts.Folders {
		fmt.Fprintf(&preview, "  %-17s %q\n", "Folder attachment", path)
	}

	preview.WriteString("\nPlanned publication\n")
	switch {
	case opts.PREnsure:
		preview.WriteString("  Agent             Commit changes and prepare branch and session summaries\n")
		fmt.Fprintf(&preview, "  Host              After agent success, look up the open PR for origin/%s\n", branch)
		preview.WriteString("  Pull request      Push and update the matching PR, or push and create one into the recorded base if there are reviewable changes\n")
		preview.WriteString("  Conditions        Successful agent exit and clean worktree\n")
	case opts.PR && resume:
		preview.WriteString("  Agent             Commit changes and prepare a session summary and checklist\n")
		fmt.Fprintf(&preview, "  Host              Push to origin/%s\n", branch)
		preview.WriteString("  Pull request      Requires an open PR into <base branch> and appends the session text if there are net changes\n")
		preview.WriteString("  Conditions        Successful agent exit and clean worktree\n")
	case opts.PR:
		preview.WriteString("  Agent             Commit changes and prepare PR text\n")
		fmt.Fprintf(&preview, "  Host              Push to origin/%s\n", branch)
		preview.WriteString("  Pull request      Create or reuse an open PR into <base branch>\n")
		if len(opts.Reviewers) > 0 {
			fmt.Fprintf(&preview, "  Reviewers         Request on new PR: %s\n", strings.Join(opts.Reviewers, ", "))
		}
		preview.WriteString("  Conditions        Successful agent exit, clean worktree, and reviewable changes\n")
	case opts.Push:
		preview.WriteString("  Agent             Commit changes in the sandbox\n")
		fmt.Fprintf(&preview, "  Host              Push to origin/%s\n", branch)
		preview.WriteString("  Conditions        Successful agent exit and clean worktree\n")
	default:
		preview.WriteString("  None              Leave changes uncommitted in the worktree\n")
	}
	if opts.Push || opts.PR {
		if opts.CommitMessage == "" {
			fmt.Fprintf(&preview, "  %-17s %s\n", "Commit message", "chosen by agent")
		} else {
			fmt.Fprintf(&preview, "  %-17s %q\n", "Commit message", opts.CommitMessage)
		}
	}

	preview.WriteString("\nUser prompt\n─────────────────\n")
	preview.WriteString(opts.Prompt)
	if opts.Prompt != "" && !strings.HasSuffix(opts.Prompt, "\n") {
		preview.WriteByte('\n')
	}
	_, err = io.WriteString(out, preview.String())
	return err
}
