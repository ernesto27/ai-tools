package sandbox

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewPreviewOptions(t *testing.T) {
	for _, tt := range []struct {
		name, branch string
	}{
		{name: "omit generated branch"},
		{name: "keep supplied branch", branch: "feature"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			input := Options{
				AgentName:     "codex",
				Branch:        tt.branch,
				Prompt:        "inspect the project",
				CommitMessage: "Finish the task",
				PR:            true,
			}
			preview, err := NewPreviewOptions(input)
			require.NoError(t, err)
			require.Equal(t, tt.branch, preview.Branch)

			normal, err := NewOptions(input)
			require.NoError(t, err)
			require.NotEmpty(t, normal.Branch)
			normal.Branch = tt.branch
			require.Equal(t, normal, preview)
		})
	}
}
