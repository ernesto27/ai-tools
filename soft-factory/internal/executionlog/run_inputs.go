package executionlog

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const RunInputsFilename = "run-inputs.json"

// RunInputs records the original task and selected invocation inputs.
type RunInputs struct {
	Task           string   `json:"task"`
	Override       bool     `json:"override"`
	Images         []string `json:"images"`
	Reviewers      []string `json:"reviewers"`
	NoVerification bool     `json:"noVerification"`
}

// Save publishes the input record in a newly created workflow log directory.
func (inputs RunInputs) Save(dir string) error {
	if inputs.Images == nil {
		inputs.Images = []string{}
	}
	if inputs.Reviewers == nil {
		inputs.Reviewers = []string{}
	}

	path := filepath.Join(dir, RunInputsFilename)
	file, err := os.CreateTemp(dir, ".run-inputs-*")
	if err != nil {
		return fmt.Errorf("create temporary file for %q: %w", path, err)
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if err := publishRecord(file, path, inputs); err != nil {
		return fmt.Errorf("save run inputs %q: %w", path, err)
	}
	return nil
}

// NewRunInputs loads a saved input record. An empty log path or a log without
// an input record returns nil.
func NewRunInputs(dir string) (*RunInputs, error) {
	if dir == "" {
		return nil, nil
	}
	path := filepath.Join(dir, RunInputsFilename)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read run inputs %q: %w", path, err)
	}

	var decoded struct {
		RunInputs
		Task *string `json:"task"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, fmt.Errorf("decode run inputs %q: %w", path, err)
	}
	if decoded.Task == nil {
		return nil, fmt.Errorf("decode run inputs %q: task must be a string", path)
	}
	decoded.RunInputs.Task = *decoded.Task
	return &decoded.RunInputs, nil
}
