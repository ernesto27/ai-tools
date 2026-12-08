package main

import (
	"bytes"
	"errors"
	"io"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ernesto27/ai-tools/agent-sandbox/internal/agentoutput"
)

// Normalize wall-clock timestamps so expectations remain stable across runs.
func auditText(text string) string {
	return regexp.MustCompile(`(?m)^\d{2}:\d{2}:\d{2}  `).ReplaceAllString(text, "TIME  ")
}

func TestAgentOutputFormatter(t *testing.T) {
	const separator = "---------------------------------------------\n"
	const usageInput = `{"type":"turn.completed","usage":{"input_tokens":24763,"cached_input_tokens":24448,"output_tokens":122}}`
	const usageOutput = `{"type":"usage","agent":"codex","usage":{"input_tokens":24763,"cached_input_tokens":24448,"output_tokens":122,"total_tokens":24885}}` + "\n"
	const claudeUsageInput = `{"type":"result","usage":{"input_tokens":300,"cache_read_input_tokens":1000,"cache_creation_input_tokens":200,"output_tokens":100}}`
	const claudeUsageOutput = `{"type":"usage","agent":"claude","usage":{"input_tokens":1500,"cached_input_tokens":1000,"output_tokens":100,"total_tokens":1600}}` + "\n"
	for _, tc := range []struct{ name, agent, input, want string }{
		{"claude usage", agentoutput.AgentClaude, claudeUsageInput + "\n", claudeUsageOutput},
		{"claude usage without newline", agentoutput.AgentClaude, claudeUsageInput, claudeUsageOutput},
		{"claude multiple results", agentoutput.AgentClaude, claudeUsageInput + "\n" + claudeUsageInput + "\n", claudeUsageOutput + claudeUsageOutput},
		{"claude zero usage", agentoutput.AgentClaude, `{"type":"result","usage":{}}` + "\n", `{"type":"usage","agent":"claude","usage":{"input_tokens":0,"cached_input_tokens":0,"output_tokens":0,"total_tokens":0}}` + "\n"},
		{"claude null usage", agentoutput.AgentClaude, `{"type":"result","usage":null}` + "\n", ""},
		{"claude text and usage", agentoutput.AgentClaude, `{"type":"result","result":"done","usage":{"input_tokens":300,"cache_read_input_tokens":1000,"cache_creation_input_tokens":200,"output_tokens":100}}` + "\n", "TIME    AGENT\n            done\n\n" + claudeUsageOutput},
		{"claude error and usage", agentoutput.AgentClaude, `{"type":"result","is_error":true,"errors":["stopped"],"usage":{"input_tokens":300,"cache_read_input_tokens":1000,"cache_creation_input_tokens":200,"output_tokens":100}}` + "\n", "TIME  ! FAILED\n            stopped\n\n" + claudeUsageOutput},
		{"codex usage", agentoutput.AgentCodex, usageInput + "\n", usageOutput},
		{"codex usage without newline", agentoutput.AgentCodex, usageInput, usageOutput},
		{"codex multiple turns", agentoutput.AgentCodex, usageInput + "\n" + usageInput + "\n", usageOutput + usageOutput},
		{"codex zero usage", agentoutput.AgentCodex, `{"type":"turn.completed","usage":{"input_tokens":0,"cached_input_tokens":0,"output_tokens":0}}` + "\n", `{"type":"usage","agent":"codex","usage":{"input_tokens":0,"cached_input_tokens":0,"output_tokens":0,"total_tokens":0}}` + "\n"},
		{"codex missing usage", agentoutput.AgentCodex, `{"type":"turn.completed"}` + "\n", ""},
		{"codex null usage", agentoutput.AgentCodex, `{"type":"turn.completed","usage":null}` + "\n", ""},
		{"claude message", agentoutput.AgentClaude, `{"type":"result","result":"done"}` + "\n", "TIME    AGENT\n            done\n\n"},
		{"codex message", agentoutput.AgentCodex, `{"type":"item.completed","item":{"type":"agent_message","text":"done"}}` + "\n", "TIME    AGENT\n            done\n\n"},
		{"initialization", agentoutput.AgentClaude, `{"type":"system","subtype":"init","tools":["Bash","Read"],"model":"sonnet"}` + "\n", ""},
		{"partial events", agentoutput.AgentClaude, "{\"type\":\"stream_event\"}\n{\"type\":\"result\"}\n", ""},
		{"diagnostic", agentoutput.AgentClaude, "diagnostic\n\n", "TIME  ! OUTPUT\n            Unrecognized claude output: invalid character 'd' looking for beginning of value\n            diagnostic\n\n"},
		{"final without newline", agentoutput.AgentClaude, `{"type":"result","result":"done"}`, "TIME    AGENT\n            done\n\n"},
		{"missing type", agentoutput.AgentClaude, `{"is_error":true}`, "TIME  ! OUTPUT\n            Unrecognized claude output: missing message type\n            {\"is_error\":true}\n\n"},
		{"unfinished final", agentoutput.AgentClaude, `{"type":`, "TIME  ! OUTPUT\n            Unrecognized claude output: unexpected end of JSON input\n            {\"type\":\n\n"},
		{"pi usage and assistant text", agentoutput.AgentPi,
			`{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"done"}],"usage":{"input":10,"output":3,"cacheRead":4,"cacheWrite":0,"cost":{"total":0}}}}`,
			"TIME    AGENT\n            done\n\n" +
				`{"type":"usage","agent":"pi","usage":{"input_tokens":14,"cached_input_tokens":4,"output_tokens":3,"total_tokens":17,"total_cost_usd":0,"cache_write_input_tokens":0}}` + "\n"},
		{"pi partial text and prompt", agentoutput.AgentPi,
			"{\"type\":\"message_update\"}\n" +
				`{"type":"message_end","message":{"role":"user","content":"inspect"}}` + "\n", ""},
		{"pi failed tool without a start", agentoutput.AgentPi,
			`{"type":"tool_execution_end","toolCallId":"one","toolName":"bash","result":{"content":[{"type":"text","text":"command failed"}]},"isError":true}`,
			"TIME  ! FAILED\n            bash\n            failed\n            command failed\n\n"},
		{"opencode command, text and usage", agentoutput.AgentOpencode,
			`{"type":"tool_use","part":{"type":"tool","id":"call_1","tool":"shell","state":{"status":"completed","input":{"command":"echo hi"},"output":"hi","metadata":{"metadata":{"exit":0}}}}}` + "\n" +
				`{"type":"text","part":{"type":"text","text":"done"}}` + "\n" +
				`{"type":"step_finish","part":{"reason":"stop","cost":0,"tokens":{"input":10,"output":3,"reasoning":2,"cache":{"read":4,"write":0}}}}`,
			"TIME  + RESULT\n            echo hi\n            exit 0\n\n" +
				"TIME    AGENT\n            done\n\n" +
				`{"type":"usage","agent":"opencode","usage":{"input_tokens":14,"cached_input_tokens":4,"output_tokens":5,"total_tokens":19,"total_cost_usd":0,"cache_write_input_tokens":0}}` + "\n"},
		{"opencode run error", agentoutput.AgentOpencode,
			`{"type":"error","error":{"type":"provider.no-route","message":"Model unavailable: deepseek/missing"}}`,
			"TIME  ! FAILED\n            Model unavailable: deepseek/missing\n\n"},
		{"empty", agentoutput.AgentClaude, "", ""},
	} {
		for _, chunk := range []struct {
			name string
			size int
		}{{"byte chunks", 1}, {"large chunks", 4096}} {
			t.Run(tc.name+"/"+chunk.name, func(t *testing.T) {
				var out bytes.Buffer
				writer, _ := agentOutputFormatter(tc.agent)(&out, "fix-login")
				for offset := 0; offset < len(tc.input); offset += chunk.size {
					end := min(offset+chunk.size, len(tc.input))
					{
						n, err := writer.Write([]byte(tc.input[offset:end]))
						require.Equal(t, end-offset, n)
						require.NoError(t, err)
					}
				}
				require.NoError(t, writer.Close())
				want := tc.agent + " / fix-login\n" + separator + tc.want + separator
				require.Equal(t, want, auditText(out.String()))
				before := out.String()
				require.NoError(t, writer.Close())
				require.Equal(t, before, out.String())
				{
					_, err := writer.Write([]byte("more"))
					require.ErrorIs(t, err, io.ErrClosedPipe)
				}
			})
		}
	}
	require.Nil(t, agentOutputFormatter("unknown"))
}

