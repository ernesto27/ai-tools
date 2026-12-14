package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	sandboxconfig "github.com/ernesto27/ai-tools/agent-sandbox/config"
	"github.com/joho/godotenv"

	"soft-factory/internal/config"
	"soft-factory/internal/executionlog"
	"soft-factory/internal/github"
	"soft-factory/internal/sandbox"
	"soft-factory/internal/taskcontext"
	"soft-factory/internal/tasksource"
	"soft-factory/internal/tasksource/githubissue"
	"soft-factory/internal/tasksource/jira"
	"soft-factory/internal/tasksource/trello"
)

// version is set to the release tag when building a release binary.
var version = "dev"

const factoryConfigFile = "software-factory.json"

// reportDetachedStartup is set when this process is a detached child; commands
// other than workflows call it once they are past startup validation.
var reportDetachedStartup func(error)

func main() {
	report := startupReporter()
	started := false
	if report != nil {
		send := report
		report = func(err error) {
			started = started || err == nil
			send(err)
		}
	}
	reportDetachedStartup = report
	err := newRootCmd(func(opts workflowOptions) error {
		opts.reportStartup = report
		return runWorkflow(opts)
	}).Execute()
	if err != nil {
		if report != nil {
			report(err)
		}
		// The detached parent prints startup failures; a refused child must not
		// write them into output it shares with a running process.
		if report == nil || started {
			fmt.Fprintln(os.Stderr, "Error:", err)
		}
		os.Exit(1)
	}
}

// workflowOptions holds the parsed command-line inputs for one workflow run.
type workflowOptions struct {
	JiraURL        string
	TrelloURL      string
	GitHubIssueURL string
	TaskFile       string
	Images         []string
	ConfigPath     string
	Continue       bool
	ResumePath     string
	StartStage     config.Stage
	// Stage, when set, runs only this stage; Project is the directory to work from.
	Stage          config.Stage
	Project        string
	Branch         string
	NoVerification bool

	reportStartup func(error)
}

