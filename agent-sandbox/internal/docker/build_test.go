package docker

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ernesto27/ai-tools/agent-sandbox/internal/clierror"
)

func TestImageBuildDiagnostics(t *testing.T) {
	for _, tt := range []struct {
		name, base                string
		status                    int
		body, wantCause, wantHint string
	}{
		{"default build API failure", "", http.StatusInternalServerError, `{"message":"build request failed"}`, "build request failed", ""},
		{"external base build stream failure", "golang:alpine", http.StatusOK, `{"stream":"building image\n"}` + "\n" + `{"errorDetail":{"message":"could not resolve base image"},"error":"could not resolve base image"}`, "could not resolve base image", ""},
		{"build runs out of storage", "", http.StatusOK, `{"stream":"building image\n"}` + "\n" + `{"errorDetail":{"message":"write layer: no space left on device"}}`, "no space left on device", "docker system df"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var output bytes.Buffer
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodPost, r.Method)
				assert.Equal(t, "/v1.43/build", r.URL.Path)
				if tt.base != "" {
					assert.JSONEq(t, fmt.Sprintf(`{"BASE_IMAGE":%q}`, tt.base), r.URL.Query().Get("buildargs"))
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.status)
				fmt.Fprintln(w, tt.body)
			}))
			defer server.Close()
			t.Setenv("DOCKER_HOST", server.URL)
			t.Setenv("DOCKER_API_VERSION", "1.43")
			t.Setenv("DOCKER_TLS_VERIFY", "")
			t.Setenv("DOCKER_CERT_PATH", "")
			client, err := New("sandbox-test", "FROM scratch", WithStreams(&output, nil))
			require.NoError(t, err)
			defer client.Close()

			var args map[string]string
			if tt.base != "" {
				args = map[string]string{"BASE_IMAGE": tt.base}
			}
			err = client.Build(t.Context(), args)
			require.ErrorContains(t, err, tt.wantCause)
			var diagnostic *clierror.Error
			require.ErrorAs(t, err, &diagnostic)
			require.Equal(t, clierror.Image, diagnostic.Category)
			if tt.wantHint == "" {
				require.Equal(t, "Could not build the sandbox image.", diagnostic.Summary)
				require.Empty(t, diagnostic.Hints)
			} else {
				require.Equal(t, "Docker ran out of storage while building the sandbox image.", diagnostic.Summary)
				require.Len(t, diagnostic.Hints, 1)
				require.Contains(t, diagnostic.Hints[0], tt.wantHint)
			}
			if tt.status == http.StatusOK {
				require.Contains(t, output.String(), "building image\n")
			}
		})
	}
}

func TestImageInspectUnavailableDaemon(t *testing.T) {
	t.Setenv("DOCKER_HOST", "unix://"+filepath.Join(t.TempDir(), "docker.sock"))
	t.Setenv("DOCKER_API_VERSION", "1.43")
	t.Setenv("DOCKER_TLS_VERIFY", "")
	t.Setenv("DOCKER_CERT_PATH", "")
	client, err := New("sandbox-test", "FROM scratch")
	require.NoError(t, err)
	defer client.Close()

	exists, err := client.ImageExists(t.Context())
	require.False(t, exists)
	require.ErrorContains(t, err, "inspecting image sandbox-test")
	var diagnostic *clierror.Error
	require.ErrorAs(t, err, &diagnostic)
	require.Equal(t, clierror.Docker, diagnostic.Category)
	require.Equal(t, "Could not reach the Docker daemon.", diagnostic.Summary)
	require.Len(t, diagnostic.Hints, 1)
	require.Contains(t, diagnostic.Hints[0], "DOCKER_HOST")
}
