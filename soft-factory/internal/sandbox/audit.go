package sandbox

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"soft-factory/internal/config"
	"soft-factory/internal/executionlog"
	"soft-factory/internal/prompts"
)

// AuditBranch returns the branch whose worktree an audit runs in.
func AuditBranch(cfg config.Config) string {
	if cfg.AgentSandbox.Resume != nil && cfg.AgentSandbox.Resume.Branch != nil {
		return *cfg.AgentSandbox.Resume.Branch
	}
	return cfg.AgentSandbox.Branch
}

// ValidateAuditLog returns the cleaned absolute path of a regular log file.
func ValidateAuditLog(logPath string) (string, error) {
	if !filepath.IsAbs(logPath) {
		return "", fmt.Errorf("audit requires an absolute log path")
	}
	logPath = filepath.Clean(logPath)
	info, err := os.Stat(logPath)
	if err != nil {
		return "", fmt.Errorf("inspect audit log: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("audit log must be a regular file")
	}
	return logPath, nil
}

// AuditOutputPaths returns the archived HTML report and the detached console
// log for logPath, both beside the log.
func AuditOutputPaths(logPath string) (string, string) {
	stem := strings.TrimSuffix(filepath.Base(logPath), filepath.Ext(logPath))
	base := filepath.Join(filepath.Dir(logPath), stem+"-audit")
	return base + ".html", base + ".log"
}

// Audit generates an HTML audit report for logPath. Cancelling ctx interrupts
// the sandbox and leaves any previously archived report untouched.
func Audit(ctx context.Context, logPath string, cfg config.Config) error {
	logPath, err := ValidateAuditLog(logPath)
	if err != nil {
		return err
	}
	branch := AuditBranch(cfg)
	worktree, err := executionlog.WorktreeForBranch(ctx, branch)
	if err != nil {
		return err
	}
	reportName := fmt.Sprintf(".soft-factory-audit-%d.html", time.Now().UnixNano())
	temporary := filepath.Join(worktree, reportName)
	if _, err := os.Lstat(temporary); err == nil {
		return fmt.Errorf("temporary audit report already exists")
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect temporary audit report: %w", err)
	}
	// Remove a partial report when the audit fails or is interrupted, wherever
	// StageReportPath would have looked for it.
	defer func() {
		os.Remove(temporary)
		if path, err := executionlog.StageReportPath(context.WithoutCancel(ctx), branch, reportName); err == nil {
			os.Remove(path)
		}
	}()
	filename := filepath.Base(logPath)
	outputPath, _ := AuditOutputPaths(logPath)
	prompt, err := prompts.Render("audit.txt", map[string]any{
		"LogPath":           filepath.ToSlash(filepath.Join("/agent-sandbox-files/1", filename)),
		"OutputHTMLPath":    executionlog.ContainerReportPath(reportName),
		"AuditHTMLTemplate": prompts.AuditHTMLTemplate(),
	})

	if err != nil {
		return err
	}

	path, err := writePrompt(prompt)
	if err != nil {
		return err
	}
	defer os.Remove(path)

	args := []string{"resume", "--push=false", "--pr=false", "-f", path, "--file", logPath}
	args = appendStageArgs(args, cfg.Audit)

	_, err = execute(ExecuteOptions{
		Context:     ctx,
		Config:      cfg,
		StageConfig: cfg.Audit,
		Args:        args,
		Prompt:      prompt,
		Branch:      branch,
		BranchSet:   true,
	})
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("audit interrupted: %w", ctx.Err())
		}
		return err
	}
	source, err := executionlog.StageReportPath(ctx, branch, reportName)
	if err != nil {
		return err
	}
	if err := archiveReport(source, outputPath, true); err != nil {
		return err
	}
	if err := os.Remove(source); err != nil {
		return fmt.Errorf("remove temporary audit report: %w", err)
	}
	fmt.Printf("\nReport saved: %s\n", outputPath)
	return nil
}
