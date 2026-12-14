package sandbox

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestResumeEnsurePublication(t *testing.T) {
	const branch = "retry-fixture"
	const changed = `{"title":"Branch title","body":"Session summary","has_changes":true,"branch_body":"Whole branch summary"}`
	const unchanged = `{"title":"Branch title","body":"- [x] No net file changes.","has_changes":false,"branch_body":"Whole branch summary"}`
	const empty = `{"title":"No changes","body":"- [x] No net file changes.","has_changes":false,"branch_body":""}`
	for _, tc := range []struct {
		name, artifact, calls, body            string
		existing, reviewable, pending, handoff bool
		legacy                                 bool
		status                                 int
	}{
		{name: "agent failed", pending: true, status: 17},
		{name: "update existing", existing: true, reviewable: true, pending: true,
			artifact: changed, calls: "list\nview\nedit\n", body: "Original\n\nSession summary"},
		{name: "create from prior commits and resume again", reviewable: true, handoff: true,
			artifact: unchanged, calls: "list\ncreate\nlist\n", body: "Whole branch summary"},
		{name: "no reviewable changes", artifact: empty, calls: "list\n"},
		{name: "plain resume still requires an open PR", legacy: true, calls: "list\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := setupDeleteTestRepo(t)
			runGit(t, dir, "branch", "-M", "master")
			runGit(t, dir, "config", "user.name", "Test User")
			runGit(t, dir, "config", "user.email", "test@example.com")
			// The Docker fixture writes this marker on its first invocation.
			require.NoError(t, os.WriteFile(filepath.Join(dir, "marker.txt"), []byte("agent edit"), 0o600))
			runGit(t, dir, "add", "marker.txt")
			runGit(t, dir, "commit", "-qm", "Fixture marker")
			record := addDeleteTestWorktree(t, dir, branch)
			record.Project, record.BaseBranch = dir, "master"
			require.NoError(t, recordWorktree(record))
			runGit(t, dir, "checkout", "-qb", "invoking-branch")
			if tc.reviewable {
				require.NoError(t, os.WriteFile(filepath.Join(record.Path, "prior.txt"), []byte("prior work"), 0o600))
				runGit(t, record.Path, "add", "prior.txt")
				runGit(t, record.Path, "commit", "-qm", "Prior attempt")
			}
			pending := filepath.Join(record.Path, "pending.txt")
			if tc.pending {
				require.NoError(t, os.WriteFile(pending, []byte("unfinished work"), 0o600))
			}
			remote, calls, body := prepareEnsurePRRemote(t, dir, tc.existing)
			agent := newLimitTestRun(false, true)
			agent.status = tc.status
			runs := []*limitTestRun{agent}
			if tc.handoff {
				runs = append(runs, newLimitTestRun(false, true))
			}
			startLimitTestDocker(t, runs...)
			opts, err := NewOptions(Options{
				AgentName: "codex", APIKey: "fixture", Branch: branch, Prompt: "Finish the retry",
				PR: true, PREnsure: !tc.legacy, NanoCPUs: testNanoCPUs, MemoryBytes: testMemory,
			})
			require.NoError(t, err)

			var out bytes.Buffer
			artifact := filepath.Join(record.Path, prContentFile)
			runtime := Runtime{Output: &out, ViewOwnsTerminal: true, Observe: func(event Event) {
				if tc.legacy {
					require.NotEqual(t, "Preparing image", event.Phase)
					return
				}
				if event.Phase == "Publishing" || event.Phase == "Running agent" {
					require.NoFileExists(t, calls)
				}
				if event.Phase == "Running agent" && tc.status == 0 {
					if tc.pending {
						runGit(t, record.Path, "add", "pending.txt")
						runGit(t, record.Path, "commit", "-qm", "Finish pending work")
					}
					require.NoError(t, os.WriteFile(artifact, []byte(tc.artifact), 0o600))
				}
			}}
			status, err := Resume(t.Context(), opts, runtime)
			if tc.legacy {
				require.ErrorContains(t, err, "resume --pr requires an existing open PR")
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, tc.status, status)
			records, err := recordedWorktrees(dir)
			require.NoError(t, err)
			require.Len(t, records, 1)
			require.Equal(t, record.Path, records[0].Path)
			if tc.status != 0 {
				data, err := os.ReadFile(pending)
				require.NoError(t, err)
				require.Equal(t, "unfinished work", string(data))
			}
			if tc.handoff {
				opts.PREnsure, opts.Prompt = false, "Review the changes"
				runtime.Observe = func(event Event) {
					if event.Phase == "Running agent" {
						data, err := os.ReadFile(calls)
						require.NoError(t, err)
						require.Equal(t, "list\ncreate\nlist\n", string(data))
						require.NoError(t, os.WriteFile(artifact, []byte(unchanged), 0o600))
					}
				}
				status, err = Resume(t.Context(), opts, runtime)
				require.NoError(t, err)
				require.Zero(t, status)
			}
			for name, want := range map[string]string{calls: tc.calls, body: tc.body} {
				if want == "" {
					require.NoFileExists(t, name)
				} else {
					data, err := os.ReadFile(name)
					require.NoError(t, err)
					require.Equal(t, want, string(data))
				}
			}
			require.Equal(t, tc.reviewable, branchExists(t, remote, branch))
		})
	}
}