func TestAgentOutputFormatterStreamsLargeEvents(t *testing.T) {
	var out bytes.Buffer
	writer, _ := agentOutputFormatter(agentoutput.AgentClaude)(&out, "fix-login")
	header := out.String()
	message := "你好" + strings.Repeat("x", 128*1024)
	input := `{"type":"result","result":"` + message + `"}`
	{
		_, err := writer.Write([]byte(input))
		require.NoError(t, err)
	}
	require.Equal(t, header, out.String())
	{
		_, err := writer.Write([]byte("\n"))
		require.NoError(t, err)
	}
	require.Equal(t, header+"TIME    AGENT\n            "+message+"\n\n", auditText(out.String()))
	before := out.String()
	{
		_, err := writer.Write([]byte(`{"type":`))
		require.NoError(t, err)
	}
	require.Equal(t, before, out.String())
	require.NoError(t, writer.Close())
	require.Contains(t, out.String()[len(before):], "! OUTPUT\n            Unrecognized claude output: unexpected end of JSON input\n            {\"type\":\n")
}

type shortAuditOutput struct{}

func (shortAuditOutput) Write(p []byte) (int, error) { return len(p) - 1, nil }

// Allow the header through, then inject a failure during an event or EOF flush.
type switchAuditOutput struct{ destination io.Writer }

func (w *switchAuditOutput) Write(p []byte) (int, error) { return w.destination.Write(p) }

