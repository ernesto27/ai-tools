package agent

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/ernesto27/ai-tools/agent-sandbox/internal/docker"
)

// opencode runs opencode. It writes inside $HOME (~/.cache) and Docker creates
// the parent directories of a mount as root, so HOME is a tmpfs: a writable
// home that lives only in RAM. Version 2.x ships as @opencode/cli; the
// opencode-ai package stays on the 1.x line.
type opencode struct{}

// opencodeAPIKeyEnv maps a model's provider to the variable opencode reads
// its key from, so a keyed run needs no auth.json from the host.
var opencodeAPIKeyEnv = map[string]string{
	"deepseek":   "DEEPSEEK_API_KEY",
	"openrouter": "OPENROUTER_API_KEY",
	"openai":     "OPENAI_API_KEY",
	"anthropic":  "ANTHROPIC_API_KEY",
	"opencode":   "OPENCODE_API_KEY",
}

func (opencode) Name() string         { return "opencode" }
func (opencode) Binary() string       { return "opencode" }
func (opencode) Package() string      { return "@opencode/cli" }
func (opencode) BuildArg() string     { return "OPENCODE_VERSION" }
func (opencode) DefaultModel() string { return "" }
func (opencode) SupportsImages() bool { return true }

func (o opencode) Container(home string) (docker.RunOptions, error) {
	config := filepath.Join(home, ".config", "opencode")
	data := filepath.Join(home, ".local", "share", "opencode")
	state := filepath.Join(home, ".local", "state", "opencode")

	for _, dir := range []string{config, data, state} {
		if err := requireDir(dir, o.Name()); err != nil {
			return docker.RunOptions{}, err
		}
	}

	return docker.RunOptions{
		Env: []string{"HOME=/opencode-home", "OPENCODE_DB=/tmp/opencode.db"},
		Tmpfs: []docker.Tmpfs{
			{Path: "/opencode-home", Options: "rw,exec,mode=1777"},
		},
		Mounts: []docker.Mount{
			{Host: config, Container: "/opencode-home/.config/opencode"},
			{Host: data, Container: "/opencode-home/.local/share/opencode"},
			{Host: state, Container: "/opencode-home/.local/state/opencode"},
		},
	}, nil
}

// APIKeyContainer mounts nothing from the host. opencode creates its config,
// data and state directories under the temporary HOME, so the key and the
// session disappear with the container.
func (opencode) APIKeyContainer(key, model string) (docker.RunOptions, error) {
	provider, modelID, ok := strings.Cut(model, "/")
	if !ok || provider == "" || strings.TrimSpace(modelID) == "" {
		return docker.RunOptions{}, errors.New("opencode with apiKey requires a model in provider/model format")
	}

	envName, ok := opencodeAPIKeyEnv[provider]
	if !ok {
		return docker.RunOptions{}, fmt.Errorf("opencode API-key authentication is unsupported for provider %q", provider)
	}

	return docker.RunOptions{
		Env: []string{
			"HOME=/opencode-home",
			"OPENCODE_DB=/tmp/opencode.db",
			envName + "=" + key,
		},
		Tmpfs: []docker.Tmpfs{{Path: "/opencode-home", Options: "rw,exec,mode=1777"}},
	}, nil
}

func (o opencode) APIKeyArgs(model, effort, prompt string, images []string) []string {
	return o.Args(model, effort, prompt, images)
}

// opencode 2.x removed --variant: the effort becomes the model's #variant
// suffix, so it applies only when a model is selected. --standalone keeps the
// container from registering a background service in the mounted host state
// directory (service.json). --thinking emits reasoning events for the feed.
// Images arrive as read-only paths under /agent-sandbox-images; opencode
// attaches each --file to the initial message in order.
func (opencode) Args(model, effort, prompt string, images []string) []string {
	args := []string{"run", "--auto", "--standalone", "--format", "json", "--thinking"}
	if model != "" {
		if effort != "" && !strings.Contains(model, "#") {
			model += "#" + effort
		}
		args = append(args, "--model", model)
	}
	for _, image := range images {
		args = append(args, "--file", image)
	}
	return append(args, prompt)
}