func runWorkflow(opts workflowOptions) error {
	if opts.Project != "" {
		// Configuration, .env, skills, documents, and logs all resolve from the project directory.
		if err := os.Chdir(opts.Project); err != nil {
			return fmt.Errorf("change to project directory: %w", err)
		}
	}
	if err := loadEnvironment(); err != nil {
		return err
	}

	configPath := opts.ConfigPath
	if configPath == "" {
		configPath = factoryConfigFile
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	if opts.TaskFile != "" {
		if cfg.AgentSandbox.Run == nil {
			cfg.AgentSandbox.Run = &sandboxconfig.Section{}
		}
		paths := []string{opts.TaskFile}
		cfg.AgentSandbox.Run.FilePrompt = &paths
	}

	if opts.Stage != "" {
		// An explicitly selected stage runs even when configuration disables it.
		enableStage(&cfg, opts.Stage)
	}

	shouldRun := func(stage config.Stage) bool {
		if opts.Stage != "" {
			return stage == opts.Stage
		}
		return opts.StartStage == "" || slices.Index(config.Stages, stage) >= slices.Index(config.Stages, opts.StartStage)
	}

	var loadedSkills sandbox.ProjectSkills

	entries := []struct {
		stage  config.Stage
		name   string
		target **sandbox.ProjectSkill
	}{
		{stage: config.StageImplementation, name: cfg.Stages.Implementation.CustomSkill, target: &loadedSkills.Implementation},
		{stage: config.StageCodeReview, name: cfg.Stages.CodeReview.CustomSkill, target: &loadedSkills.CodeReview},
		{stage: config.StageSecurityReview, name: cfg.Stages.SecurityReview.CustomSkill, target: &loadedSkills.SecurityReview},
		{stage: config.StageRiskClassification, name: cfg.Stages.RiskClassification.CustomSkill, target: &loadedSkills.RiskClassification},
		{stage: config.StageReviewChanges, name: cfg.Stages.ReviewChanges.CustomSkill, target: &loadedSkills.ReviewChanges},
	}

	for _, entry := range entries {
		// Disabled stages never read their skill files.
		if entry.name == "" || cfg.StageDisabled(entry.stage) || !shouldRun(entry.stage) {
			continue
		}

		skill, err := sandbox.LoadProjectSkill(
			filepath.Dir(factoryConfigFile),
			entry.name,
		)
		if err != nil {
			return fmt.Errorf("stages.%s.customSkill: %w", entry.stage, err)
		}

		*entry.target = skill
	}

	// loadPrompt skips stages that will not run and reports active overrides.
	loadPrompt := func(stage config.Stage, file string) (*sandbox.CustomPrompt, error) {
		if cfg.StageDisabled(stage) || !shouldRun(stage) {
			return nil, nil
		}
		prompt, err := sandbox.LoadCustomPrompt(filepath.Dir(factoryConfigFile), file)
		if err != nil {
			return nil, err
		}
		if prompt != nil {
			fmt.Printf("%s: using custom prompt %s\n", stage, prompt.Path)
		}
		return prompt, nil
	}

	var loadedPrompts sandbox.CustomPrompts
	loadedPrompts.CodeReview, err = loadPrompt(config.StageCodeReview, sandbox.CodeReviewPromptFile)
	if err != nil {
		return err
	}
	loadedPrompts.SecurityReview, err = loadPrompt(config.StageSecurityReview, sandbox.SecurityReviewPromptFile)
	if err != nil {
		return err
	}
	loadedPrompts.ReviewChanges, err = loadPrompt(config.StageReviewChanges, sandbox.ReviewChangesPromptFile)
	if err != nil {
		return err
	}

	if err := installAgentSandbox(context.Background()); err != nil {
		return err
	}

	branch, branchSet := workflowBranch(cfg, opts)
	if opts.TaskFile != "" && !opts.Continue {
		branch = fmt.Sprintf("scheduled-task-%s-%s",
			time.Now().UTC().Format("20060102-150405"),
			strings.ToLower(rand.Text()),
		)
		branchSet = true
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var runLog *executionlog.Run
	command := executionlog.CommandRun
	if opts.Continue {
		command = executionlog.CommandContinue
	}
	planned := plannedStages(cfg)
	if opts.Stage != "" {
		command = executionlog.CommandStage
		planned = []config.Stage{opts.Stage}
	}
	if opts.ResumePath != "" {
		runLog, err = executionlog.OpenRun(opts.ResumePath, branch, planned)
	} else {
		runLog, err = executionlog.NewRun(branch, command, planned)
	}
	if err != nil {
		if opts.ResumePath != "" {
			return fmt.Errorf("open recovery logs: %w", err)
		}
		if opts.reportStartup != nil {
			return fmt.Errorf("open execution logs: %w", err)
		}
		fmt.Fprintf(os.Stderr, "Warning: execution logging unavailable: %v; continuing execution.\n", err)
	} else {
		fmt.Printf("Execution logs: %s\n", runLog.Path())
		active, err := executionlog.TrackActive(runLog.Path(), branch)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: track active workflow: %v\n", err)
		} else {
			defer active.Close()
		}
	}

	// Preserve existing startup timing for other sources and recovery. GitHub
	// issue launches acknowledge readiness only after resolving their remote task.
	reportStartup := opts.reportStartup
	if opts.GitHubIssueURL == "" && reportStartup != nil {
		reportStartup(nil)
		reportStartup = nil
	}

	workflowErr := func() error {
		saved, err := executionlog.NewRunInputs(opts.ResumePath)
		if err != nil {
			return err
		}

		input := sandbox.TaskContext{
			CustomSkills:   loadedSkills,
			CustomPrompts:  loadedPrompts,
			Context:        ctx,
			Log:            runLog,
			Branch:         branch,
			BranchSet:      branchSet,
			Continue:       opts.Continue,
			Config:         cfg,
			NoVerification: opts.NoVerification,
		}

		images := opts.Images
		if saved != nil {
			fmt.Printf("Using saved run inputs: %s\n", filepath.Join(opts.ResumePath, executionlog.RunInputsFilename))
			input.ResolvedTask = &sandbox.ResolvedTask{Text: saved.Task, Override: saved.Override}
			input.NoVerification = input.NoVerification || saved.NoVerification
			images = saved.Images
			if shouldRun(config.StageImplementation) && !cfg.StageDisabled(config.StageImplementation) {
				for _, path := range images {
					if _, err := os.Stat(path); err != nil {
						return fmt.Errorf("check saved implementation image %q: %w", path, err)
					}
				}
			}
		} else {
			source, sourceURL := selectTaskSource(opts)
			if source != nil {
				task, err := source.LoadTask(ctx, sourceURL)
				if err != nil {
					return err
				}
				input.TaskOverride = task
			}
			if opts.ResumePath == "" && runLog != nil && len(planned) != 0 {
				task, err := sandbox.ResolveTask(input)
				if err != nil {
					return err
				}
				if err := saveWorkflowInputs(runLog, cfg, task, opts); err != nil {
					return err
				}
				input.ResolvedTask = &task
			}
		}

		// The GitHub issue task is resolved and saved before acknowledging startup.
		if reportStartup != nil {
			reportStartup(nil)
		}

		documents, err := taskcontext.Build(ctx, cfg, filepath.Dir(factoryConfigFile))
		if err != nil {
			return err
		}
		input.Documents = documents

		if shouldRun(config.StageImplementation) {
			if err := runStage(input, cfg, config.StageImplementation, "Starting implementation...", func() error {
				implementation := input
				if saved != nil || len(images) != 0 {
					implementation.Config = withImplementationImages(cfg, opts.Continue, images, saved != nil)
				}
				return sandbox.Run(implementation)
			}); err != nil {
				return err
			}
		}

		// Reviews may come from this attempt or an earlier successful stage.
		var reports []string
		var disabledReviews []config.Stage
		reviews := []struct {
			stage   config.Stage
			message string
			review  func(sandbox.TaskContext) (string, error)
		}{
			{config.StageCodeReview, "\nStarting code review and corrections...", sandbox.Review},
			{config.StageSecurityReview, "\nStarting security review and corrections...", sandbox.SecurityReview},
		}
		for _, review := range reviews {
			if review.stage == config.StageSecurityReview && cfg.Stages.SecurityReview.SaveFindings {
				review.message = "\nStarting security review (save findings; no corrections)..."
			}
			if cfg.StageDisabled(review.stage) {
				disabledReviews = append(disabledReviews, review.stage)
			}
			if !shouldRun(review.stage) {
				// A single-stage run uses only reports produced in this invocation.
				if opts.Stage == "" && !cfg.StageDisabled(review.stage) && shouldRun(config.StageRiskClassification) && !cfg.StageDisabled(config.StageRiskClassification) {
					filename := ".soft-factory-stage-changes-" + rand.Text() + "-review.txt"
					worktree, err := executionlog.WorktreeForBranch(ctx, branch)
					if err != nil {
						return err
					}
					if err := runLog.RestoreReview(opts.ResumePath, review.stage, filepath.Join(worktree, filename)); err != nil {
						return fmt.Errorf("restore %s evidence: %w", review.stage, err)
					}
					reports = append(reports, filename)
				}
				continue
			}
			if err := runStage(input, cfg, review.stage, review.message, func() error {
				report, err := review.review(input)
				reports = append(reports, report)
				return err
			}); err != nil {
				return err
			}
		}

		if shouldRun(config.StageRiskClassification) {
			if err := runStage(input, cfg, config.StageRiskClassification, "\nStarting risk classification...", func() error {
				return sandbox.RiskClassification(input, reports, disabledReviews)
			}); err != nil {
				return err
			}
		}
		if cfg.StageDisabled(config.StageRiskClassification) {
			// Risk classification normally removes this run's review reports.
			sandbox.RemoveReviewReports(input, reports)
		}
		if !shouldRun(config.StageReviewChanges) {
			return nil
		}
		if err := input.Context.Err(); err != nil {
			return err
		}
		if cfg.StageDisabled(config.StageReviewChanges) {
			skipStage(input, config.StageReviewChanges)
			return nil
		}
		if err := runStage(input, cfg, config.StageReviewChanges, "\nStarting final change walkthrough...", func() error {
			return sandbox.ReviewChanges(input)
		}); err != nil {
			if input.Context.Err() != nil || opts.ResumePath != "" || opts.Stage != "" {
				return err
			}
			fmt.Fprintf(os.Stderr, "Warning: final change walkthrough unavailable: %v; continuing execution.\n", err)
		}

		return nil
	}()

	if runLog != nil {
		runLog.Finish(workflowErr)
	}
	if workflowErr != nil {
		return workflowErr
	}
	if runLog == nil {
		return nil
	}

	var criticalSection string
	if len(cfg.Critical.Files) > 0 || len(cfg.Critical.Folders) > 0 {
		files, err := sandbox.CriticalChanges(ctx, branch, cfg.Critical)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: check critical files: %v\n", err)
		}
		criticalSection = sandbox.CriticalSection(files)
	}

	repository, err := github.RepositoryFromOrigin(ctx)
	if err == nil {
		err = github.AppendPRSummary(ctx, repository, branch, runLog.Summary(), criticalSection)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr,
			"Warning: append PR execution summary: %v\n", err)
	}
	return nil
}

