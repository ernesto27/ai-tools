package sandbox

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/pkg/stdcopy"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agentsandbox "github.com/ernesto27/ai-tools/agent-sandbox"
	"github.com/ernesto27/ai-tools/agent-sandbox/internal/agent"
	"github.com/ernesto27/ai-tools/agent-sandbox/internal/clierror"
	"github.com/ernesto27/ai-tools/agent-sandbox/internal/docker"
)

func TestSandboxImageSelection(t *testing.T) {
	const custom = "registry.example:5000/team/golang:alpine"
	names := make(map[string]bool)
	for _, target := range agent.All() {
		for _, base := range []string{"", custom} {
			opts := Options{Agent: target, BaseImage: base}
			name := sandboxImageName(opts)
			require.Regexp(t, "^agent-sandbox-"+target.Name()+"-[0-9a-f]{64}$", name)
			require.False(t, names[name], "duplicate image name %s", name)
			names[name] = true
			require.Equal(t, name, sandboxImageName(opts))

			want := map[string]string{"AGENT": target.Name()}
			if base != "" {
				want["BASE_IMAGE"] = base
			}
			require.Equal(t, want, sandboxBuildArgs(opts))
		}
	}
}

func TestPrepareAgentImage(t *testing.T) {
	const base = "registry.example:5000/team/golang:alpine"
	for _, tc := range []struct {
		name, agent, base, installed, published, rebuilt, wantError string
		cold, failBuild                                             bool
		wantBuilds                                                  []map[string]string
	}{
		{
			name: "cold default", agent: "codex", installed: "1.2.3", published: "1.2.3", cold: true,
			wantBuilds: []map[string]string{{"AGENT": "codex"}},
		},
		{
			name: "cold custom", agent: "claude", base: base, installed: "1.2.3", published: "1.2.3", cold: true,
			wantBuilds: []map[string]string{{"AGENT": "claude", "BASE_IMAGE": base}},
		},
		{
			name: "warm and current", agent: "opencode", installed: "1.2.3", published: "1.2.3",
		},
		{
			name: "custom refresh", agent: "pi", base: base, installed: "1.2.3", published: "1.2.4", rebuilt: "1.2.4",
			wantBuilds: []map[string]string{{"AGENT": "pi", "BASE_IMAGE": base, "PI_VERSION": "1.2.4"}},
		},
		{
			name: "refresh mismatch", agent: "codex", installed: "1.2.3", published: "1.2.4",
			rebuilt: "1.2.3", wantError: "expected 1.2.4",
			wantBuilds: []map[string]string{{"AGENT": "codex", "CODEX_VERSION": "1.2.4"}},
		},
		{
			name: "cold build failure", agent: "claude", cold: true, failBuild: true, wantError: "simulated build failure",
			wantBuilds: []map[string]string{{"AGENT": "claude"}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target, err := agent.Lookup(tc.agent)
			require.NoError(t, err)
			opts := Options{Agent: target, BaseImage: tc.base}
			name := sandboxImageName(opts)

			var mu sync.Mutex
			var builds []map[string]string
			var probes [][]string
			logs := make(map[string]string)
			mux := http.NewServeMux()
			mux.HandleFunc("GET /v1.43/images/{image}/json", func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, name, r.PathValue("image"))
				if tc.cold {
					http.Error(w, `{"message":"no such image"}`, http.StatusNotFound)
					return
				}
				fmt.Fprint(w, `{}`)
			})
			mux.HandleFunc("POST /v1.43/build", func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, name, r.URL.Query().Get("t"))
				var args map[string]string
				assert.NoError(t, json.Unmarshal([]byte(r.URL.Query().Get("buildargs")), &args))
				_, _ = io.Copy(io.Discard, r.Body)
				mu.Lock()
				builds = append(builds, args)
				mu.Unlock()
				w.Header().Set("Content-Type", "application/json")
				if tc.failBuild {
					fmt.Fprintln(w, `{"errorDetail":{"message":"simulated build failure"},"error":"simulated build failure"}`)
					return
				}
				fmt.Fprintln(w, `{"stream":"built image"}`)
			})
			mux.HandleFunc("POST /v1.43/containers/create", func(w http.ResponseWriter, r *http.Request) {
				var config container.Config
				if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&config)) {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				assert.Equal(t, name, config.Image)
				mu.Lock()
				defer mu.Unlock()
				id := fmt.Sprintf("probe-%d", len(probes))
				probes = append(probes, append([]string(config.Entrypoint), config.Cmd...))
				switch {
				case len(config.Entrypoint) == 1 && config.Entrypoint[0] == "npm":
					logs[id] = tc.published
				case len(probes) == 1:
					logs[id] = tc.installed
				default:
					logs[id] = tc.rebuilt
				}
				w.WriteHeader(http.StatusCreated)
				fmt.Fprintf(w, `{"Id":%q}`, id)
			})
			noContent := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }
			mux.HandleFunc("POST /v1.43/containers/{id}/start", noContent)
			mux.HandleFunc("DELETE /v1.43/containers/{id}", noContent)
			mux.HandleFunc("POST /v1.43/containers/{id}/wait", func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprint(w, `{"StatusCode":0}`)
			})
			mux.HandleFunc("GET /v1.43/containers/{id}/logs", func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				_, _ = fmt.Fprintln(stdcopy.NewStdWriter(w, stdcopy.Stdout), logs[r.PathValue("id")])
			})
			server := httptest.NewServer(mux)
			defer server.Close()
			t.Setenv("DOCKER_HOST", server.URL)
			t.Setenv("DOCKER_API_VERSION", "1.43")
			t.Setenv("DOCKER_TLS_VERIFY", "")
			t.Setenv("DOCKER_CERT_PATH", "")

			var events []Event
			runtime := Runtime{
				Output:           io.Discard,
				Observe:          func(event Event) { events = append(events, event) },
				ViewOwnsTerminal: true,
			}
			client, err := runtime.prepareImage(t.Context(), opts)
			if tc.wantError == "" {
				require.NoError(t, err)
				require.NoError(t, client.Close())
			} else {
				require.ErrorContains(t, err, tc.wantError)
				require.Nil(t, client)
			}

			require.NotEmpty(t, events)
			require.Equal(t, Event{Phase: "Preparing image", Image: name}, events[0])
			mu.Lock()
			defer mu.Unlock()
			require.Equal(t, tc.wantBuilds, builds)
			if tc.failBuild {
				require.Empty(t, probes)
				return
			}
			want := [][]string{{target.Binary(), "--version"}, {"npm", "view", target.Package(), "version"}}
			if tc.rebuilt != "" {
				want = append(want, []string{target.Binary(), "--version"})
			}
			require.Equal(t, want, probes)
		})
	}
}

