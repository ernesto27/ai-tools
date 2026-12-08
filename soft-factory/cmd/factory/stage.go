package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"soft-factory/internal/config"
)

// newStageCmd runs exactly one pipeline stage on an existing branch of a project.
func newStageCmd(run func(workflowOptions) error) *cobra.Command {
	var project, branch string
	var images []string
	cmd := &cobra.Command{
		Use:   "stage <name> --project <dir> --branch <name>",
		Short: "Run one workflow stage on an existing branch",
		Long: "Run exactly one workflow stage on an existing branch, outside the pipeline order.\n\n" +
			"Stages: " + stageNames() + ".\n" +
			"Factory works from --project: software-factory.json (or --config), .env, skills, documents, and logs\n" +
			"resolve there. The implementation stage resumes the branch with agentSandbox.resume settings.\n" +
			"riskClassification uses only review reports produced in the same invocation, so on its own it runs\n" +
			"without review evidence. The selected stage runs even when configuration disables it. After a successful stage,\n" +
			"the execution summary is appended to the branch's pull request as in a full run.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			stage, err := parseStage(args[0])
			if err != nil {
				return err
			}
			if strings.TrimSpace(project) == "" {
				return fmt.Errorf("--project requires a non-empty directory")
			}
			if strings.TrimSpace(branch) == "" {
				return fmt.Errorf("--branch requires a non-empty branch name")
			}
			opts, err := optionsFrom(cmd)
			if err != nil {
				return err
			}
			if err := validateImagePaths(images); err != nil {
				return err
			}
			if len(images) != 0 && stage != config.StageImplementation {
				return fmt.Errorf("--image is only supported for the implementation stage")
			}
			opts.Stage, opts.Project, opts.Branch, opts.Continue, opts.Images = stage, project, branch, true, images
			return dispatchWorkflow(cmd, opts, run)
		},
	}
	cmd.Flags().StringVar(&project, "project", "", "Project directory")
	cmd.Flags().StringVar(&branch, "branch", "", "Exact workflow branch name")
	_ = cmd.MarkFlagRequired("project")
	_ = cmd.MarkFlagRequired("branch")
	addConfigFlag(cmd)
	addDetachFlag(cmd)
	addNoVerificationFlag(cmd)
	addImageFlag(cmd, &images)
	return cmd
}

// parseStage accepts only the exact, case-sensitive stage identifiers.
func parseStage(name string) (config.Stage, error) {
	stage := config.Stage(name)
	if !slices.Contains(config.Stages, stage) {
		return "", fmt.Errorf("unknown stage %q; valid stages: %s", name, stageNames())
	}
	return stage, nil
}

func stageNames() string {
	names := make([]string, len(config.Stages))
	for i, stage := range config.Stages {
		names[i] = string(stage)
	}
	return strings.Join(names, ", ")
}
