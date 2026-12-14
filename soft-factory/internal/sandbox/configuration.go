package sandbox

import (
	"strconv"
	"strings"

	sandboxconfig "github.com/ernesto27/ai-tools/agent-sandbox/config"

	"soft-factory/internal/config"
)

// Agent Sandbox omits automatic verification instructions with this flag;
// Factory exposes the same flag on workflow commands.
const NoVerificationFlag = "--no-verification"

// sandboxArgs returns the merged arguments and the agent selected by Factory.
func sandboxArgs(options ExecuteOptions) ([]string, string) {
	shared := options.Config.AgentSandbox
	section := shared.Run
	if options.Args[0] == "resume" {
		section = shared.Resume
	}
	if section == nil {
		section = &sandboxconfig.Section{}
	}
	agent := shared.Agent
	if section.Agent != nil {
		agent = *section.Agent
	}

	overridden := make(map[string]bool)
	aliases := map[string]string{"-a": "agent", "-m": "model", "-f": "filePrompt"}
	for i := 1; i < len(options.Args); i++ {
		flag, value, inline := strings.Cut(options.Args[i], "=")
		name := strings.TrimPrefix(flag, "--")
		if alias, ok := aliases[flag]; ok {
			name = alias
		}
		if name == "agent" {
			agent = value
			if !inline && i+1 < len(options.Args) {
				agent = options.Args[i+1]
			}
		}
		overridden[name] = true
		if !inline {
			i++
		}
	}
	if overridden["filePrompt"] || overridden["query"] {
		overridden["filePrompt"], overridden["query"] = true, true
	}

	args := append([]string(nil), options.Args...)
	addString := func(name, value string, override *string) {
		if overridden[name] || (override == nil && value == "") {
			return
		}
		if override != nil {
			value = *override
		}
		args = append(args, "--"+name, value)
	}
	addBool := func(name string, value bool, override *bool) bool {
		if overridden[name] || (override == nil && !value) {
			return false
		}
		if override != nil {
			value = *override
		}
		args = append(args, "--"+name+"="+strconv.FormatBool(value))
		return value
	}
	addList := func(name string, values []string, override *[]string) {
		if overridden[name] {
			return
		}
		if override != nil {
			values = *override
		}
		for _, value := range values {
			args = append(args, "--"+name, value)
		}
	}

	branch := section.Branch
	if options.BranchSet || options.Branch != "" {
		branch = &options.Branch
	}
	addString("agent", shared.Agent, section.Agent)
	addString("model", shared.Model, section.Model)
	addString("effort", shared.Effort, section.Effort)
	addString("baseImage", shared.BaseImage, section.BaseImage)
	addString("branch", shared.Branch, branch)
	addBool("push", shared.Push, section.Push)
	configuredPR := addBool("pr", shared.PR, section.PR)
	if options.Args[0] == "resume" && options.Stage == config.StageImplementation && configuredPR {
		args = append(args, "--pr-ensure")
	}
	addBool("hn", shared.HostNetwork, section.HostNetwork)
	addList("file", shared.File, section.File)
	addString("query", "", section.Query)
	addList("filePrompt", nil, section.FilePrompt)
	addString("commitMessage", "", section.CommitMessage)
	addList("image", nil, section.Image)
	if options.Args[0] == "run" {
		addList("reviewers", section.Reviewers, nil)
	}
	if options.NoVerification {
		args = append(args, NoVerificationFlag)
	}
	if options.Stage == config.StageSecurityReview && options.Config.Stages.SecurityReview.SaveFindings {
		// In the pinned sandbox, FullPrompt requests commits when PR OR Push
		// is true. With both false it explicitly forbids staging and commits;
		// publishResult also skips publication. Override at the final boundary.
		args = append(args, "--push=false", "--pr=false")
	}
	return args, agent
}
