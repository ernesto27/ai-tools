package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"soft-factory/internal/config"
	"soft-factory/internal/executionlog"
	"soft-factory/internal/sandbox"
)

func newAuditCmd() *cobra.Command {
	var logPath string
	var detach bool

	cmd := &cobra.Command{
		Use:   "audit",
		Short: "Create audit html for log file",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			configPath, err := configPathFrom(cmd)
			if err != nil {
				return err
			}
			if detach {
				return startDetachedAudit(cmd, logPath, configPath)
			}
			if configPath == "" {
				configPath = factoryConfigFile
			}
			cfg, err := config.Load(configPath)
			if err != nil {
				return err
			}
			auditLog, err := sandbox.ValidateAuditLog(logPath)
			if err != nil {
				return err
			}
			lease, err := executionlog.TrackAudit(sandbox.AuditBranch(cfg), auditLog)
			if err != nil {
				return err
			}
			defer lease.Close()
			if reportDetachedStartup != nil {
				if err := truncateDetachedOutput(); err != nil {
					return err
				}
				reportDetachedStartup(nil)
			}
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return sandbox.Audit(ctx, auditLog, cfg)
		},
	}

	cmd.Flags().StringVar(&logPath, "log", "", "Absolute path to the execution log")
	cmd.Flags().BoolVar(&detach, "detach", false, "Start the audit in the background")
	addConfigFlag(cmd)
	if err := cmd.MarkFlagRequired("log"); err != nil {
		panic(err)
	}

	cmd.AddCommand(newAuditStopCmd())
	cmd.AddCommand(newAuditProcessesCmd())
	return cmd
}

// detachedAuditArgs rebuilds the audit invocation for the background child.
func detachedAuditArgs(logPath, configPath string) []string {
	args := []string{"audit", "--log=" + logPath}
	if configPath != "" {
		args = append(args, "--config="+configPath)
	}
	return args
}

func startDetachedAudit(cmd *cobra.Command, logPath, configPath string) error {
	if !filepath.IsAbs(logPath) {
		return fmt.Errorf("audit requires an absolute log path")
	}
	logPath = filepath.Clean(logPath)
	reportPath, outputPath := sandbox.AuditOutputPaths(logPath)
	// The child truncates this file once it owns the audit lock, so a refused
	// start never clobbers the output of the audit already running.
	output, err := os.OpenFile(outputPath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
	if err != nil {
		return fmt.Errorf("open audit output: %w", err)
	}
	defer output.Close()
	pid, err := startDetached(detachedAuditArgs(logPath, configPath), output)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(), "Started audit PID %d\nOutput: %s\nReport: %s\n", pid, outputPath, reportPath)
	return err
}

// truncateDetachedOutput clears a previous audit's console log.
func truncateDetachedOutput() error {
	info, err := os.Stdout.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	if err := os.Stdout.Truncate(0); err != nil {
		return fmt.Errorf("truncate audit output: %w", err)
	}
	return nil
}

func newAuditStopCmd() *cobra.Command {
	var logPath string
	var wait bool
	cmd := &cobra.Command{
		Use:   "stop",
		Short: "Request a graceful stop of the audit reading a log file",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if wait {
				if err := executionlog.StopAuditAndWait(logPath); err != nil {
					return err
				}
				_, err := fmt.Fprintf(cmd.OutOrStdout(), "Audit stopped for log %q.\n", logPath)
				return err
			}
			if err := executionlog.StopAudit(logPath); err != nil {
				return err
			}
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "Audit stop requested for log %q.\n", logPath)
			return err
		},
	}
	cmd.Flags().StringVar(&logPath, "log", "", "Execution log path the audit is reading")
	cmd.Flags().BoolVar(&wait, "wait", false, "Wait up to 60 seconds for the audit to exit")
	_ = cmd.MarkFlagRequired("log")
	return cmd
}

// auditProcessJSON is the `audit ps --json` contract; it is independent of executionlog.ActiveAudit.
type auditProcessJSON struct {
	PID     int    `json:"pid"`
	Project string `json:"project"`
	Branch  string `json:"branch"`
	Log     string `json:"log"`
}

func newAuditProcessesCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "ps",
		Short: "List active audits",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			audits, err := executionlog.ListAudits()
			if err != nil {
				return err
			}
			if asJSON {
				processes := make([]auditProcessJSON, 0, len(audits))
				for _, audit := range audits {
					processes = append(processes, auditProcessJSON{PID: audit.PID, Project: audit.Project, Branch: audit.Branch, Log: audit.Log})
				}
				return writeJSON(cmd.OutOrStdout(), processes)
			}
			if len(audits) == 0 {
				_, err := fmt.Fprintln(cmd.OutOrStdout(), "No active audits.")
				return err
			}
			table := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			fmt.Fprintln(table, "PID\tPROJECT\tBRANCH\tLOG")
			for _, audit := range audits {
				fmt.Fprintf(table, "%d\t%q\t%q\t%q\n", audit.PID, audit.Project, audit.Branch, audit.Log)
			}
			return table.Flush()
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Print active audits as a JSON array")
	return cmd
}
