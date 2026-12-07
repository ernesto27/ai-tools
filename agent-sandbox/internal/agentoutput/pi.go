package agentoutput

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/ernesto27/ai-tools/agent-sandbox/agentoutput"
)

type PiDecoder struct {
	exitStatus   int
	toolSubjects map[string]string
}

func NewPiDecoder() *PiDecoder       { return &PiDecoder{} }
func (*PiDecoder) Name() string      { return AgentPi }
func (d *PiDecoder) ExitStatus() int { return d.exitStatus }

type piContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type piUsage struct {
	Input      int64  `json:"input"`
	Output     int64  `json:"output"`
	CacheRead  int64  `json:"cacheRead"`
	CacheWrite *int64 `json:"cacheWrite"`
	Cost       struct {
		Total *float64 `json:"total"`
	} `json:"cost"`
}

type piEvent struct {
	Type    string                     `json:"type"`
	Message json.RawMessage            `json:"message"`
	ToolID  string                     `json:"toolCallId"`
	Tool    string                     `json:"toolName"`
	Args    map[string]json.RawMessage `json:"args"`
	Result  struct {
		Content []piContent `json:"content"`
	} `json:"result"`
	IsError bool `json:"isError"`
}

func (d *PiDecoder) Decode(line []byte) ([]Event, error) {
	var record piEvent
	if err := json.Unmarshal(line, &record); err != nil {
		return nil, err
	}
	switch record.Type {
	case "":
		return nil, errors.New("missing event type")
	case "message_end":
		return d.message(record.Message)
	case "tool_execution_start":
		event := record.tool()
		if event.ID != "" {
			if d.toolSubjects == nil {
				d.toolSubjects = make(map[string]string)
			}
			d.toolSubjects[event.ID] = event.Subject
		}
		return []Event{event}, nil
	case "tool_execution_end":
		event := record.tool()
		// Pi sends the command and path arguments on the start event.
		if subject, ok := d.toolSubjects[event.ID]; ok {
			event.Subject = subject
			delete(d.toolSubjects, event.ID)
		}
		return []Event{event}, nil
	case "session", "agent_start", "agent_end", "agent_settled", "turn_start", "turn_end",
		"message_start", "message_update", "tool_execution_update", "queue_update",
		"entry_appended", "session_info_changed", "thinking_level_changed",
		"compaction_start", "compaction_end", "auto_retry_start", "auto_retry_end",
		"summarization_retry_scheduled", "summarization_retry_attempt_start", "summarization_retry_finished":
		return nil, nil
	default:
		return []Event{{Kind: KindNotice, Subject: "Unsupported pi event: " + record.Type}}, nil
	}
}

func (d *PiDecoder) message(raw json.RawMessage) ([]Event, error) {
	var header struct {
		Role string `json:"role"`
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		return nil, err
	}
	if header.Role != "assistant" {
		return nil, nil
	}

	var message struct {
		Content      []piContent `json:"content"`
		StopReason   string      `json:"stopReason"`
		ErrorMessage string      `json:"errorMessage"`
		Usage        *piUsage    `json:"usage"`
	}
	if err := json.Unmarshal(raw, &message); err != nil {
		return nil, err
	}
	d.exitStatus = 0
	var events []Event
	if message.StopReason != "error" && message.StopReason != "aborted" {
		if text := piText(message.Content); text != "" {
			events = append(events, Event{Kind: KindAgent, Subject: text})
		}
	}
	switch message.StopReason {
	case "error", "aborted", "length":
		d.exitStatus = 1
		detail := message.ErrorMessage
		if detail == "" {
			detail = "Pi request " + message.StopReason
			if message.StopReason == "length" {
				detail = "Pi response reached the model's output token limit"
			}
		}
		events = append(events, Event{Kind: KindFailure, Subject: detail})
	}
	if usage := message.Usage; usage != nil {
		input := usage.Input + usage.CacheRead
		if usage.CacheWrite != nil {
			input += *usage.CacheWrite
		}
		events = append(events, Event{Kind: KindUsage, Usage: &agentoutput.TokenUsage{
			InputTokens: input, CachedInputTokens: usage.CacheRead,
			OutputTokens: usage.Output, TotalTokens: input + usage.Output,
			CacheWriteInputTokens: usage.CacheWrite, TotalCostUSD: usage.Cost.Total,
		}})
	}
	return events, nil
}

func (p piEvent) tool() Event {
	event := Event{ID: p.ToolID, Kind: KindTool, Subject: p.Tool}
	switch p.Tool {
	case "bash":
		event.Kind = KindCommand
		if command := jsonString(p.Args["command"]); command != "" {
			event.Subject = command
		}
	case "write", "edit":
		event.Kind = KindFile
	}
	if path := jsonString(p.Args["path"]); path != "" && event.Kind != KindCommand {
		event.Subject += " " + path
	}
	if p.Type == "tool_execution_start" {
		event.Phase = PhaseStarted
		event.Status = StatusRunning
		return event
	}
	event.Phase = PhaseCompleted
	event.Status = StatusCompleted
	if p.IsError {
		event.Status = StatusFailed
		event.Output = piText(p.Result.Content)
	}
	return event
}

func piText(blocks []piContent) string {
	var text []string
	for _, block := range blocks {
		if block.Type == "text" && strings.TrimSpace(block.Text) != "" {
			text = append(text, block.Text)
		}
	}
	return strings.Join(text, "\n")
}
