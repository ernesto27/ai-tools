package sandbox

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	sandboxconfig "github.com/ernesto27/ai-tools/agent-sandbox/config"

	"soft-factory/internal/config"
	"soft-factory/internal/executionlog"
	"soft-factory/internal/prompts"
	"soft-factory/skills"
)

type ExecuteOptions struct {
	Config            config.Config
	BranchSet         bool
	Stage             config.Stage
	StageConfig       config.StageConfig
	Branch            string
	Args              []string
	ReportName        string
	Prompt            string
	PromptAttachment  string
	Context           context.Context
	Log               *executionlog.Run
	StderrOnly        bool
	ChangeSummaryFile string
	RiskResultFile    string
	// NoVerification forwards --no-verification to Agent Sandbox.
	NoVerification bool
}

// ProjectSkill holds a project skill loaded during workflow setup.
type ProjectSkill struct {
	Name    string
	Content string
}

type ProjectSkills struct {
	Implementation     *ProjectSkill
	CodeReview         *ProjectSkill
	SecurityReview     *ProjectSkill
	RiskClassification *ProjectSkill
	ReviewChanges      *ProjectSkill
}

// ResolvedTask holds the task text and whether it came from an override.
type ResolvedTask struct {
	Text     string
	Override bool
}

// TaskContext carries the task and supporting documents through all stages.
type TaskContext struct {
	ResolvedTask *ResolvedTask
	TaskOverride string
	Documents    string
	CustomSkills ProjectSkills
	// CustomPrompts replace bundled stage instructions and skills when set.
	CustomPrompts CustomPrompts
	Context       context.Context
	Log           *executionlog.Run
	Branch        string
	BranchSet     bool
	Continue      bool
	Config        config.Config
	// NoVerification skips automatic Agent Sandbox verification instructions.
	NoVerification bool
}

func Run(input TaskContext) error {
	mode := "run"
	if input.Continue {
		mode = "resume"
	}
	task, err := ResolveTask(input)
	if err != nil {
		return err
	}
	additionalSkill, err := customSkillPrompt(input.CustomSkills.Implementation, false)
	if err != nil {
		return err
	}
	suffix, changesFilename, err := input.Log.StageChangesPrompt("")
	if err != nil {
		return err
	}
	options, cleanup, err := prepareStagePrompt(ExecuteOptions{
		Config: input.Config, BranchSet: input.BranchSet, Stage: config.StageImplementation,
		StageConfig: input.Config.Stages.Implementation, Branch: input.Branch,
		Args:    appendStageArgs([]string{mode, "-f", ""}, input.Config.Stages.Implementation),
		Context: input.Context, Log: input.Log, ChangeSummaryFile: changesFilename,
		NoVerification: input.NoVerification,
	}, input.Documents, changeSnapshot{}, func(documents, _ string) (string, error) {
		prompt := task.Text
		if task.Override || documents != "" {
			var err error
			prompt, err = renderTaskPrompt(task.Text, documents)
			if err != nil {
				return "", err
			}
		}
		return prompt + additionalSkill + suffix, nil
	})
	if err != nil {
		return err
	}
	defer cleanup()
	_, err = execute(options)
	return err
}

func customSkillPrompt(skill *ProjectSkill, reviewerOnly bool) (string, error) {
	if skill == nil {
		return "", nil
	}
	scope := ""
	if reviewerOnly {
		var err error
		scope, err = prompts.Render("reviewer-scope.txt", nil)
		if err != nil {
			return "", err
		}
	}
	return prompts.Render("custom-skill.txt", map[string]any{
		"Name": skill.Name, "Scope": scope, "Content": skill.Content,
	})
}

func Review(input TaskContext) (string, error) {
	additionalSkill, err := customSkillPrompt(input.CustomSkills.CodeReview, true)
	if err != nil {
		return "", err
	}
	return review(input, config.StageCodeReview, "code-review/SKILL.md", additionalSkill, input.CustomPrompts.CodeReview)
}