func prepareEnsurePRRemote(t *testing.T, dir string, existing bool) (string, string, string) {
	t.Helper()
	remote := t.TempDir()
	runGit(t, remote, "init", "--bare", "--quiet")
	runGit(t, dir, "push", remote, "master")
	runGit(t, dir, "remote", "add", "origin", "ssh://git@github.com/owner/repo.git")

	bin := t.TempDir()
	calls, body, opened := filepath.Join(bin, "calls"), filepath.Join(bin, "body"), filepath.Join(bin, "open")
	if existing {
		require.NoError(t, os.WriteFile(opened, nil, 0o600))
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GIT_SSH_COMMAND", filepath.Join(bin, "ssh"))
	t.Setenv("GIT_SSH_VARIANT", "ssh")
	t.Setenv("ENSURE_REMOTE", remote)
	t.Setenv("ENSURE_CALLS", calls)
	t.Setenv("ENSURE_BODY", body)
	t.Setenv("ENSURE_OPENED", opened)
	const ssh = `#!/bin/sh
for arg do
  case "$arg" in
    git-upload-pack*) exec git-upload-pack "$ENSURE_REMOTE" ;;
    git-receive-pack*) exec git-receive-pack "$ENSURE_REMOTE" ;;
  esac
done
exit 1
`
	const url = "https://github.com/owner/repo/pull/1"
	const pr = `{"url":"https://github.com/owner/repo/pull/1","state":"OPEN","body":"Original","headRefName":"retry-fixture","baseRefName":"master","headRepositoryOwner":{"login":"owner"},"headRepository":{"name":"repo"}}`
	gh := fmt.Sprintf(`#!/bin/sh
set -eu
case "$1 $2" in
  "auth status"|"repo view") exit 0 ;;
  "pr "*) printf '%%s\n' "$2" >> "$ENSURE_CALLS" ;;
  *) exit 1 ;;
esac
case "$2" in
  list)
    [ "$3 $4 $5 $6 $7 $8 $9 ${10}" = "--repo github.com/owner/repo --state open --head retry-fixture --base master" ]
    if [ -f "$ENSURE_OPENED" ]; then printf '%%s' '[%s]'; else printf '[]'; fi
    ;;
  create)
    [ "$3 $4 $5 $6 $7 $8 $9 ${10}" = "--repo github.com/owner/repo --head retry-fixture --base master --title Branch title" ]
    [ "$#" -eq 12 ] && [ "${11} ${12}" = "--body-file -" ]
    git --git-dir "$ENSURE_REMOTE" show-ref --verify --quiet refs/heads/retry-fixture
    cat > "$ENSURE_BODY"
    touch "$ENSURE_OPENED"
    printf '%%s\n' '%s'
    ;;
  view) [ "$3" = '%s' ]; printf '%%s' '%s' ;;
  edit) [ "$3" = '%s' ]; [ "$#" -eq 7 ] && [ "$6 $7" = "--body-file -" ]; cat > "$ENSURE_BODY" ;;
  *) exit 1 ;;
esac
`, pr, url, url, pr, url)
	require.NoError(t, os.WriteFile(filepath.Join(bin, "ssh"), []byte(ssh), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(bin, "gh"), []byte(gh), 0o700))
	return remote, calls, body
}
