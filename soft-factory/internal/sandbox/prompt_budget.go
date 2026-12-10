package sandbox

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	stagePromptLimit     = 112 * 1024
	linuxPromptBytes     = 128*1024 - 1
	sandboxPromptReserve = 8 * 1024
	contextFilename      = "factory-context.txt"
)

type stagePromptRenderer func(documents, evidence string) (string, error)

type promptCandidate struct {
	text       string
	attachment string
	moved      []string
	original   int
	minimum    int
}

// stagePromptBudget bounds the bytes added by the pinned sandbox's FullPrompt.
// The reserve covers what the assembly adds without a per-argument source:
// verification, completion, and commit instructions. Revisit the reserve, the
// manifest row estimate, and the per-image estimate when that assembly changes.
func stagePromptBudget(args []string) (int, string) {
	budget := linuxPromptBytes - sandboxPromptReserve
	fileCount := 0
	for i := 1; i < len(args); i++ {
		flag, value, inline := strings.Cut(args[i], "=")
		if !inline && flag != NoVerificationFlag && i+1 < len(args) {
			i++
			value = args[i]
		}
		switch flag {
		case "--file":
			fileCount++
			budget -= 2*len(strconv.Quote(filepath.Base(value))) + 128
		case "--commitMessage":
			budget -= len(strconv.Quote(value))
		case "--image":
			// Image-capable agents prepend one container image path per image,
			// "/agent-sandbox-images/<index><extension>", to the stage prompt.
			budget -= len(filepath.Base(value)) + 48
		}
	}
	reference := fmt.Sprintf("/agent-sandbox-files/%d/%s", fileCount+1, contextFilename)
	return max(0, min(stagePromptLimit, budget)), reference
}

func fitStagePrompt(limit int, documents string, git changeSnapshot, contextReference string, render stagePromptRenderer) (promptCandidate, error) {
	text, err := render(documents, git.Text)
	if err != nil {
		return promptCandidate{}, err
	}
	candidate := promptCandidate{text: text, original: len(text), minimum: len(text)}
	if len(text) <= limit {
		return candidate, nil
	}

	renderReduced := func(documents, evidence string) error {
		text, err := render(documents, evidence)
		if err == nil {
			candidate.text = text
			candidate.minimum = min(candidate.minimum, len(text))
		}
		return err
	}

	evidence := git.Text
	overview := ""
	if git.Text != "" {
		reference := fmt.Sprintf("Read the complete host Git evidence in the Git evidence section of %s.", contextReference)
		candidate.attachment = "# Git evidence\n\n" + git.Text + "\n"
		candidate.moved = append(candidate.moved, "host Git evidence")
		overview = git.Overview + "\n" + reference
		err = renderReduced(documents, overview)
		if err != nil || len(candidate.text) <= limit {
			return candidate, err
		}

		evidence = reference
		err = renderReduced(documents, evidence)
		if err != nil || len(candidate.text) <= limit {
			return candidate, err
		}
	}

	if documents != "" {
		candidate.attachment += "\n# Supplementary documents\n\n" + documents
		candidate.moved = append(candidate.moved, "supplementary documents")
		reference := fmt.Sprintf("Read the full text in the Supplementary documents section of %s.", contextReference)
		if overview != "" {
			err = renderReduced(reference, overview)
			if err != nil || len(candidate.text) <= limit {
				return candidate, err
			}
		}
		err = renderReduced(reference, evidence)
	}
	return candidate, err
}

func prepareStagePrompt(options ExecuteOptions, documents string, evidence changeSnapshot, render stagePromptRenderer) (ExecuteOptions, func(), error) {
	promptFlag := slices.Index(options.Args, "-f")
	if promptFlag < 0 || promptFlag+1 >= len(options.Args) || options.Args[promptFlag+1] != "" {
		return ExecuteOptions{}, nil, fmt.Errorf("%s: missing stage prompt argument slot", options.Stage)
	}
	args, _ := sandboxArgs(options)
	limit, reference := stagePromptBudget(args)
	candidate, err := fitStagePrompt(limit, documents, evidence, reference, render)
	if err != nil {
		return ExecuteOptions{}, nil, fmt.Errorf("%s: render stage prompt: %w", options.Stage, err)
	}
	if len(candidate.text) > limit {
		return ExecuteOptions{}, nil, fmt.Errorf("%s: stage prompt exceeds budget: %d bytes minimum, limit %d bytes (original %d bytes)", options.Stage, candidate.minimum, limit, candidate.original)
	}

	var directory string
	var path string
	cleanup := func() {
		if path != "" {
			os.Remove(path)
		}
		if directory != "" {
			os.Remove(filepath.Join(directory, contextFilename))
			os.Remove(directory)
		}
	}
	if candidate.attachment != "" {
		directory, err = os.MkdirTemp("", "factory-context-*")
		if err != nil {
			return ExecuteOptions{}, nil, fmt.Errorf("%s: create context directory: %w", options.Stage, err)
		}
		options.PromptAttachment = filepath.Join(directory, contextFilename)
		if err := os.WriteFile(options.PromptAttachment, []byte(candidate.attachment), 0600); err != nil {
			cleanup()
			return ExecuteOptions{}, nil, fmt.Errorf("%s: write prompt context attachment: %w", options.Stage, err)
		}
	}
	path, err = writePrompt(candidate.text)
	if err != nil {
		cleanup()
		return ExecuteOptions{}, nil, fmt.Errorf("%s: %w", options.Stage, err)
	}
	options.Prompt = candidate.text
	options.Args = slices.Clone(options.Args)
	options.Args[promptFlag+1] = path
	if len(candidate.moved) != 0 {
		message := fmt.Sprintf("%s: prompt reduced from %d to %d bytes (limit %d). Moved to read-only attachment: %s",
			options.Stage, candidate.original, len(candidate.text), limit, strings.Join(candidate.moved, ", "))
		if options.Log != nil {
			options.Log.Message(message)
		} else {
			fmt.Fprintln(os.Stderr, message)
		}
	}
	return options, cleanup, nil
}