func SecurityReview(input TaskContext) (string, error) {
	if input.Config.Stages.SecurityReview.SaveFindings {
		return securityFindings(input)
	}
	additionalSkill, err := customSkillPrompt(input.CustomSkills.SecurityReview, true)
	if err != nil {
		return "", err
	}
	return review(input, config.StageSecurityReview, "security-review/SKILL.md", additionalSkill, input.CustomPrompts.SecurityReview)
}

// ReviewChanges asks the sandbox agent to write the walkthrough, then archives it.
func ReviewChanges(input TaskContext) error {
	if input.Log == nil {
		return fmt.Errorf("change walkthrough requires an execution log directory")
	}
	skill, err := skills.ReadFile("review-changes/SKILL.md")
	if err != nil {
		return fmt.Errorf("read review-changes skill: %w", err)
	}
	task, err := taskText(input)
	if err != nil {
		return err
	}
	snapshot, err := changeEvidence(input.Context, input.Branch)
	if err != nil {
		return fmt.Errorf("collect final change evidence: %w", err)
	}
	source := filepath.Join(snapshot.Worktree, fmt.Sprintf(".soft-factory-review-changes-%d.md", time.Now().UnixNano()))
	if _, err := os.Lstat(source); err == nil {
		return fmt.Errorf("temporary change walkthrough path already exists: %q", source)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect temporary change walkthrough path %q: %w", source, err)
	}
	additionalSkill, err := customSkillPrompt(input.CustomSkills.ReviewChanges, false)
	if err != nil {
		return err
	}
	args := []string{"resume", "--push=false", "--pr=false", "-f", ""}
	args = appendStageArgs(args, input.Config.Stages.ReviewChanges)
	options := ExecuteOptions{
		Config:         input.Config,
		BranchSet:      input.BranchSet,
		Stage:          config.StageReviewChanges,
		StageConfig:    input.Config.Stages.ReviewChanges,
		Args:           args,
		Branch:         input.Branch,
		Context:        input.Context,
		Log:            input.Log,
		StderrOnly:     true,
		NoVerification: input.NoVerification,
	}
	options, cleanup, err := prepareStagePrompt(options, input.Documents, snapshot, func(documents, evidence string) (string, error) {
		taskPrompt, err := renderTaskPrompt(task, documents)
		if err != nil {
			return "", err
		}
		data := map[string]any{
			"ReportPath": executionlog.ContainerReportPath(filepath.Base(source)),
			"Skill":      string(skill), "AdditionalSkill": additionalSkill,
			"Task": taskPrompt, "HostEvidence": evidence,
		}
		// A custom prompt replaces the bundled walkthrough frame, including the
		// bundled skill, while the fixed frame still closes the prompt.
		if custom := input.CustomPrompts.ReviewChanges; custom != nil {
			frame, err := prompts.Render("custom-review-changes.txt", data)
			if err != nil {
				return "", err
			}
			return custom.Content + "\n" + frame, nil
		}
		return prompts.Render("review-changes.txt", data)
	})
	if err != nil {
		return err
	}
	defer cleanup()
	_, err = execute(options)
	if err != nil {
		// Remove a partial walkthrough wherever the agent wrote it, without
		// letting cleanup replace the subprocess failure.
		os.Remove(source)
		candidates, _ := executionlog.StageReportCandidates(input.Context, input.Branch, filepath.Base(source))
		for _, candidate := range candidates {
			os.Remove(candidate)
		}
		return err
	}
	resolvedSource, locateErr := executionlog.StageReportPath(input.Context, input.Branch, filepath.Base(source))
	if locateErr != nil {
		return locateErr
	}
	source = resolvedSource
	destination := filepath.Join(input.Log.Path(), "05-"+string(config.StageReviewChanges)+".md")
	if archiveErr := archiveReport(source, destination, false); archiveErr != nil {
		return archiveErr
	}
	fmt.Printf("\nReport saved: %s\n", destination)
	if removeErr := os.Remove(source); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
		return fmt.Errorf("remove temporary change walkthrough %q: %w", source, removeErr)
	}
	return nil
}