func saveWorkflowInputs(runLog *executionlog.Run, cfg config.Config, task sandbox.ResolvedTask, opts workflowOptions) error {
	images := make([]string, 0, len(opts.Images))
	for _, path := range opts.Images {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return fmt.Errorf("resolve implementation image %q: %w", path, err)
		}
		images = append(images, absolute)
	}
	var reviewers []string
	if run := cfg.AgentSandbox.Run; run != nil {
		reviewers = run.Reviewers
	}
	inputs := executionlog.RunInputs{
		Task: task.Text, Override: task.Override, Images: images,
		Reviewers: reviewers, NoVerification: opts.NoVerification,
	}
	return inputs.Save(runLog.Path())
}

func withImplementationImages(cfg config.Config, continuing bool, paths []string, replace bool) config.Config {
	section := &cfg.AgentSandbox.Run
	if continuing {
		section = &cfg.AgentSandbox.Resume
	}
	var copySection sandboxconfig.Section
	var configured []string
	if *section != nil {
		copySection = **section
		if !replace && copySection.Image != nil {
			configured = *copySection.Image
		}
	}
	images := slices.Concat(configured, paths)
	copySection.Image = &images
	*section = &copySection
	return cfg
}

// workflowBranch selects one branch for every stage and report in this run.
func workflowBranch(cfg config.Config, opts workflowOptions) (string, bool) {
	if opts.Branch != "" {
		return opts.Branch, true
	}
	settings := cfg.AgentSandbox
	section := settings.Resume
	if !opts.Continue {
		section = settings.Run
	}
	if section != nil && section.Branch != nil {
		return *section.Branch, true
	}
	return settings.Branch, settings.Branch != ""
}

