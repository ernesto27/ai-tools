package sandbox

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ernesto27/ai-tools/agent-sandbox/internal/git"
)

func TestCreatePR(t *testing.T) {
	if testing.Short() {
		t.Skip("uses local Git repositories and a fake GitHub CLI")
	}
	const (
		url      = "https://github.com/owner/repo/pull/1"
		origin   = "https://github.com/owner/repo.git"
		metadata = `{"title":"Fix login","body":"Summary"}`
	)
	for _, tc := range []struct {
		name, artifact, title, body string
		existing, unchanged, synced bool
		rejected, createFailure     bool
		retry, evidence, recovered  bool
		wrongBranch                 bool
	}{
		{name: "valid JSON with pending work", artifact: metadata, title: "Fix login", body: "Summary", evidence: true},
		{name: "missing JSON and empty body", title: "feature"},
		{name: "malformed JSON with evidence", artifact: "{", title: "feature", evidence: true},
		{name: "no committed changes", unchanged: true},
		{name: "registered worktree switched branches", wrongBranch: true},
		{name: "matching open PR", existing: true, synced: true},
		{name: "already pushed branch", synced: true, title: "feature"},
		{name: "push rejected", rejected: true},
		{name: "creation fails after push", createFailure: true, retry: true, artifact: metadata, title: "Fix login", body: "Summary", evidence: true},
		{name: "creation response lost", createFailure: true, recovered: true, title: "feature"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			dir := setupDeleteTestRepo(t)
			base, err := (&git.Repo{Dir: dir}).CurrentBranch(ctx)
			require.NoError(t, err)
			remote := t.TempDir()
			runGit(t, remote, "init", "--bare", "--quiet")

			// Git uses a local transport while the GitHub client sees the public URL.
			runGit(t, dir, "remote", "add", "origin", remote)
			runGit(t, dir, "config", "push.default", "nothing")
			realGit, err := exec.LookPath("git")
			require.NoError(t, err)
			bin := t.TempDir()
			gitWrapper := `#!/bin/sh
if [ "$3" = "remote" ] && [ "$4" = "get-url" ]; then
  printf '%s\n' "$CREATE_PR_ORIGIN"
  exit 0
fi
if [ "$3" = "push" ]; then
  printf '%s\n' "$@" >> "$CREATE_PR_PUSHES"
fi
exec "$CREATE_PR_REAL_GIT" "$@"
`
			require.NoError(t, os.WriteFile(filepath.Join(bin, "git"), []byte(gitWrapper), 0o700))
			t.Setenv("CREATE_PR_REAL_GIT", realGit)
			pushes := filepath.Join(bin, "pushes")
			t.Setenv("CREATE_PR_PUSHES", pushes)
			t.Setenv("CREATE_PR_ORIGIN", origin)
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

			// Seed the local remote without changing the production push path under test.
			runGit(t, dir, "push", remote, "HEAD:refs/heads/"+base)
			record := addDeleteTestWorktree(t, dir, "feature")
			record.BaseBranch = base
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			require.NoError(t, recordWorktree(record))
			if !tc.unchanged {
				require.NoError(t, os.WriteFile(filepath.Join(record.Path, "change.txt"), []byte("committed"), 0o600))
				runGit(t, record.Path, "add", "change.txt")
				runGit(t, record.Path, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-m", "change")
			}
			if tc.wrongBranch {
				runGit(t, record.Path, "switch", "-c", "other")
			}
			if tc.synced {
				runGit(t, record.Path, "push", remote, "HEAD:refs/heads/feature")
			}
			if tc.rejected {
				hook := filepath.Join(remote, "hooks", "pre-receive")
				require.NoError(t, os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0o700))
			}
			require.NoError(t, os.WriteFile(filepath.Join(record.Path, "pending.txt"), []byte("staged"), 0o600))
			runGit(t, record.Path, "add", "pending.txt")
			require.NoError(t, os.WriteFile(filepath.Join(record.Path, "pending.txt"), []byte("unstaged"), 0o600))
			if tc.artifact != "" {
				require.NoError(t, os.WriteFile(filepath.Join(record.Path, prContentFile), []byte(tc.artifact), 0o600))
			}
			evidence := filepath.Join(record.Path, verificationDir)
			if tc.evidence {
				require.NoError(t, os.Mkdir(evidence, 0o700))
				for _, file := range []string{"demo.webm", "page.png", "summary.md"} {
					require.NoError(t, os.WriteFile(filepath.Join(evidence, file), []byte("evidence"), 0o600))
				}
			}

			calls := filepath.Join(bin, "gh-calls")
			bodyPath := filepath.Join(bin, "gh-body")
			gh := `#!/bin/sh
printf '%s\n' "$@" >> "$CREATE_PR_CALLS"
case "$1 $2" in
  'auth status'|'repo view') exit 0 ;;
  'pr list')
    if [ "$CREATE_PR_EXISTING" = true ] || { [ "$CREATE_PR_RECOVERED" = true ] && [ -f "$CREATE_PR_BODY" ]; }; then
      printf '[{"url":"%s","headRefName":"feature","baseRefName":"%s","headRepositoryOwner":{"login":"owner"},"headRepository":{"name":"repo"}}]\n' "$CREATE_PR_URL" "$CREATE_PR_BASE"
    else
      printf '[]\n'
    fi
    ;;
  'pr create')
    cat > "$CREATE_PR_BODY"
    if [ "$CREATE_PR_CREATE_FAILURE" = true ]; then exit 1; fi
    printf '%s\n' "$CREATE_PR_URL"
    ;;
  *) exit 2 ;;
esac
`
			require.NoError(t, os.WriteFile(filepath.Join(bin, "gh"), []byte(gh), 0o700))
			t.Setenv("CREATE_PR_CALLS", calls)
			t.Setenv("CREATE_PR_BODY", bodyPath)
			t.Setenv("CREATE_PR_BASE", base)
			t.Setenv("CREATE_PR_URL", url)
			t.Setenv("CREATE_PR_EXISTING", strconv.FormatBool(tc.existing))
			t.Setenv("CREATE_PR_RECOVERED", strconv.FormatBool(tc.recovered))
			t.Setenv("CREATE_PR_CREATE_FAILURE", strconv.FormatBool(tc.createFailure))
			t.Chdir(t.TempDir())
			subdir := filepath.Join(dir, "nested")
			require.NoError(t, os.Mkdir(subdir, 0o700))

			gitOutput := func(at string, args ...string) string {
				t.Helper()
				result, err := exec.Command(realGit, append([]string{"-C", at}, args...)...).CombinedOutput()
				require.NoError(t, err, "%s", result)
				return string(result)
			}
			headBefore := gitOutput(record.Path, "rev-parse", "HEAD")
			statusBefore := gitOutput(record.Path, "status", "--porcelain")
			stagedBefore := gitOutput(record.Path, "diff", "--cached")
			unstagedBefore := gitOutput(record.Path, "diff")
			if _, err := os.Stat(pushes); err == nil {
				require.NoError(t, os.Remove(pushes))
			} else {
				require.ErrorIs(t, err, os.ErrNotExist)
			}

			var out, warnings bytes.Buffer
			err = CreatePR(ctx, subdir, "feature", &out, &warnings)
			switch {
			case tc.wrongBranch:
				require.ErrorContains(t, err, `registered worktree must be on branch feature, found "other"`)
				require.NoFileExists(t, pushes)
				require.NoFileExists(t, calls)
				require.Empty(t, gitOutput(remote, "for-each-ref", "refs/heads/feature", "refs/heads/other"))
				return
			case tc.rejected:
				require.ErrorContains(t, err, "git push")
			case tc.unchanged:
				require.NoError(t, err)
				require.Contains(t, out.String(), "No changes to review")
			case tc.retry:
				require.ErrorContains(t, err, "gh pr create")
				require.Equal(t, headBefore, gitOutput(remote, "rev-parse", "refs/heads/feature"))
				t.Setenv("CREATE_PR_CREATE_FAILURE", "false")
				require.NoError(t, CreatePR(ctx, subdir, "feature", &out, &warnings))
				require.Contains(t, out.String(), url)
			default:
				require.NoError(t, err)
				require.Contains(t, out.String(), url)
			}

			require.Equal(t, headBefore, gitOutput(record.Path, "rev-parse", "HEAD"))
			require.Equal(t, statusBefore, gitOutput(record.Path, "status", "--porcelain"))
			require.Equal(t, stagedBefore, gitOutput(record.Path, "diff", "--cached"))
			require.Equal(t, unstagedBefore, gitOutput(record.Path, "diff"))
			if tc.unchanged || tc.rejected {
				require.Empty(t, gitOutput(remote, "for-each-ref", "refs/heads/feature"))
			} else {
				require.Equal(t, headBefore, gitOutput(remote, "rev-parse", "refs/heads/feature"))
			}

			if tc.synced || tc.unchanged {
				require.NoFileExists(t, pushes)
			} else {
				pushed, err := os.ReadFile(pushes)
				require.NoError(t, err)
				require.Equal(t, 1, strings.Count(string(pushed), "push\n"))
				require.Contains(t, string(pushed), strings.TrimSpace(headBefore)+":refs/heads/feature")
			}
			logged, err := os.ReadFile(calls)
			require.NoError(t, err)
			require.NotContains(t, string(logged), "pr\nedit\n")
			if tc.title == "" {
				require.NotContains(t, string(logged), "pr\ncreate\n")
				require.NoFileExists(t, bodyPath)
			} else {
				require.Contains(t, string(logged), "--title\n"+tc.title+"\n")
				body, err := os.ReadFile(bodyPath)
				require.NoError(t, err)
				if tc.evidence {
					require.Contains(t, string(logged), "--attach\n"+filepath.Join(evidence, "demo.webm"))
					require.Contains(t, string(logged), "--attach\n"+filepath.Join(evidence, "page.png"))
					require.True(t, strings.HasPrefix(string(body), tc.body+"\n\n<details>"))
					require.Contains(t, string(body), "<summary>summary.md</summary>")
				} else {
					require.Equal(t, tc.body, string(body))
				}
			}
			if tc.artifact != "" {
				remaining, err := os.ReadFile(filepath.Join(record.Path, prContentFile))
				require.NoError(t, err)
				require.Equal(t, tc.artifact, string(remaining))
			}
			if tc.evidence {
				for _, file := range []string{"demo.webm", "page.png", "summary.md"} {
					require.FileExists(t, filepath.Join(evidence, file))
				}
			}
			if tc.artifact == "{" || tc.recovered {
				require.Contains(t, warnings.String(), "Warning:")
			} else {
				require.NotContains(t, warnings.String(), "Warning:")
			}
		})
	}
}