// LoadProjectSkill resolves and reads a named skill before a workflow starts.
func LoadProjectSkill(projectDir, name string) (*ProjectSkill, error) {
	first := filepath.Join(projectDir, ".agents", "skills", name, "SKILL.md")
	second := filepath.Join(projectDir, ".claude", "skills", name, "SKILL.md")
	for _, path := range []string{first, second} {
		data, err := os.ReadFile(path)
		if err == nil {
			return &ProjectSkill{Name: name, Content: string(data)}, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("read project skill %q: %w", path, err)
		}
	}
	return nil, fmt.Errorf("project skill %q not found; searched %q and %q", name, first, second)
}

// review runs a review stage. A non-nil custom prompt replaces review.txt and
// the bundled skill; report instructions are always appended.
func review(input TaskContext, stage config.Stage, skillPath, additionalSkill string, custom *CustomPrompt) (string, error) {
	var settings config.StageConfig

	switch stage {
	case config.StageCodeReview:
		settings = input.Config.Stages.CodeReview
	case config.StageSecurityReview:
		settings = input.Config.Stages.SecurityReview.StageConfig
	}

	skill, err := skills.ReadFile(skillPath)
	if err != nil {
		return "", fmt.Errorf("read review skill %q: %w", skillPath, err)
	}

	task, err := taskText(input)
	if err != nil {
		return "", err
	}

	// A dedicated final report carries review evidence without execution transcripts.
	if input.Log == nil {
		if err := executionlog.IgnoreStageReports(); err != nil {
			return "", fmt.Errorf("prepare final review report: %w", err)
		}
	}
	reviewFilename := ".soft-factory-stage-changes-" + rand.Text() + "-review.txt"
	reportInstructions, err := prompts.Render("review-report.txt", map[string]any{
		"ReportPath": executionlog.ContainerReportPath(reviewFilename),
	})
	if err != nil {
		return "", err
	}
	suffix, changesFilename, err := input.Log.StageChangesPrompt("")
	if err != nil {
		return "", err
	}

	args := []string{"resume", "-f", ""}
	args = appendStageArgs(args, settings)

	options := ExecuteOptions{
		Config:            input.Config,
		BranchSet:         input.BranchSet,
		Stage:             stage,
		StageConfig:       settings,
		Args:              args,
		Branch:            input.Branch,
		Context:           input.Context,
		Log:               input.Log,
		ChangeSummaryFile: changesFilename,
		NoVerification:    input.NoVerification,
	}
	options, cleanup, err := prepareStagePrompt(options, input.Documents, changeSnapshot{}, func(documents, _ string) (string, error) {
		taskPrompt, err := renderTaskPrompt(task, documents)
		if err != nil {
			return "", err
		}
		var prompt string
		if custom != nil {
			prompt = custom.Content + "\n" + additionalSkill + taskPrompt
		} else {
			prompt, err = prompts.Render("review.txt", map[string]any{
				"Skill": string(skill), "AdditionalSkill": additionalSkill, "Task": taskPrompt,
			})
			if err != nil {
				return "", err
			}
		}
		// Later stages depend on these report files, so they are always appended.
		return prompt + reportInstructions + suffix, nil
	})
	if err != nil {
		return "", err
	}
	defer cleanup()
	_, runErr := execute(options)
	if runErr == nil && input.Log != nil {
		source, archiveErr := executionlog.StageReportPath(input.Context, input.Branch, reviewFilename)
		if archiveErr == nil {
			archiveErr = input.Log.ArchiveReview(stage, source)
		}
		if archiveErr != nil {
			fmt.Fprintf(os.Stderr, "Warning: archive %s review evidence: %v\n", stage, archiveErr)
		}
	}
	return reviewFilename, runErr
}

