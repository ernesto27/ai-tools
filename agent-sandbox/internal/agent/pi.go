package agent

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/ernesto27/ai-tools/agent-sandbox/internal/docker"
)

// pi runs the pi coding agent.
//
// HOME is a tmpfs: it lives only in RAM and keeps everything the agent runs
// (npm, caches) out of a HOME that Docker would leave unwritable.
//
// PI_OFFLINE=1 skips the version check at startup and the package update, which
// would need git (not in the image) and would write into the mount.
type pi struct{}

var piAPIKeyEnv = map[string]string{
	"openai":     "OPENAI_API_KEY",
	"anthropic":  "ANTHROPIC_API_KEY",
	"openrouter": "OPENROUTER_API_KEY",
}

func (pi) Name() string         { return "pi" }
func (pi) Binary() string       { return "pi" }
func (pi) Package() string      { return "@earendil-works/pi-coding-agent" }
func (pi) BuildArg() string     { return "PI_VERSION" }
func (pi) DefaultModel() string { return "" }
func (pi) SupportsImages() bool { return true }

func (p pi) Container(home string) (docker.RunOptions, error) {
	agentDir := filepath.Join(home, ".pi", "agent")
	if err := requireDir(agentDir, p.Name()); err != nil {
		return docker.RunOptions{}, err
	}

	return docker.RunOptions{
		Env: []string{"HOME=/pi-home", "PI_CODING_AGENT_DIR=/pi-agent", "PI_OFFLINE=1"},
		Tmpfs: []docker.Tmpfs{
			{Path: "/pi-home", Options: "rw,exec,mode=1777"},
		},
		Mounts: []docker.Mount{
			{Host: agentDir, Container: "/pi-agent"},
		},
	}, nil
}

func (pi) APIKeyContainer(key, model string) (docker.RunOptions, error) {
	provider, modelID, ok := strings.Cut(model, "/")
	if !ok || provider == "" || strings.TrimSpace(modelID) == "" {
		return docker.RunOptions{}, errors.New("pi with apiKey requires a model in provider/model format")
	}

	envName, ok := piAPIKeyEnv[provider]
	if !ok {
		return docker.RunOptions{}, fmt.Errorf("pi API-key authentication is unsupported for provider %q", provider)
	}

	return docker.RunOptions{
		Env: []string{
			"HOME=/pi-home",
			"PI_CODING_AGENT_DIR=/pi-home/.pi/agent",
			"PI_OFFLINE=1",
			envName + "=" + key,
		},
		Tmpfs: []docker.Tmpfs{{Path: "/pi-home", Options: "rw,exec,mode=1777"}},
	}, nil
}

func (p pi) APIKeyArgs(model, effort, prompt string, images []string) []string {
	return p.Args(model, effort, prompt, images)
}

func (pi) Args(model, effort, prompt string, images []string) []string {
	args := []string{"--mode", "json", "--thinking", effort}
	if model != "" {
		args = append(args, "--model", model)
	}
	if len(images) > 0 {
		args = append(args, "--")
		for _, image := range images {
			args = append(args, "@"+image)
		}
	}
	return append(args, prompt)
}