// enableStage clears the configuration disable flag for one stage.
func enableStage(cfg *config.Config, stage config.Stage) {
	switch stage {
	case config.StageImplementation:
		cfg.Stages.Implementation.Disabled = false
	case config.StageCodeReview:
		cfg.Stages.CodeReview.Disabled = false
	case config.StageSecurityReview:
		cfg.Stages.SecurityReview.Disabled = false
	case config.StageRiskClassification:
		cfg.Stages.RiskClassification.Disabled = false
	case config.StageReviewChanges:
		cfg.Stages.ReviewChanges.Disabled = false
	}
}

// plannedStages lists enabled stage identifiers in pipeline order.
func plannedStages(cfg config.Config) []config.Stage {
	var stages []config.Stage
	for _, stage := range config.Stages {
		if !cfg.StageDisabled(stage) {
			stages = append(stages, stage)
		}
	}
	return stages
}

// runStage executes an enabled stage; disabled stages skip execute.
func runStage(input sandbox.TaskContext, cfg config.Config, stage config.Stage, message string, execute func() error) error {
	if err := input.Context.Err(); err != nil {
		return err
	}
	if cfg.StageDisabled(stage) {
		skipStage(input, stage)
		return nil
	}
	if input.Log != nil {
		input.Log.StartStage(stage)
		input.Log.Message(message)
	}
	fmt.Println(message)

	started := time.Now()
	err := execute()
	elapsed := time.Since(started)

	if input.Context.Err() != nil {
		err = errors.Join(err, input.Context.Err())
	}
	if input.Log != nil {
		input.Log.FinishStage(err)

		if logErr := input.Log.RecordStageResult(stage, elapsed, err); logErr != nil {
			fmt.Fprintf(os.Stderr, "Warning: save stage summary: %v\n", logErr)
		}
	}
	return err
}

