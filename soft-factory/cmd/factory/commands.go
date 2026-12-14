package main

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"soft-factory/internal/sandbox"
)

// newRootCmd builds the CLI command tree. run executes the selected workflow;
// tests pass a fake to check routing without starting agent-sandbox.
func newRootCmd(run func(workflowOptions) error) *cobra.Command {
	var images []string
	var taskFile string
	var dryRun bool
	root := &cobra.Command{
		Use:           "software-factory",
		Short:         "Implement a task, review it, classify risk, and explain the final changes.",
		Long:          "Implement a task, review it, classify risk, and explain the final changes.\n\nReads software-factory.json from the project root, or the file passed with --config,\nincluding agentSandbox settings. Relative paths in it stay relative to the project root.\nSettings use CLI flags; no sandbox configuration JSON is generated.\nSet agentSandbox.run.reviewers to request GitHub reviewers on new pull requests. Use host authentication.",
		Version:       version,
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			opts, err := optionsFrom(cmd)
			if err != nil {
				return err
			}
			if err := validateImagePaths(images); err != nil {
				return err
			}
			if cmd.Flags().Changed("file") {
				if strings.TrimSpace(taskFile) == "" {
					return fmt.Errorf("--file requires a non-empty file path")
				}
				if opts.JiraURL != "" {
					return fmt.Errorf("--file and --jira are mutually exclusive")
				}
				if opts.TrelloURL != "" {
					return fmt.Errorf("--file and --trello are mutually exclusive")
				}
				if opts.GitHubIssueURL != "" {
					return fmt.Errorf("--file and --github-issue are mutually exclusive")
				}
				opts.TaskFile = taskFile
			}
			opts.Images = images
			if dryRun {
				detach, err := cmd.Flags().GetBool("detach")
				if err != nil {
					return err
				}
				if detach {
					return fmt.Errorf("--dry-run and --detach are mutually exclusive")
				}
				return previewWorkflow(cmd.OutOrStdout(), opts)
			}
			return dispatchWorkflow(cmd, opts, run)
		},
	}
	root.SetVersionTemplate("{{.Version}}\n")
	root.CompletionOptions.DisableDefaultCmd = true
	root.Flags().StringVar(&taskFile, "file", "", "Task prompt file to use instead of agentSandbox.run.filePrompt")
	root.PersistentFlags().String("jira", "", "Jira Cloud issue URL to use instead of agentSandbox.run.filePrompt")
	root.PersistentFlags().String("trello", "", "Trello card URL to use instead of agentSandbox.run.filePrompt")
	addGitHubIssueFlag(root)
	addConfigFlag(root)
	addDetachFlag(root)
	root.Flags().BoolVar(&dryRun, "dry-run", false, "Preview configured stages, publication, and the task without running the workflow")
	addNoVerificationFlag(root)
	addImageFlag(root, &images)

	root.AddCommand(newDoctorCmd())
	root.AddCommand(newUpdateCmd())
	root.AddCommand(newVersionCheckCmd())
	root.AddCommand(newContinueCmd(run))
	root.AddCommand(newResumeCmd(run))
	root.AddCommand(newStageCmd(run))
	root.AddCommand(newAuditCmd())
	root.AddCommand(newScheduledTaskCmd())
	root.AddCommand(newProcessesCmd())
	root.AddCommand(newStopCmd())
	return root
}

// addConfigFlag registers --config/-c on a command that loads the factory configuration.
func addConfigFlag(cmd *cobra.Command) {
	cmd.Flags().StringP("config", "c", factoryConfigFile, "Factory configuration file to use instead of software-factory.json")
}

// configPathFrom returns the --config value, or an empty string when the flag was not set.
func configPathFrom(cmd *cobra.Command) (string, error) {
	flags := cmd.Flags()
	if !flags.Changed("config") {
		return "", nil
	}
	path, err := flags.GetString("config")
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(path) == "" {
		return "", fmt.Errorf("--config requires a non-empty file path")
	}
	return path, nil
}

// addNoVerificationFlag registers --no-verification on a workflow command.
func addNoVerificationFlag(cmd *cobra.Command) {
	cmd.Flags().Bool(noVerificationFlagName(), false, "Skip automatic Agent Sandbox verification instructions.")
}

// noVerificationFlagName returns the Cobra flag name without its leading dashes.
func noVerificationFlagName() string {
	return strings.TrimPrefix(sandbox.NoVerificationFlag, "--")
}

func addImageFlag(cmd *cobra.Command, paths *[]string) {
	cmd.Flags().StringArrayVar(paths, "image", nil, "Append a project-relative or absolute image path for implementation only (repeatable)")
}

func validateImagePaths(paths []string) error {
	for _, path := range paths {
		if strings.TrimSpace(path) == "" {
			return fmt.Errorf("--image requires a non-empty file path")
		}
	}
	return nil
}

// addGitHubIssueFlag registers the issue source only on supported workflow commands.
func addGitHubIssueFlag(cmd *cobra.Command) {
	cmd.Flags().String("github-issue", "", "GitHub issue URL to use instead of agentSandbox.run.filePrompt")
}

func optionsFrom(cmd *cobra.Command) (workflowOptions, error) {
	flags := cmd.Flags()
	issueURL, err := flags.GetString("jira")
	if err != nil {
		return workflowOptions{}, err
	}
	if flags.Changed("jira") && strings.TrimSpace(issueURL) == "" {
		return workflowOptions{}, fmt.Errorf("--jira requires a non-empty issue URL")
	}
	trelloURL, err := flags.GetString("trello")
	if err != nil {
		return workflowOptions{}, err
	}
	if flags.Changed("trello") && strings.TrimSpace(trelloURL) == "" {
		return workflowOptions{}, fmt.Errorf("--trello requires a non-empty card URL")
	}
	if issueURL != "" && trelloURL != "" {
		return workflowOptions{}, fmt.Errorf("--jira and --trello are mutually exclusive")
	}
	var githubIssueURL string
	if flags.Changed("github-issue") {
		githubIssueURL, err = flags.GetString("github-issue")
		if err != nil {
			return workflowOptions{}, err
		}
		githubIssueURL = strings.TrimSpace(githubIssueURL)
		if githubIssueURL == "" {
			return workflowOptions{}, fmt.Errorf("--github-issue requires a non-empty issue URL")
		}
		if issueURL != "" || trelloURL != "" {
			return workflowOptions{}, fmt.Errorf("--github-issue is mutually exclusive with --jira and --trello")
		}
	}
	configPath, err := configPathFrom(cmd)
	if err != nil {
		return workflowOptions{}, err
	}
	noVerification, err := flags.GetBool(noVerificationFlagName())
	if err != nil {
		return workflowOptions{}, err
	}
	return workflowOptions{
		JiraURL: issueURL, TrelloURL: trelloURL, GitHubIssueURL: githubIssueURL,
		ConfigPath: configPath, NoVerification: noVerification,
	}, nil
}