func TestAgentOutputFormatterOutputFailures(t *testing.T) {
	failure := errors.New("output unavailable")
	for _, tc := range []struct {
		name string
		out  io.Writer
		want error
	}{
		{"error", failedTranscript{failure}, failure},
		{"short write", shortAuditOutput{}, io.ErrShortWrite},
	} {
		for _, phase := range []string{"header", "write", "close"} {
			t.Run(tc.name+"/"+phase, func(t *testing.T) {
				out := &switchAuditOutput{destination: io.Discard}
				if phase == "header" {
					out.destination = tc.out
				}
				writer, _ := agentOutputFormatter(agentoutput.AgentClaude)(out, "fix-login")
				out.destination = tc.out
				input := `{"type":"result","result":"done"}`
				if phase != "close" {
					input += "\n"
				}
				_, err := writer.Write([]byte(input))
				if phase == "close" {
					require.NoError(t, err)
				} else {
					require.ErrorIs(t, err, tc.want)
					{
						_, err := writer.Write([]byte("more"))
						require.ErrorIs(t, err, tc.want)
					}
				}
				require.ErrorIs(t, writer.Close(), tc.want)
			})
		}
	}
}

func TestFormattedClaudeOutputInLiveBridge(t *testing.T) {
	var log bytes.Buffer
	bridge := &liveBridge{log: &log}
	writer, _ := agentOutputFormatter(agentoutput.AgentClaude)(bridge, "fix-login")
	{
		_, err := writer.Write([]byte("{\"type\":\"result\",\"result\":\"done\"}\n"))
		require.NoError(t, err)
	}
	text, _ := bridge.drain(false)
	want := "claude / fix-login\n---------------------------------------------\nTIME    AGENT\n            done\n\n"
	require.Equal(t, want, auditText(text))
	require.Equal(t, text, log.String())
	require.NoError(t, writer.Close())
	footer, _ := bridge.drain(false)
	require.Equal(t, "---------------------------------------------\n", footer)
	require.Equal(t, text+footer, log.String())
}

func TestPiLiveOutput(t *testing.T) {
	for _, mode := range []string{"CLI", "TUI"} {
		t.Run(mode, func(t *testing.T) {
			var log bytes.Buffer
			bridge := &liveBridge{log: &log}
			var out io.Writer = &log
			if mode == "TUI" {
				out = bridge
			}
			writer, _ := agentOutputFormatter(agentoutput.AgentPi)(out, "hello")
			start := `{"type":"tool_execution_start","toolCallId":"one","toolName":"write","args":{"path":"hello.txt"}}`
			_, err := io.WriteString(writer, start+"\n")
			require.NoError(t, err)
			require.Contains(t, auditText(log.String()), "TIME  > TOOL\n            write hello.txt")
			if mode == "TUI" {
				text, _ := bridge.drain(false)
				require.Equal(t, log.String(), text)
			}

			end := `{"type":"tool_execution_end","toolCallId":"one","toolName":"write","result":{"content":[]},"isError":false}`
			message := `{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"Created hello.txt."}],"stopReason":"stop"}}`
			_, err = io.WriteString(writer, end+"\n"+message+"\n")
			require.NoError(t, err)
			require.Contains(t, auditText(log.String()), "TIME  * FILE\n            write hello.txt")
			require.Equal(t, 1, strings.Count(log.String(), "Created hello.txt."))
			if mode == "TUI" {
				text, _ := bridge.drain(false)
				require.Contains(t, text, "Created hello.txt.")
			}
			require.NoError(t, writer.Close())
		})
	}
}

func TestPiInterleavedCommandResults(t *testing.T) {
	var output bytes.Buffer
	writer, _ := agentOutputFormatter(agentoutput.AgentPi)(&output, "review")
	records := []string{
		`{"type":"tool_execution_start","toolCallId":"one","toolName":"bash","args":{"command":"false"}}`,
		`{"type":"tool_execution_start","toolCallId":"two","toolName":"bash","args":{"command":"true"}}`,
		`{"type":"tool_execution_end","toolCallId":"one","toolName":"bash","result":{"content":[{"type":"text","text":"command failed"}]},"isError":true}`,
		`{"type":"tool_execution_end","toolCallId":"two","toolName":"bash","result":{"content":[]},"isError":false}`,
	}
	_, err := io.WriteString(writer, strings.Join(records, "\n")+"\n")
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	transcript := auditText(output.String())
	require.Contains(t, transcript, "TIME  ! FAILED\n            false\n")
	require.Contains(t, transcript, "TIME  + RESULT\n            true\n")
}

func TestPiStatusSurvivesWriterWrapping(t *testing.T) {
	var output bytes.Buffer
	writer, finalStatus := agentOutputFormatter(agentoutput.AgentPi)(&output, "review")
	wrapped := struct{ io.WriteCloser }{writer}
	// Docker closes the writer before the runtime checks the final status.
	record := `{"type":"message_end","message":{"role":"assistant","stopReason":"error"}}`
	_, err := io.WriteString(wrapped, record)
	require.NoError(t, err)
	require.NoError(t, wrapped.Close())
	require.Contains(t, output.String(), "! FAILED")
	require.Equal(t, 1, finalStatus())
}