// ResolveTask uses a resolved task, a remote override, or the local task settings.
func ResolveTask(input TaskContext) (ResolvedTask, error) {
	if input.ResolvedTask != nil {
		return *input.ResolvedTask, nil
	}
	if input.TaskOverride != "" {
		return ResolvedTask{Text: input.TaskOverride, Override: true}, nil
	}
	task, err := readConfiguredTask(input.Config.AgentSandbox)
	return ResolvedTask{Text: task}, err
}

func taskText(input TaskContext) (string, error) {
	task, err := ResolveTask(input)
	return task.Text, err
}

func renderTaskPrompt(task, documents string) (string, error) {
	prompt, err := prompts.Render("task.txt", map[string]any{"Task": task})
	if err != nil || documents == "" {
		return prompt, err
	}
	contextPrompt, err := prompts.Render("supporting-context.txt", map[string]any{"Documents": documents})
	if err != nil {
		return "", err
	}
	return prompt + contextPrompt, nil
}

func readConfiguredTask(settings sandboxconfig.Config) (string, error) {
	run := settings.Run
	if run == nil || run.FilePrompt == nil || len(*run.FilePrompt) == 0 {
		if run != nil && run.Query != nil && strings.TrimSpace(*run.Query) != "" {
			return *run.Query, nil
		}
		return "", fmt.Errorf("read software-factory.json: agentSandbox.run.filePrompt must contain at least one path or agentSandbox.run.query must contain task text")
	}

	paths := *run.FilePrompt
	contents := make([]string, 0, len(paths))
	for i, path := range paths {
		task, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("read software-factory.json: agentSandbox.run.filePrompt[%d] %q: %w", i, path, err)
		}
		contents = append(contents, string(task))
	}
	return strings.Join(contents, "\n\n"), nil
}

func writePrompt(prompt string) (string, error) {
	file, err := os.CreateTemp("", "factory-prompt-*.txt")
	if err != nil {
		return "", fmt.Errorf("create prompt file: %w", err)
	}

	_, writeErr := file.WriteString(prompt)
	closeErr := file.Close()

	if writeErr != nil {
		os.Remove(file.Name())
		return "", fmt.Errorf("write prompt file: %w", writeErr)
	}

	if closeErr != nil {
		os.Remove(file.Name())
		return "", fmt.Errorf("close prompt file: %w", closeErr)
	}

	return file.Name(), nil
}

func appendStageArgs(args []string, settings config.StageConfig) []string {
	if settings.Agent != "" {
		args = append(args, "-a", settings.Agent)
	}
	if settings.Model != "" {
		args = append(args, "-m", settings.Model)
	}
	if settings.Effort != nil {
		args = append(args, "--effort", *settings.Effort)
	}
	return args
}

const (
	codexAPIKeyEnv  = "SOFT_FACTORY_CODEX_API_KEY"
	claudeAPIKeyEnv = "SOFT_FACTORY_CLAUDE_API_KEY"
)

func sandboxAPIKey(agent string) string {
	switch agent {
	case "codex":
		return os.Getenv(codexAPIKeyEnv)
	case "claude":
		return os.Getenv(claudeAPIKeyEnv)
	default:
		return ""
	}
}

