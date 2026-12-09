package main

import (
	"fmt"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"soft-factory/internal/config"
	"soft-factory/internal/executionlog"
)

const (
	runningStageLabel  = "RUNNING"
	pendingStatusLabel = "PENDING"
)

func addDetachFlag(cmd *cobra.Command) {
	cmd.Flags().Bool("detach", false, "Start the workflow in the background")
}

func dispatchWorkflow(cmd *cobra.Command, opts workflowOptions, run func(workflowOptions) error) error {
	detach, err := cmd.Flags().GetBool("detach")
	if err != nil {
		return err
	}
	if !detach {
		return run(opts)
	}
	pid, err := startDetached(detachedArgs(opts), nil)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(), "Started PID %d\n", pid)
	return err
}

func newProcessesCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "ps",
		Short: "List active Soft Factory workflows",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			entries, err := executionlog.ListActive()
			if err != nil {
				return err
			}
			if len(entries) == 0 {
				_, err := fmt.Fprintln(cmd.OutOrStdout(), "No active software-factory workflows.")
				return err
			}
			table := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			fmt.Fprintln(table, "PID\tPROJECT\tBRANCH\tSTAGE\tSTATUS")
			for _, entry := range entries {
				stage, status := activeStage(entry.LogDir)
				fmt.Fprintf(table, "%d\t%q\t%q\t%s\t%s\n", entry.PID, entry.Project, entry.Branch, stage, status)
			}
			return table.Flush()
		},
	}
}

func activeStage(logDir string) (string, string) {
	stage, status, err := executionlog.ReadStageStatus(logDir)
	if err != nil || !slices.Contains(config.Stages, stage) {
		return runningStageLabel, pendingStatusLabel
	}
	switch status {
	case executionlog.StatusSucceeded, executionlog.StatusFailed, executionlog.StatusInterrupted:
		return strings.ToUpper(string(stage)), status
	default:
		return runningStageLabel, pendingStatusLabel
	}
}

func newStopCmd() *cobra.Command {
	var project, branch string
	var wait bool
	cmd := &cobra.Command{
		Use:   "stop",
		Short: "Request a graceful stop by project and branch",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if wait {
				if err := executionlog.StopActiveAndWait(project, branch); err != nil {
					return err
				}
				_, err := fmt.Fprintf(cmd.OutOrStdout(), "Workflow stopped for branch %q in %q.\n", branch, project)
				return err
			}
			if err := executionlog.StopActive(project, branch); err != nil {
				return err
			}
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "Stop requested for branch %q in %q.\n", branch, project)
			return err
		},
	}
	cmd.Flags().StringVar(&project, "project", "", "Project directory")
	cmd.Flags().StringVar(&branch, "branch", "", "Exact workflow branch name")
	cmd.Flags().BoolVar(&wait, "wait", false, "Wait up to 60 seconds for the workflow to exit")
	_ = cmd.MarkFlagRequired("project")
	_ = cmd.MarkFlagRequired("branch")
	return cmd
}
