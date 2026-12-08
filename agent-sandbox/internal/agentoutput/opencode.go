package agentoutput

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/ernesto27/ai-tools/agent-sandbox/agentoutput"
)

// OpencodeDecoder reads `opencode run --format json` from opencode 2.x.
// opencode reports each tool once, after it finishes, so there is no started
// event to correlate.
type OpencodeDecoder struct{ exitStatus int }

func NewOpencodeDecoder() *OpencodeDecoder { return &OpencodeDecoder{} }
func (*OpencodeDecoder) Name() string      { return AgentOpencode }
func (d *OpencodeDecoder) ExitStatus() int { return d.exitStatus }

type opencodeEvent struct {
	Type  string          `json:"type"`
	Part  opencodePart    `json:"part"`
	Error json.RawMessage `json:"error"`
}

type opencodePart struct {
	ID     string   `json:"id"`
	Tool   string   `json:"tool"`
	Text   string   `json:"text"`
	Reason string   `json:"reason"`
	Cost   *float64 `json:"cost"`
	State  struct {
		Status   string                     `json:"status"`
		Input    map[string]json.RawMessage `json:"input"`
		Output   string                     `json:"output"`
		Error    string                     `json:"error"`
		Metadata struct {
			Metadata struct {
				Exit *int `json:"exit"`
			} `json:"metadata"`
		} `json:"metadata"`
	} `json:"state"`
	Tokens *struct {
		Input     int64 `json:"input"`
		Output    int64 `json:"output"`
		Reasoning int64 `json:"reasoning"`
		Cache     struct {
			Read  int64 `json:"read"`
			Write int64 `json:"write"`
		} `json:"cache"`
	} `json:"tokens"`
}

func (d *OpencodeDecoder) Decode(line []byte) ([]Event, error) {
	var record opencodeEvent
	if err := json.Unmarshal(line, &record); err != nil {
		return nil, err
	}
	switch record.Type {
	case "":
		return nil, errors.New("missing event type")
	case "text":
		return opencodeText(KindAgent, record.Part.Text), nil
	case "reasoning":
		return opencodeText(KindThinking, record.Part.Text), nil
	case "tool_use":
		return []Event{record.Part.tool()}, nil
	case "step_finish":
		return d.finish(record.Part), nil
	case "error":
		// An error ends the run even if a later step reports a normal finish.
		d.exitStatus = 1
		message := errorMessage(record.Error)
		if message == "" {
			message = "opencode reported an error"
		}
		return []Event{{Kind: KindFailure, Subject: message}}, nil
	case "step_start":
		return nil, nil
	default:
		return []Event{{Kind: KindNotice, Subject: "Unsupported opencode event: " + record.Type}}, nil
	}
}

func (p opencodePart) tool() Event {
	event := Event{ID: p.ID, Kind: KindTool, Subject: p.Tool, Phase: PhaseCompleted, Status: StatusCompleted}
	switch p.Tool {
	case "shell":
		event.Kind = KindCommand
		if command := jsonString(p.State.Input["command"]); command != "" {
			event.Subject = command
		}
		event.ExitCode = p.State.Metadata.Metadata.Exit
	case "write", "edit":
		event.Kind = KindFile
	}
	if path := jsonString(p.State.Input["path"]); path != "" && event.Kind != KindCommand {
		event.Subject += " " + path
	}
	switch {
	case p.State.Status == "error":
		event.Status = StatusFailed
		event.Output = p.State.Error
	case event.failed():
		// A nonzero exit is still a completed tool; its output explains why.
		event.Output = p.State.Output
	}
	return event
}

// finish reports usage per step because opencode has no run-level total.
func (d *OpencodeDecoder) finish(p opencodePart) []Event {
	if p.Reason == "length" {
		d.exitStatus = 1
	}
	if p.Tokens == nil {
		return nil
	}
	t := p.Tokens
	input := t.Input + t.Cache.Read + t.Cache.Write
	output := t.Output + t.Reasoning
	write := t.Cache.Write
	return []Event{{Kind: KindUsage, Usage: &agentoutput.TokenUsage{
		InputTokens: input, CachedInputTokens: t.Cache.Read,
		OutputTokens: output, TotalTokens: input + output,
		CacheWriteInputTokens: &write, TotalCostUSD: p.Cost,
	}}}
}

func opencodeText(kind Kind, text string) []Event {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	return []Event{{Kind: kind, Subject: text}}
}