func TestEnsureCommitGit(t *testing.T) {
	for _, tc := range []struct {
		name      string
		opts      Options
		cancelled bool
	}{
		{name: "skip without publication"},
		{name: "failed Git probe", opts: Options{Push: true}},
		{name: "cancelled PR", opts: Options{PR: true}, cancelled: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.True(t, tc.opts.Push, "unexpected Docker request")
				switch r.Method + " " + r.URL.Path {
				case "POST /v1.43/containers/create":
					var config container.Config
					assert.NoError(t, json.NewDecoder(r.Body).Decode(&config))
					assert.Equal(t, []string{"git"}, []string(config.Entrypoint))
					assert.Equal(t, []string{"--version"}, []string(config.Cmd))
					w.WriteHeader(http.StatusCreated)
					fmt.Fprint(w, `{"Id":"probe"}`)
				case "POST /v1.43/containers/probe/start", "DELETE /v1.43/containers/probe":
					w.WriteHeader(http.StatusNoContent)
				case "POST /v1.43/containers/probe/wait":
					fmt.Fprint(w, `{"StatusCode":1}`)
				case "GET /v1.43/containers/probe/logs":
					w.WriteHeader(http.StatusOK)
				default:
					t.Errorf("unexpected Docker request: %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()
			t.Setenv("DOCKER_HOST", server.URL)
			t.Setenv("DOCKER_API_VERSION", "1.43")
			t.Setenv("DOCKER_TLS_VERIFY", "")
			t.Setenv("DOCKER_CERT_PATH", "")

			client, err := docker.New("sandbox-test", "")
			require.NoError(t, err)
			defer client.Close()

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.cancelled {
				cancel()
			}

			err = ensureCommitGit(ctx, client, tc.opts)
			switch {
			case tc.cancelled:
				require.Equal(t, context.Canceled, err)
			case tc.opts.Push:
				var diagnostic *clierror.Error
				require.ErrorAs(t, err, &diagnostic)
				require.Equal(t, clierror.Image, diagnostic.Category)
				require.Contains(t, diagnostic.Summary, "Could not verify Git")
				require.ErrorContains(t, err, "git --version exited with status 1")
			default:
				require.NoError(t, err)
			}
		})
	}
}

func TestAgentImagesWithDocker(t *testing.T) {
	if os.Getenv("AGENT_SANDBOX_TEST_DOCKER") != "1" {
		t.Skip("set AGENT_SANDBOX_TEST_DOCKER=1 to build and probe real images")
	}
	for _, tc := range []struct{ name, agent, base string }{
		{"default-codex", "codex", ""},
		{"default-claude", "claude", ""},
		{"default-opencode", "opencode", ""},
		{"default-pi", "pi", ""},
		{"alpine-codex", "codex", "golang:1.26-alpine"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target, err := agent.Lookup(tc.agent)
			require.NoError(t, err)
			opts := Options{Agent: target, BaseImage: tc.base}
			name := fmt.Sprintf("agent-sandbox-build-test-%s:%d", tc.name, time.Now().UnixNano())
			client, err := docker.New(name, agentsandbox.Dockerfile, docker.WithStreams(os.Stdout, nil))
			require.NoError(t, err)
			defer client.Close()
			t.Cleanup(func() {
				// The tag belongs to this test run. Keep parent layers available to Docker.
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				out, err := exec.CommandContext(ctx, "docker", "image", "rm", "--no-prune", name).CombinedOutput()
				if err != nil && !strings.Contains(string(out), "No such image") {
					t.Errorf("remove test tag %s: %v\n%s", name, err, out)
				}
			})
			runtime := Runtime{Output: os.Stdout}
			require.NoError(t, ensureImage(t.Context(), client, opts, name, runtime))
			require.NoError(t, ensureImage(t.Context(), client, opts, name, runtime))
			_, err = client.Output(t.Context(), target.Binary(), "--version")
			require.NoError(t, err)
			for _, other := range agent.All() {
				if other.Name() != tc.agent {
					_, err := client.Output(t.Context(), "sh", "-c", "! command -v \"$1\"", "check", other.Binary())
					require.NoError(t, err, "unexpected agent: %s", other.Name())
				}
			}
			_, err = client.Output(t.Context(), "bash", "-lc",
				`set -e
command -v git python3 pdfinfo pdftotext ffmpeg agent-sandbox-chromium
test -d /agent-sandbox-files
test -d /agent-sandbox-images
agent-sandbox-browser "data:text/html,<h1>Smoke test</h1>" /tmp/screenshot.png h1
test -s /tmp/screenshot.png
node <<'JS'
(async () => {
  const browser = await require('/opt/agent-sandbox-browser/browser.cjs').launch();
  try {
    const page = await browser.newPage();
    await page.setContent('<h1>Smoke test</h1>');
    const recorder = await page.screencast({path: '/tmp/smoke.webm'});
    try {
      await page.setContent('<h1>Recording</h1>');
      await new Promise(resolve => setTimeout(resolve, 750));
    } finally {
      await recorder.stop();
    }
  } finally {
    await browser.close();
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
JS
test -n "$(ffprobe -v error -select_streams v:0 -show_entries stream=codec_name -of csv=p=0 /tmp/smoke.webm)"`)
			require.NoError(t, err)
			if tc.base != "" {
				out, err := client.Output(t.Context(), "bash", "-lc", "go version")
				require.NoError(t, err)
				require.Contains(t, out, "go version go1.26")
			}
		})
	}
}