func execute(options ExecuteOptions) (string, error) {
	ctx := options.Context
	if ctx == nil {
		ctx = context.Background()
	}
	args, effectiveAgent := sandboxArgs(options)
	if options.PromptAttachment != "" {
		args = append(args, "--file", options.PromptAttachment)
	}
	// Keep the credential out of the argument list used for execution logs.
	childArgs := args
	if key := sandboxAPIKey(effectiveAgent); key != "" {
		childArgs = append(slices.Clone(args), "--apiKey="+key)
	}
	cmd := exec.CommandContext(ctx, "agent-sandbox", childArgs...)
	cmd.Env = slices.DeleteFunc(cmd.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		switch name {
		case codexAPIKeyEnv, claudeAPIKeyEnv, config.JiraAPITokenEnv,
			config.TrelloAPIKeyEnv, config.TrelloAPITokenEnv, config.GitHubIssueTokenEnv:
			return true
		default:
			return false
		}
	})
	// Let the sandbox stop its container on interruption before forcing exit.
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 20 * time.Second
	cmd.Stdin = os.Stdin

	if options.Log != nil {
		selection, agent, model, provider := selectionDetails(options.Config, args[0], options.Stage, options.StageConfig)
		options.Log.Selection(selection.Agent, selection.Model)
		options.Log.Details(agent, model, provider)
		options.Log.Command(cmd.Path, args)
		options.Log.Prompt(options.Prompt)
	}

	var output bytes.Buffer
	var stdout io.Writer = os.Stdout
	var stderr io.Writer = os.Stderr
	if options.ReportName != "" {
		// Assign the exact same writer to both streams so os/exec shares one
		// child pipe and copy goroutine, preserving combined report ordering.
		stdout = io.MultiWriter(os.Stdout, &output)
		if options.Log != nil {
			stdout = io.MultiWriter(options.Log.Stream("combined"), stdout)
		}
		stderr = stdout
	} else if options.Log != nil {
		if !options.StderrOnly {
			stdout = io.MultiWriter(options.Log.Stream("stdout"), stdout)
		}
		stderr = io.MultiWriter(options.Log.Stream("stderr"), stderr)
	}
	cmd.Stdout, cmd.Stderr = stdout, stderr

	runErr := cmd.Run()
	if err := options.Log.ArchiveVerification(ctx, options.Branch, options.Stage); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: archive %s verification: %v\n", options.Stage, err)
	}
	if options.Log != nil && options.ChangeSummaryFile != "" {
		options.Log.RegisterStageChanges(ctx, options.Branch, options.ChangeSummaryFile)
	}
	if options.Log != nil && options.RiskResultFile != "" {
		options.Log.RegisterRiskResult(ctx, options.Branch, options.RiskResultFile)
	}
	if ctx.Err() != nil {
		runErr = errors.Join(runErr, ctx.Err())
	}
	var exitErr *exec.ExitError
	if errors.As(runErr, &exitErr) && exitErr.ExitCode() == 130 {
		runErr = errors.Join(runErr, context.Canceled)
	}
	if options.Log != nil {
		if cmd.ProcessState != nil {
			options.Log.ExitCode(cmd.ProcessState.ExitCode())
		}
	}
	if runErr != nil {
		if options.ReportName != "" {
			fmt.Fprintf(&output, "\nCommand error: %v\n", runErr)
		}
		runErr = fmt.Errorf("execute agent-sandbox: %w", runErr)
	}
	if options.ReportName == "" {
		return "", runErr
	}
	reportPath, reportErr := saveReport(options.ReportName, output.Bytes())
	if options.Log != nil && reportPath != "" {
		options.Log.Report(reportPath)
	}

	return reportPath, errors.Join(runErr, reportErr)
}

