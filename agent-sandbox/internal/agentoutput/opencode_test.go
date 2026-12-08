package agentoutput

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ernesto27/ai-tools/agent-sandbox/agentoutput"
)

// Fixtures are trimmed records from opencode 2.4.6 `run --format json --thinking`.
func TestOpencodeDecoder(t *testing.T) {
	zero, one := 0, 1
	free, cacheWrite := 0.0, int64(0)
	for _, tc := range []struct {
		name string
		line string
		want []Event
	}{
		{
			name: "step start",
			line: `{"type":"step_start","part":{"id":"prt_1","type":"step-start","snapshot":"0472df0"}}`,
		},
		{
			name: "agent text",
			line: `{"type":"text","part":{"id":"prt_2","type":"text","text":"done"}}`,
			want: []Event{{Kind: KindAgent, Subject: "done"}},
		},
		{
			name: "blank text",
			line: `{"type":"text","part":{"id":"prt_2","type":"text","text":"  "}}`,
		},
		{
			name: "reasoning",
			line: `{"type":"reasoning","part":{"id":"prt_3","type":"reasoning","text":"391 - 91 = 300."}}`,
			want: []Event{{Kind: KindThinking, Subject: "391 - 91 = 300."}},
		},
		{
			name: "completed shell command",
			line: `{"type":"tool_use","part":{"type":"tool","id":"call_1","tool":"shell","state":{"status":"completed",` +
				`"input":{"command":"echo hi > a.txt"},"output":"(no output, exit code 0)",` +
				`"metadata":{"metadata":{"status":"completed","exit":0}}}}}`,
			want: []Event{{ID: "call_1", Kind: KindCommand, Phase: PhaseCompleted, Subject: "echo hi > a.txt",
				Status: StatusCompleted, ExitCode: &zero}},
		},
		{
			name: "shell command with nonzero exit",
			line: `{"type":"tool_use","part":{"type":"tool","id":"call_2","tool":"shell","state":{"status":"completed",` +
				`"input":{"command":"cat missing.txt"},"output":"cat: missing.txt: No such file or directory\n",` +
				`"metadata":{"metadata":{"status":"completed","exit":1}}}}}`,
			want: []Event{{ID: "call_2", Kind: KindCommand, Phase: PhaseCompleted, Subject: "cat missing.txt",
				Status: StatusCompleted, ExitCode: &one, Output: "cat: missing.txt: No such file or directory\n"}},
		},
		{
			name: "rejected shell command",
			line: `{"type":"tool_use","part":{"type":"tool","id":"call_3","tool":"shell","state":{"status":"error",` +
				`"input":{"command":"echo hi > a.txt"},"error":"This non-interactive run cannot ask the user for permission."}}}`,
			want: []Event{{ID: "call_3", Kind: KindCommand, Phase: PhaseCompleted, Subject: "echo hi > a.txt",
				Status: StatusFailed, Output: "This non-interactive run cannot ask the user for permission."}},
		},
		{
			name: "file edit",
			line: `{"type":"tool_use","part":{"type":"tool","id":"call_4","tool":"edit","state":{"status":"completed",` +
				`"input":{"path":"a.txt","oldString":"hi","newString":"bye"},"output":"Edited a.txt (1 replacement)"}}}`,
			want: []Event{{ID: "call_4", Kind: KindFile, Phase: PhaseCompleted, Subject: "edit a.txt",
				Status: StatusCompleted}},
		},
		{
			name: "file write",
			line: `{"type":"tool_use","part":{"type":"tool","id":"call_5","tool":"write","state":{"status":"completed",` +
				`"input":{"path":"a.txt","content":"hi\n"},"output":"Wrote a.txt"}}}`,
			want: []Event{{ID: "call_5", Kind: KindFile, Phase: PhaseCompleted, Subject: "write a.txt",
				Status: StatusCompleted}},
		},
		{
			name: "failed read",
			line: `{"type":"tool_use","part":{"type":"tool","id":"call_6","tool":"read","state":{"status":"error",` +
				`"input":{"path":"a.txt"},"error":"File not found: a.txt"}}}`,
			want: []Event{{ID: "call_6", Kind: KindTool, Phase: PhaseCompleted, Subject: "read a.txt",
				Status: StatusFailed, Output: "File not found: a.txt"}},
		},
		{
			name: "tool without path",
			line: `{"type":"tool_use","part":{"type":"tool","id":"call_7","tool":"grep","state":{"status":"completed",` +
				`"input":{"pattern":"TODO"},"output":"3 matches"}}}`,
			want: []Event{{ID: "call_7", Kind: KindTool, Phase: PhaseCompleted, Subject: "grep",
				Status: StatusCompleted}},
		},
		{
			name: "step usage",
			line: `{"type":"step_finish","part":{"type":"step-finish","reason":"tool-calls","cost":0,` +
				`"tokens":{"input":157,"output":39,"reasoning":41,"cache":{"read":9216,"write":0}}}}`,
			want: []Event{{Kind: KindUsage, Usage: &agentoutput.TokenUsage{
				InputTokens: 9373, CachedInputTokens: 9216, OutputTokens: 80, TotalTokens: 9453,
				CacheWriteInputTokens: &cacheWrite, TotalCostUSD: &free,
			}}},
		},
		{
			name: "step without usage",
			line: `{"type":"step_finish","part":{"type":"step-finish","reason":"stop"}}`,
		},
		{
			name: "run error",
			line: `{"type":"error","error":{"type":"provider.no-route","message":"Model unavailable: openrouter/deepseek/no-such-model"}}`,
			want: []Event{{Kind: KindFailure, Subject: "Model unavailable: openrouter/deepseek/no-such-model"}},
		},
		{
			name: "run error without message",
			line: `{"type":"error","error":{"type":"provider.no-route"}}`,
			want: []Event{{Kind: KindFailure, Subject: "opencode reported an error"}},
		},
		{
			name: "unknown event",
			line: `{"type":"session_compacted","part":{}}`,
			want: []Event{{Kind: KindNotice, Subject: "Unsupported opencode event: session_compacted"}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			events, err := NewOpencodeDecoder().Decode([]byte(tc.line))
			require.NoError(t, err)
			require.Equal(t, tc.want, events)
		})
	}
}

