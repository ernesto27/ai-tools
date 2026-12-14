package main

import (
	"bytes"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDryRunPreviewsConfiguredWorkflow(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PATH", "")
	t.Setenv("SOFT_FACTORY_CODEX_API_KEY", "do-not-print-this")
	require.NoError(t, os.WriteFile("preview.json", []byte(`{
		"documents":["context.md"],
		"agentSandbox":{"agent":"codex","run":{"branch":"feature","filePrompt":["task.txt"],"pr":true,"reviewers":["reviewer"]},"resume":{"push":true}},
		"stages":{"codeReview":{"agent":"claude","model":"review-model"},"securityReview":{"saveFindings":true},"reviewChanges":{"disabled":true}}
	}`), 0600))
	require.NoError(t, os.WriteFile("task.txt", []byte("Fix the tests\n"), 0600))
	var out, stderr bytes.Buffer
	root := newRootCmd(func(workflowOptions) error { t.Fatal("dry run dispatched the live workflow"); return nil })
	root.SetOut(&out)
	root.SetErr(&stderr)
	root.SetArgs([]string{"--dry-run", "--config", "preview.json", "--image", "diagram.png", "--no-verification"})
	require.NoError(t, root.Execute())
	require.Empty(t, stderr.String())
	require.Equal(t, `Dry run · "preview.json"

Stage                 Action   Agent     Publication
Implementation        Run      codex     Push + open/reuse PR
Code review           Resume   claude    Push (PR: Sandbox default)
Security review       Report   codex     None
Risk classification   Resume   codex     None
Final walkthrough     Skip     —         —

Details
  Branch: "feature"
  Verification: disabled
  Implementation: image "diagram.png"; reviewers "reviewer"
  Code review: model "review-model"
  Supporting document: "context.md"

Task
  Fix the tests

Sandbox default: resolved by Agent Sandbox.
Runtime only: stage instructions, reports, and any PR summary update.
`, out.String())
	entries, err := os.ReadDir(".")
	require.NoError(t, err)
	require.Len(t, entries, 2, "preview must not create logs or other project artifacts")
}

func TestDryRunRejectsDetach(t *testing.T) {
	var out, stderr bytes.Buffer
	root := newRootCmd(func(workflowOptions) error { t.Fatal("dry run dispatched the live workflow"); return nil })
	root.SetOut(&out)
	root.SetErr(&stderr)
	root.SetArgs([]string{"--dry-run", "--detach"})
	require.EqualError(t, root.Execute(), "--dry-run and --detach are mutually exclusive")
	require.Empty(t, out.String())
	require.Empty(t, stderr.String())
}

func TestDryRunWithGitHubIssue(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PATH", "")
	require.NoError(t, os.WriteFile(factoryConfigFile, []byte(`{"agentSandbox":{"branch":"feature","run":{"filePrompt":["missing.txt"]}}}`), 0600))
	var out bytes.Buffer
	root := newRootCmd(func(workflowOptions) error {
		t.Fatal("dry run dispatched the live workflow")
		return nil
	})
	root.SetOut(&out)
	// An invalid URL also remains unresolved in the offline preview.
	for _, link := range []string{"https://github.com/acme/tool/issues/42", "invalid-url"} {
		out.Reset()
		root.SetArgs([]string{"--dry-run", "--github-issue", link})
		require.NoError(t, root.Execute())
		require.Contains(t, out.String(), "<fetched from the selected task provider at runtime>")
	}
}