// selectionDetails reads only supported selection fields. Provider means the
// selected sandbox agent, not its underlying API backend. Do not copy the
// configuration into logs: it may also contain API keys. Selection contains
// plain names: stage overrides, then run/resume, then shared fields and defaults.
func selectionDetails(cfg config.Config, section string, stage config.Stage, override config.StageConfig) (config.StageConfig, string, string, string) {
	agent := "unavailable (no configured selection)"
	model := "unavailable (no configured model)"
	provider := "unavailable (no configured agent)"
	var agentValue, modelValue string
	agentSource, modelSource := "software-factory.json: agentSandbox.agent", "software-factory.json: agentSandbox.model"
	settings := cfg.AgentSandbox
	agentValue, modelValue = settings.Agent, settings.Model
	selected := settings.Run
	if section == "resume" {
		selected = settings.Resume
	}
	if selected != nil {
		if selected.Agent != nil {
			agentValue, agentSource = *selected.Agent, "software-factory.json: agentSandbox."+section+".agent"
		}
		if selected.Model != nil {
			modelValue, modelSource = *selected.Model, "software-factory.json: agentSandbox."+section+".model"
		}
	}
	stageSource := "software-factory.json: stages." + string(stage)
	if override.Agent != "" {
		agentValue, agentSource = override.Agent, stageSource+".agent"
	}
	if override.Model != "" {
		modelValue, modelSource = override.Model, stageSource+".model"
	}
	if agentValue != "" {
		agent = agentValue + " (configured: " + agentSource + ")"
		provider = agentValue + " (" + agentSource + ")"
	}
	if modelValue != "" {
		model = modelValue + " (configured: " + modelSource + ")"
	} else if defaultModel, err := sandboxconfig.DefaultModel(agentValue); err == nil {
		modelValue = defaultModel
		model = defaultModel
	}
	selection := config.StageConfig{Agent: agentValue, Model: modelValue}
	return selection, agent, model, provider
}

func saveReport(name string, content []byte) (string, error) {
	if err := os.MkdirAll("docs", 0755); err != nil {
		return "", fmt.Errorf("create report directory: %w", err)
	}

	timestamp := time.Now().Format("2006-01-02_15-04-05.000000000")
	filename := fmt.Sprintf("%s-%s.md", name, timestamp)
	path := filepath.Join("docs", filename)
	if err := os.WriteFile(path, content, 0600); err != nil {
		return "", fmt.Errorf("save report %q: %w", path, err)
	}

	fmt.Printf("\nReport saved: %s\n", path)

	return path, nil
}

// archiveReport copies an agent-authored file, optionally replacing a prior report
// only after the entire new report has been copied successfully.
func archiveReport(source, destination string, replace bool) error {
	info, err := os.Lstat(source)
	if err != nil {
		return fmt.Errorf("inspect report %q: %w", source, err)
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return fmt.Errorf("report %q must be a nonempty regular file", source)
	}
	in, err := os.Open(source)
	if err != nil {
		return fmt.Errorf("open report %q: %w", source, err)
	}
	defer in.Close()
	var out *os.File
	if replace {
		out, err = os.CreateTemp(filepath.Dir(destination), ".factory-report-*.tmp")
	} else {
		out, err = os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	}
	if err != nil {
		return fmt.Errorf("create archived report %q: %w", destination, err)
	}
	if replace {
		defer os.Remove(out.Name())
	}
	n, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if err := errors.Join(copyErr, closeErr); err != nil || n == 0 {
		os.Remove(out.Name())
		if err == nil {
			err = fmt.Errorf("source file became empty")
		}
		return fmt.Errorf("copy report to %q: %w", destination, err)
	}
	if replace {
		if err := os.Rename(out.Name(), destination); err != nil {
			return fmt.Errorf("replace archived report %q: %w", destination, err)
		}
	}
	return nil
}

// riskReviewEvidence lists this run's review reports and names disabled
// reviews so the classifier neither expects nor trusts older reports.
func riskReviewEvidence(reportFiles []string, disabledReviews []config.Stage) (string, error) {
	var evidence strings.Builder
	for _, filename := range reportFiles {
		fmt.Fprintf(&evidence, "- %q\n", filename)
	}
	if len(reportFiles) == 0 {
		text, err := prompts.Render("no-review-reports.txt", nil)
		if err != nil {
			return "", err
		}
		evidence.WriteString(text)
	}
	if len(disabledReviews) > 0 {
		names := make([]string, len(disabledReviews))
		for i, stage := range disabledReviews {
			names[i] = string(stage)
		}
		text, err := prompts.Render("disabled-reviews.txt", map[string]any{"Stages": strings.Join(names, ", ")})
		if err != nil {
			return "", err
		}
		evidence.WriteString(text)
	}
	return evidence.String(), nil
}

