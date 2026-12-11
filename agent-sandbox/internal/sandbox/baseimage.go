package sandbox

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	agentsandbox "github.com/ernesto27/ai-tools/agent-sandbox"
	"github.com/ernesto27/ai-tools/agent-sandbox/internal/docker"
)

// sandboxImageName keeps the complete base reference out of the Docker image
// name and invalidates old cache entries when the embedded definition changes.
func sandboxImageName(opts Options) string {
	name := opts.Agent.Name()
	digest := sha256.Sum256([]byte(name + "\x00" + opts.BaseImage + "\x00" + agentsandbox.Dockerfile))
	return "agent-sandbox-" + name + "-" + hex.EncodeToString(digest[:])
}

func sandboxBuildArgs(opts Options) map[string]string {
	args := map[string]string{"AGENT": opts.Agent.Name()}
	if opts.BaseImage != "" {
		args["BASE_IMAGE"] = opts.BaseImage
	}
	return args
}

func ensureImage(ctx context.Context, client *docker.Client, opts Options, name string, runtime Runtime) error {
	args := sandboxBuildArgs(opts)
	exists, err := client.ImageExists(ctx)
	if err != nil {
		return err
	}
	if !exists {
		if opts.BaseImage == "" {
			fmt.Fprintf(runtime.Output, "Image %s not found. Building it.\n", name)
		} else {
			fmt.Fprintf(runtime.Output, "Image %s not found. Building it from %s.\n", name, opts.BaseImage)
		}
		if err := client.Build(ctx, args); err != nil {
			return err
		}
	} else if opts.BaseImage != "" {
		fmt.Fprintf(runtime.Output, "Using cached image %s built from %s.\n", name, opts.BaseImage)
	}

	return refreshAgentVersion(ctx, client, opts.Agent, name, args, runtime)
}
