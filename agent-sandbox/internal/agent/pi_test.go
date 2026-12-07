package agent

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPiArgs(t *testing.T) {
	for _, tc := range []struct {
		name, model string
		images      []string
		want        []string
	}{
		{"configured model", "", nil, []string{"--mode", "json", "--thinking", "low", "inspect"}},
		{"selected model", "openai-codex/gpt-6-luna", nil, []string{
			"--mode", "json", "--thinking", "low", "--model", "openai-codex/gpt-6-luna", "inspect",
		}},
		{
			name:   "ordered image attachments",
			model:  "openai-codex/gpt-6-luna",
			images: []string{"/agent-sandbox-images/1.png", "/agent-sandbox-images/2.jpg"},
			want: []string{
				"--mode", "json", "--thinking", "low", "--model", "openai-codex/gpt-6-luna",
				"--", "@/agent-sandbox-images/1.png", "@/agent-sandbox-images/2.jpg", "inspect",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, pi{}.Args(tc.model, "low", "inspect", tc.images))
		})
	}
}