// RemoveReviewReports deletes the named review reports from this run's
// worktree, as risk classification does after reading them. Empty names are
// ignored, and failures only warn.
func RemoveReviewReports(input TaskContext, reportFiles []string) {
	for _, filename := range reportFiles {
		if filename == "" {
			continue
		}
		if input.Log.RetainReviewReport(filename) {
			continue
		}
		reportPath, err := executionlog.StageReportPath(input.Context, input.Branch, filename)
		if err == nil {
			err = os.Remove(reportPath)
		}
		if err != nil && !os.IsNotExist(err) {
			fmt.Fprintf(os.Stderr, "Warning: remove review report: %v\n", err)
		}
	}
}

// RiskClassification assesses the final changes using only the review reports
// produced by enabled reviews in this run. Empty report names are ignored.
func RiskClassification(input TaskContext, reportFiles []string, disabledReviews []config.Stage) error {
	reportFiles = slices.DeleteFunc(slices.Clone(reportFiles), func(filename string) bool { return filename == "" })
	for _, filename := range reportFiles {
		reportPath, err := executionlog.StageReportPath(input.Context, input.Branch, filename)
		if err != nil {
			return fmt.Errorf("locate review report: %w", err)
		}
		defer func(path string) {
			if input.Log.RetainReviewReport(filepath.Base(path)) {
				return
			}
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				fmt.Fprintf(os.Stderr, "Warning: remove review report: %v\n", err)
			}
		}(reportPath)
	}

	skill, err := skills.ReadFile("risk-classification/SKILL.md")
	if err != nil {
		return fmt.Errorf("read risk-classification skill: %w", err)
	}

	task, err := taskText(input)
	if err != nil {
		return err
	}

	additionalSkill, err := customSkillPrompt(input.CustomSkills.RiskClassification, false)
	if err != nil {
		return err
	}
	reviewEvidence, err := riskReviewEvidence(reportFiles, disabledReviews)
	if err != nil {
		return err
	}
	if input.Config.Stages.SecurityReview.SaveFindings && !input.Config.StageDisabled(config.StageSecurityReview) {
		reviewEvidence += "\nSecurity review uses saveFindings: findings and suggested fixes were intentionally left unapplied. Do not describe them as fixed.\n"
	}
	suffix, resultFilename, err := input.Log.RiskResultPrompt("")
	if err != nil {
		return err
	}

	args := []string{"resume", "--push=false", "--pr=false", "-f", ""}
	args = appendStageArgs(args, input.Config.Stages.RiskClassification)

	options := ExecuteOptions{
		Config:         input.Config,
		BranchSet:      input.BranchSet,
		Stage:          config.StageRiskClassification,
		StageConfig:    input.Config.Stages.RiskClassification,
		Args:           args,
		Branch:         input.Branch,
		Context:        input.Context,
		Log:            input.Log,
		RiskResultFile: resultFilename,
		NoVerification: input.NoVerification,
	}
	if input.Log == nil {
		options.ReportName = string(config.StageRiskClassification)
	}
	options, cleanup, err := prepareStagePrompt(options, input.Documents, changeSnapshot{}, func(documents, _ string) (string, error) {
		taskPrompt, err := renderTaskPrompt(task, documents)
		if err != nil {
			return "", err
		}
		prompt, err := prompts.Render("risk-classification.txt", map[string]any{
			"ReportDirectory": executionlog.ContainerReportPath(""),
			"Skill":           string(skill), "AdditionalSkill": additionalSkill,
			"Task": taskPrompt, "ReviewEvidence": reviewEvidence,
		})
		if err != nil {
			return "", err
		}
		return prompt + suffix, nil
	})
	if err != nil {
		return err
	}
	defer cleanup()
	_, err = execute(options)

	return err
}
