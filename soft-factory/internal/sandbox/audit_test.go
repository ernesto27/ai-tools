package sandbox

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAuditArchivesGeneratedReport(t *testing.T) {
	for _, fail := range []bool{false, true} {
		name := "success"
		if fail {
			name = "sandbox failure"
		}
		t.Run(name, func(t *testing.T) {
			capture := preparePromptSandbox(t)
			if fail {
				t.Setenv("SOFT_FACTORY_PROMPT_FAIL", "1")
			}
			cfg := decodeConfig(t, `{"agent":"codex","branch":"wrong","resume":{"branch":"main","file":["unrelated.txt"]}}`)
			cfg.Audit.Model = "audit-model"
			logPath := filepath.Join(t.TempDir(), "01-implementation.log")
			require.NoError(t, os.WriteFile(logPath, []byte("Original log evidence\n"), 0600))
			destination := filepath.Join(filepath.Dir(logPath), "01-implementation-audit.html")
			require.NoError(t, os.WriteFile(destination, []byte("previous"), 0600))
			err := Audit(context.Background(), logPath, cfg)
			want := "No code changes made.\n"
			if fail {
				require.Error(t, err)
				want = "previous"
			} else {
				require.NoError(t, err)
			}
			got, err := os.ReadFile(destination)
			require.NoError(t, err)
			require.Equal(t, want, string(got))
			got, err = os.ReadFile(logPath)
			require.NoError(t, err)
			require.Equal(t, "Original log evidence\n", string(got))
			recorded := readPromptCapture(t, capture)
			require.Contains(t, recorded.Prompt, "/agent-sandbox-files/1/01-implementation.log")
			require.Contains(t, recorded.Prompt, "/workspace/.soft-factory-audit-")
			require.Contains(t, recorded.Args, logPath)
			require.Contains(t, recorded.Args, "audit-model")
			require.Contains(t, recorded.Args, "main")
			require.NotContains(t, recorded.Args, "unrelated.txt")
			leftovers, err := filepath.Glob(".soft-factory-audit-*.html")
			require.NoError(t, err)
			require.Empty(t, leftovers)
		})
	}
}

func TestAuditCancellationKeepsPreviousReport(t *testing.T) {
	for _, dir := range []string{"", "sub"} {
		name := "worktree root"
		if dir != "" {
			name = "project subdirectory"
		}
		t.Run(name, func(t *testing.T) {
			capture := preparePromptSandbox(t)
			t.Setenv("SOFT_FACTORY_PROMPT_WAIT", "1") // Fake sandbox blocks until SIGINT.
			root, err := os.Getwd()
			require.NoError(t, err)
			if dir != "" {
				require.NoError(t, os.Mkdir(dir, 0700))
				t.Chdir(dir)
			}
			cfg := decodeConfig(t, `{"agent":"codex","branch":"main"}`)
			logPath := filepath.Join(t.TempDir(), "01-implementation.log")
			require.NoError(t, os.WriteFile(logPath, []byte("evidence\n"), 0600))
			destination, _ := AuditOutputPaths(logPath)
			require.NoError(t, os.WriteFile(destination, []byte("previous"), 0600))

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- Audit(ctx, logPath, cfg) }()

			var recorded promptCapture
			require.Eventually(t, func() bool {
				data, err := os.ReadFile(capture)
				return err == nil && json.Unmarshal(data, &recorded) == nil
			}, 10*time.Second, 10*time.Millisecond)
			report := regexp.MustCompile(`\.soft-factory-audit-\d+\.html`).FindString(recorded.Prompt)
			require.NotEmpty(t, report)
			// Emulate a partial report the agent wrote, relative to the invocation
			// directory, before the interruption.
			require.NoError(t, os.WriteFile(report, []byte("partial"), 0600))

			cancel()
			select {
			case err := <-done:
				require.ErrorContains(t, err, "audit interrupted")
			case <-time.After(30 * time.Second):
				t.Fatal("Audit did not return after cancellation")
			}
			got, err := os.ReadFile(destination)
			require.NoError(t, err)
			require.Equal(t, "previous", string(got))
			for _, location := range []string{root, filepath.Join(root, dir)} {
				leftovers, err := filepath.Glob(filepath.Join(location, ".soft-factory-audit-*.html"))
				require.NoError(t, err)
				require.Empty(t, leftovers, "partial report left in %s", location)
			}
		})
	}
}

func TestAuditOutputPaths(t *testing.T) {
	report, output := AuditOutputPaths("/logs/run/01-implementation.log")
	require.Equal(t, "/logs/run/01-implementation-audit.html", report)
	require.Equal(t, "/logs/run/01-implementation-audit.log", output)
}

func TestAuditBranchPrefersResumeBranch(t *testing.T) {
	for _, tt := range []struct{ name, json, want string }{
		{"run branch", `{"agent":"codex","branch":"task"}`, "task"},
		{"resume branch", `{"agent":"codex","branch":"task","resume":{"branch":"main"}}`, "main"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, AuditBranch(decodeConfig(t, tt.json)))
		})
	}
}
