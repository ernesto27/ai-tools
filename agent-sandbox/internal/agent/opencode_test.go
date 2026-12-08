package agent

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ernesto27/ai-tools/agent-sandbox/internal/docker"
)

func TestOpencodePackage(t *testing.T) {
	require.Equal(t, "@opencode/cli", opencode{}.Package())
}

func TestOpencodeArgs(t *testing.T) {
	base := []string{"run", "--auto", "--standalone", "--format", "json", "--thinking"}
	for _, tc := range []struct {
		name, model, effort string
		images              []string
		want                []string
	}{
		{"configured model", "", "high", nil, append(base[:len(base):len(base)], "inspect")},
		{"selected model with effort", "deepseek/deepseek-v4-pro", "high", nil, append(base[:len(base):len(base)],
			"--model", "deepseek/deepseek-v4-pro#high", "inspect")},
		{"selected model without effort", "deepseek/deepseek-v4-pro", "", nil, append(base[:len(base):len(base)],
			"--model", "deepseek/deepseek-v4-pro", "inspect")},
		{"model with explicit variant", "deepseek/deepseek-v4-pro#max", "high", nil, append(base[:len(base):len(base)],
			"--model", "deepseek/deepseek-v4-pro#max", "inspect")},
		{"ordered image attachments", "anthropic/claude-opus-5-5", "high",
			[]string{"/agent-sandbox-images/1.png", "/agent-sandbox-images/2.jpg"}, append(base[:len(base):len(base)],
				"--model", "anthropic/claude-opus-5-5#high",
				"--file", "/agent-sandbox-images/1.png", "--file", "/agent-sandbox-images/2.jpg", "inspect")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, opencode{}.Args(tc.model, tc.effort, "inspect", tc.images))
		})
	}
}

func TestOpencodeAPIKeyContainer(t *testing.T) {
	for _, tc := range []struct{ model, env string }{
		{"deepseek/deepseek-v4-pro", "DEEPSEEK_API_KEY"},
		{"openrouter/deepseek/deepseek-v4-flash", "OPENROUTER_API_KEY"},
		{"openai/gpt-6.1-sol", "OPENAI_API_KEY"},
		{"anthropic/claude-opus-5-5", "ANTHROPIC_API_KEY"},
		{"opencode/deepseek-v4.1-flash-free", "OPENCODE_API_KEY"},
	} {
		t.Run(tc.model, func(t *testing.T) {
			got, err := opencode{}.APIKeyContainer("test-key", tc.model)
			require.NoError(t, err)
			require.Equal(t, []string{"HOME=/opencode-home", "OPENCODE_DB=/tmp/opencode.db", tc.env + "=test-key"}, got.Env)
			require.Equal(t, []docker.Tmpfs{{Path: "/opencode-home", Options: "rw,exec,mode=1777"}}, got.Tmpfs)
			require.Empty(t, got.Mounts)
		})
	}
}

func TestOpencodeAPIKeyContainerRejectsModels(t *testing.T) {
	const missing = "opencode with apiKey requires a model in provider/model format"
	for _, tc := range []struct{ name, model, want string }{
		{"empty", "", missing},
		{"no provider", "deepseek-v4-pro", missing},
		{"empty provider", "/deepseek-v4-pro", missing},
		{"empty model", "deepseek/ ", missing},
		{"unmapped provider", "ollama-cloud/deepseek-v4-pro",
			`opencode API-key authentication is unsupported for provider "ollama-cloud"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := opencode{}.APIKeyContainer("test-key", tc.model)
			require.EqualError(t, err, tc.want)
		})
	}
}

func TestOpencodeAPIKeyArgsMatchHostArgs(t *testing.T) {
	model, effort := "deepseek/deepseek-v4-pro", "high"
	images := []string{"/agent-sandbox-images/1.png"}
	require.Equal(t, opencode{}.Args(model, effort, "inspect", images), opencode{}.APIKeyArgs(model, effort, "inspect", images))
}
