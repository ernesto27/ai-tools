package sandbox

import (
	"crypto/rand"
	"fmt"
	"os"

	"soft-factory/internal/config"
	"soft-factory/internal/executionlog"
	"soft-factory/internal/prompts"
	"soft-factory/skills"
)

func securityFindings(input TaskContext) (string, error) {
	input.Log.BeginSecurityFindings()
	skill, err := skills.ReadFile("security-review/SKILL.md")
	if err != nil {
		return "", fmt.Errorf("read security review skill: %w", err)
	}
	task, err := taskText(input)
	if err != nil {
		return "", err
	}
	snapshot, err := changeEvidence(input.Context, input.Branch)
	if err != nil {
		return "", fmt.Errorf("collect security review evidence: %w", err)
	}
	if input.Log == nil {
		if err := executionlog.IgnoreStageReports(); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: prepare security findings report: %v\n", err)
		}
	}
	filename := ".soft-factory-stage-changes-" + rand.Text() + "-review.txt"
	additional := "(none)"
	if input.CustomSkills.SecurityReview != nil {
		additional = input.CustomSkills.SecurityReview.Content
	}
	// A project prompt replaces only the bundled criteria; the read-only
	// restrictions and report schema stay in force in saveFindings mode.
	skillText := string(skill)
	custom := input.CustomPrompts.SecurityReview
	if custom != nil {
		skillText = custom.Content
	}
	settings := input.Config.Stages.SecurityReview.StageConfig
	options := ExecuteOptions{
		Config: input.Config, BranchSet: input.BranchSet, Stage: config.StageSecurityReview,
		StageConfig: settings, Args: appendStageArgs([]string{"resume", "-f", ""}, settings),
		Branch: input.Branch, Context: input.Context, Log: input.Log,
		NoVerification: input.NoVerification,
	}
	options, cleanup, err := prepareStagePrompt(options, input.Documents, snapshot, func(documents, evidence string) (string, error) {
		taskPrompt, err := renderTaskPrompt(task, documents)
		if err != nil {
			return "", err
		}
		return prompts.Render("security-findings.txt", map[string]any{
			"Skill": skillText, "Custom": custom != nil, "AdditionalSkill": additional, "Task": taskPrompt,
			"HostEvidence": evidence, "ReportPath": executionlog.ContainerReportPath(filename),
		})
	})
	if err != nil {
		return "", err
	}
	defer cleanup()
	_, runErr := execute(options)
	// Collect only this attempt's dedicated final report, including on failure.
	// Collection errors warn and never change execution or re-enable corrections.
	if input.Log != nil {
		source, err := executionlog.StageReportPath(input.Context, input.Branch, filename)
		input.Log.SecurityFindings(filename, source, err)
		if runErr == nil && err == nil {
			if err := input.Log.ArchiveReview(config.StageSecurityReview, source); err != nil {
				fmt.Fprintf(os.Stderr, "Warning: archive security review evidence: %v\n", err)
			}
		}
	}
	return filename, runErr
}
