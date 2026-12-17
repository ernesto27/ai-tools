package sandbox

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"soft-factory/internal/config"
)

// PreviewOptions contains the invocation settings that affect the default workflow plan.
type PreviewOptions struct {
	ConfigPath     string
	Branch         string
	BranchSet      bool
	TaskFile       string
	RemoteTask     bool
	NoVerification bool
}

// WriteWorkflowPreview renders the default workflow without preparing or executing any stage.
func WriteWorkflowPreview(out io.Writer, cfg config.Config, opts PreviewOptions) error {
	var task string
	var err error
	enabled := false
	for _, stage := range config.Stages {
		if cfg.StageDisabled(stage) {
			continue
		}
		enabled = true
		switch {
		case opts.RemoteTask:
			task = "<fetched from the selected task provider at runtime>"
		case opts.TaskFile != "":
			content, readErr := os.ReadFile(opts.TaskFile)
			task, err = string(content), readErr
		default:
			task, err = readConfiguredTask(cfg.AgentSandbox)
		}
		if err != nil {
			return fmt.Errorf("preview task: %w", err)
		}
		break
	}

	stages := map[config.Stage]struct {
		label    string
		settings config.StageConfig
	}{
		config.StageImplementation:     {"Implementation", cfg.Stages.Implementation},
		config.StageCodeReview:         {"Code review", cfg.Stages.CodeReview},
		config.StageSecurityReview:     {"Security review", cfg.Stages.SecurityReview.StageConfig},
		config.StageRiskClassification: {"Risk classification", cfg.Stages.RiskClassification},
		config.StageReviewChanges:      {"Final walkthrough", cfg.Stages.ReviewChanges},
	}
	type row struct{ stage, action, agent, publication string }
	rows := []row{{"Stage", "Action", "Agent", "Publication"}}
	var details strings.Builder
	branch, branchSet := opts.Branch, opts.BranchSet || opts.Branch != ""
	if opts.TaskFile != "" {
		branch, branchSet = "<generated at runtime>", true
	}
	if branchSet && enabled {
		fmt.Fprintf(&details, "  Branch: %q\n", branch)
	}
	if opts.NoVerification && enabled {
		details.WriteString("  Verification: disabled\n")
	}
	for _, stage := range config.Stages {
		entry := stages[stage]
		if cfg.StageDisabled(stage) {
			rows = append(rows, row{entry.label, "Skip", "—", "—"})
			continue
		}
		mode, action := "resume", "Resume"
		if stage == config.StageImplementation {
			mode, action = "run", "Run"
		}
		if stage == config.StageSecurityReview && cfg.Stages.SecurityReview.SaveFindings {
			action = "Report"
		}
		args := []string{mode}
		if stage == config.StageRiskClassification || stage == config.StageReviewChanges {
			args = append(args, "--push=false", "--pr=false")
		}
		// Generated prompts supersede both section task sources; no file is created.
		args = appendStageArgs(append(args, "-f", "<runtime>"), entry.settings)
		argv, agent := sandboxArgs(ExecuteOptions{
			Config: cfg, Stage: stage, Args: args, Branch: branch, BranchSet: branchSet,
		})
		if agent == "" {
			agent = "Sandbox default"
		} else if strings.ContainsFunc(agent, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
			agent = strconv.Quote(agent)
		}
		publication, settings := summarizePreviewSettings(argv[1:], mode, branchSet)
		rows = append(rows, row{entry.label, action, agent, publication})
		if entry.settings.CustomSkill != "" {
			settings = append(settings, fmt.Sprintf("custom skill %q", entry.settings.CustomSkill))
		}
		if len(settings) > 0 {
			fmt.Fprintf(&details, "  %s: %s\n", entry.label, strings.Join(settings, "; "))
		}
	}
	for _, path := range cfg.Documents {
		fmt.Fprintf(&details, "  Supporting document: %q\n", path)
	}
	if cfg.GoogleDrive != nil && (len(cfg.GoogleDrive.Files) != 0 || len(cfg.GoogleDrive.Folders) != 0) {
		details.WriteString("  Google Drive documents: fetched at runtime.\n")
	}

	var preview strings.Builder
	fmt.Fprintf(&preview, "Dry run · %q\n\n", opts.ConfigPath)
	agentWidth := 10
	for _, row := range rows {
		agentWidth = max(agentWidth, utf8.RuneCountInString(row.agent)+2)
	}
	for _, row := range rows {
		fmt.Fprintf(&preview, "%-22s%-9s%-*s%s\n", row.stage, row.action, agentWidth, row.agent, row.publication)
	}
	if details.Len() > 0 {
		fmt.Fprintf(&preview, "\nDetails\n%s", details.String())
	}
	if task != "" {
		preview.WriteString("\nTask\n")
		for _, line := range strings.Split(strings.TrimSuffix(task, "\n"), "\n") {
			if line != "" {
				preview.WriteString("  ")
				preview.WriteString(line)
			}
			preview.WriteByte('\n')
		}
	}
	preview.WriteString("\nSandbox default: resolved by Agent Sandbox.\n")
	preview.WriteString("Runtime only: stage instructions, reports, and any PR summary update.\n")
	_, err = io.WriteString(out, preview.String())
	return err
}

// Show only allowlisted flags, never raw argv or authentication values.
func summarizePreviewSettings(args []string, mode string, sharedBranch bool) (string, []string) {
	push, pr := "", ""
	var settings, reviewers, commitMessages []string
	for i := 0; i < len(args); i++ {
		name, value, inline := strings.Cut(args[i], "=")
		if !inline {
			if i+1 == len(args) {
				break
			}
			i++
			value = args[i]
		}
		switch name {
		case "--push":
			push = value
		case "--pr":
			pr = value
		case "--reviewers":
			reviewers = append(reviewers, value)
		case "--commitMessage":
			commitMessages = append(commitMessages, value)
		case "--branch":
			if !sharedBranch {
				settings = append(settings, fmt.Sprintf("branch %q", value))
			}
		case "-m", "--model", "--effort", "--baseImage", "--hn", "--file", "--image":
			label := strings.TrimPrefix(name, "--")
			switch name {
			case "-m":
				label = "model"
			case "--hn":
				label = "host network"
			case "--baseImage":
				label = "base image"
			}
			settings = append(settings, fmt.Sprintf("%s %q", label, value))
		}
	}
	if pr != "false" {
		for _, reviewer := range reviewers {
			settings = append(settings, fmt.Sprintf("reviewers %q", reviewer))
		}
	}
	if pr != "false" || push != "false" {
		for _, message := range commitMessages {
			settings = append(settings, fmt.Sprintf("commit message %q", message))
		}
	}
	publication := "Sandbox default"
	switch {
	case pr == "true" && mode == "run":
		publication = "Push + open/reuse PR"
	case pr == "true":
		publication = "Push + update open PR"
	case push == "true" && pr == "false":
		publication = "Push"
	case push == "true":
		publication = "Push (PR: Sandbox default)"
	case push == "false" && pr == "false":
		publication = "None"
	}
	return publication, settings
}
