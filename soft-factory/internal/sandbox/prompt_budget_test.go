package sandbox

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"soft-factory/internal/config"
)

func TestFitStagePromptPreservesContext(t *testing.T) {
	evidence := changeSnapshot{Overview: "tracked.txt\n", Text: "tracked.txt\n" + strings.Repeat("patch\n", 30_000)}
	largeOverview := strings.Repeat("many-tracked-files.txt\n", 8000)
	documents := strings.Repeat("context\n", 20_000)
	const task = "Complete original task and plan"
	const reference = "/agent-sandbox-files/1/factory-context.txt"
	for _, tc := range []struct {
		name         string
		docs         string
		git          changeSnapshot
		wantMoved    int
		wantOverview bool
	}{
		{name: "small prompt", docs: "short", git: changeSnapshot{Text: "short Git evidence"}},
		{name: "patch overflow", docs: "short", git: evidence, wantMoved: 1, wantOverview: true},
		{name: "patch and documents overflow", docs: documents, git: evidence, wantMoved: 2, wantOverview: true},
		{name: "documents overflow", docs: documents, wantMoved: 1},
		{name: "overview overflow", docs: "short", git: changeSnapshot{Overview: largeOverview, Text: largeOverview + evidence.Text}, wantMoved: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			render := func(docs, git string) (string, error) {
				return fmt.Sprintf("%s\n%s\n%s", task, docs, git), nil
			}
			got, err := fitStagePrompt(stagePromptLimit, tc.docs, tc.git, reference, render)
			if err != nil || len(got.text) > stagePromptLimit || len(got.moved) != tc.wantMoved || !strings.Contains(got.text, task) {
				t.Fatalf("bytes=%d moved=%v err=%v", len(got.text), got.moved, err)
			}
			if tc.wantMoved == 0 {
				want, _ := render(tc.docs, tc.git.Text)
				if got.text != want || got.attachment != "" {
					t.Fatal("small prompt changed")
				}
				return
			}
			if !strings.Contains(got.text, reference) {
				t.Fatal("prompt lost its attachment reference")
			}
			if tc.git.Text != "" && !strings.Contains(got.attachment, tc.git.Text) {
				t.Fatal("attachment lost host Git evidence")
			}
			if tc.git.Overview != "" && strings.Contains(got.text, tc.git.Overview) != tc.wantOverview {
				t.Fatal("unexpected inline Git overview")
			}
			if len(tc.docs) > stagePromptLimit {
				if !strings.Contains(got.attachment, tc.docs) {
					t.Fatal("attachment lost supplementary documents")
				}
			} else if !strings.Contains(got.text, tc.docs) {
				t.Fatal("prompt lost inline supplementary documents")
			}
		})
	}
}

func TestPrepareStagePromptByteBoundary(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	for _, bytes := range []int{stagePromptLimit, stagePromptLimit + 1} {
		text := strings.Repeat("ñ", bytes/2) + strings.Repeat("x", bytes%2)
		options, cleanup, err := prepareStagePrompt(ExecuteOptions{
			Stage: config.StageImplementation, Args: []string{"run", "-f", ""},
		}, "", changeSnapshot{}, func(_, _ string) (string, error) { return text, nil })
		if bytes > stagePromptLimit {
			if err == nil || !strings.Contains(err.Error(), "114689 bytes") {
				t.Fatalf("expected a byte-counted rejection, got %v", err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		data, readErr := os.ReadFile(options.Args[2])
		cleanup()
		if readErr != nil || string(data) != text || options.Prompt != text {
			t.Fatalf("executed prompt did not match checked bytes: %v", readErr)
		}
	}
	entries, err := os.ReadDir(tmp)
	if err != nil || len(entries) != 0 {
		t.Fatalf("temporary prompt files remain: %v, %v", entries, err)
	}
}

func TestStagePromptBudgetSandboxOverhead(t *testing.T) {
	message := strings.Repeat("x", 20_000)
	args := []string{"resume", "--commitMessage", message, "--file", filepath.Join(t.TempDir(), "config.txt"), "--image=/host/mockup.png"}
	budget, reference := stagePromptBudget(args)
	want := linuxPromptBytes - sandboxPromptReserve - len(strconv.Quote(message)) - 2*len(strconv.Quote("config.txt")) - 128 -
		len("mockup.png") - 48
	if budget != want || reference != "/agent-sandbox-files/2/factory-context.txt" {
		t.Fatalf("budget=%d reference=%s, want %d bytes and attachment 2", budget, reference, want)
	}

	args = []string{"run", "-f", "", NoVerificationFlag}
	for range 100 {
		args = append(args, "--file="+strings.Repeat("a", 250))
	}
	budget, reference = stagePromptBudget(args)
	if budget >= stagePromptLimit || reference != "/agent-sandbox-files/101/factory-context.txt" {
		t.Fatalf("large manifest did not reduce budget or preserve numbering: budget=%d reference=%s", budget, reference)
	}
}

func TestPrepareStagePromptReportsSmallestAttempt(t *testing.T) {
	_, _, err := prepareStagePrompt(ExecuteOptions{
		Stage: config.StageImplementation, Args: []string{"run", "-f", ""},
	}, "doc", changeSnapshot{}, func(documents, _ string) (string, error) {
		return strings.Repeat("x", stagePromptLimit) + documents, nil
	})
	want := fmt.Sprintf("%d bytes minimum, limit %d bytes (original %d bytes)", stagePromptLimit+3, stagePromptLimit, stagePromptLimit+3)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("expected smallest attempted size, got %v", err)
	}
}