// skipStage reports a disabled stage without recording it as executed.
func skipStage(input sandbox.TaskContext, stage config.Stage) {
	message := "Skipping disabled stage: " + string(stage)
	fmt.Println("\n" + message)
	if input.Log != nil {
		if err := input.Log.RecordSkippedStage(stage); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: save skipped stage: %v\n", err)
		}
	}
}

func loadEnvironment() error {
	if err := godotenv.Load(".env"); err != nil && !errors.Is(err, os.ErrNotExist) {
		// Dotenv syntax errors can quote secret values. Keep diagnostics generic.
		return fmt.Errorf("load .env: check the file's syntax and permissions")
	}
	return nil
}

func selectTaskSource(opts workflowOptions) (tasksource.Source, string) {
	if opts.GitHubIssueURL != "" {
		return githubissue.NewSource(os.Getenv(config.GitHubIssueTokenEnv)), opts.GitHubIssueURL
	}
	if opts.JiraURL != "" {
		return jira.NewSource(os.Getenv(config.JiraEmailEnv), os.Getenv(config.JiraAPITokenEnv)), opts.JiraURL
	}
	if opts.TrelloURL != "" {
		source := trello.NewSource(os.Getenv(config.TrelloAPIKeyEnv), os.Getenv(config.TrelloAPITokenEnv))
		return source, opts.TrelloURL
	}
	return nil, ""
}

func installAgentSandbox(ctx context.Context) error {
	_, err := exec.LookPath("agent-sandbox")
	if err != nil {
		fmt.Fprint(os.Stderr, "agent-sandbox is missing. Download and install it? [y/N]: ")
		input := bufio.NewScanner(os.Stdin)
		input.Scan()
		if err := input.Err(); err != nil {
			return fmt.Errorf("read installation confirmation: %w", err)
		}
		answer := strings.ToLower(strings.TrimSpace(input.Text()))
		if answer != "y" && answer != "yes" {
			return fmt.Errorf("agent-sandbox installation declined")
		}

		cmd := exec.CommandContext(ctx, "bash", "-o", "pipefail", "-c",
			"curl -fsSL https://raw.githubusercontent.com/ernesto27/ai-tools/master/agent-sandbox/install.sh | bash",
		)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr

		if err := cmd.Run(); err != nil {
			return fmt.Errorf("install agent-sandbox: %w", err)
		}
		return nil
	}

	return nil

}