func TestOpencodeDecoderInvalidRecords(t *testing.T) {
	for _, tc := range []struct{ name, line, want string }{
		{"missing type", `{"part":{}}`, "missing event type"},
		{"invalid JSON", `{broken`, "invalid character 'b' looking for beginning of object key string"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewOpencodeDecoder().Decode([]byte(tc.line))
			require.EqualError(t, err, tc.want)
		})
	}
}

func TestOpencodeDecoderExitStatus(t *testing.T) {
	for _, tc := range []struct {
		name  string
		lines []string
		want  int
	}{
		{"no records", nil, 0},
		{"finished", []string{`{"type":"step_finish","part":{"reason":"stop"}}`}, 0},
		{"run error", []string{`{"type":"error","error":{"message":"boom"}}`}, 1},
		{"output limit", []string{`{"type":"step_finish","part":{"reason":"length"}}`}, 1},
		{"later step finishes after error", []string{
			`{"type":"error","error":{"message":"boom"}}`,
			`{"type":"step_finish","part":{"reason":"stop"}}`,
		}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			decoder := NewOpencodeDecoder()
			for _, line := range tc.lines {
				_, err := decoder.Decode([]byte(line))
				require.NoError(t, err)
			}
			require.Equal(t, tc.want, decoder.ExitStatus())
		})
	}
}

func TestOpencodeWriterFeed(t *testing.T) {
	require.Equal(t, AgentOpencode, NewOpencodeDecoder().Name())
}
