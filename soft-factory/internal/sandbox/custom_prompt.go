package sandbox

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// CustomPromptDir holds project prompts that replace bundled stage instructions.
const CustomPromptDir = "custom-prompts"

// CodeReviewPromptFile is the only recognized name for the code review override.
// Files with any other name are ignored.
const CodeReviewPromptFile = "code-review.md"

// SecurityReviewPromptFile is the only recognized name for the security review override.
// Files with any other name are ignored.
const SecurityReviewPromptFile = "security-review.md"

// ReviewChangesPromptFile is the only recognized name for the final change
// walkthrough override. Files with any other name are ignored.
const ReviewChangesPromptFile = "review-changes.md"

// CustomPrompt is a project prompt that replaces a bundled template and skill.
type CustomPrompt struct {
	Path    string
	Content string
}

// CustomPrompts holds the overrides found in custom-prompts/, one per stage.
// A nil field keeps that stage's bundled prompt.
type CustomPrompts struct {
	CodeReview     *CustomPrompt
	SecurityReview *CustomPrompt
	ReviewChanges  *CustomPrompt
}

// LoadCustomPrompt returns nil when the conventional file does not exist,
// so the bundled prompt stays in use.
func LoadCustomPrompt(projectDir, name string) (*CustomPrompt, error) {
	path := filepath.Join(projectDir, CustomPromptDir, name)
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("inspect custom prompt %q: %w", path, err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("custom prompt %q must be a file", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read custom prompt %q: %w", path, err)
	}
	if strings.TrimSpace(string(data)) == "" {
		return nil, fmt.Errorf("custom prompt %q must not be empty", path)
	}
	return &CustomPrompt{Path: path, Content: string(data)}, nil
}
