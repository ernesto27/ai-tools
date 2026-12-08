package main

import (
	"io"

	"github.com/ernesto27/ai-tools/agent-sandbox/internal/agentoutput"
)

func agentOutputFormatter(name string) func(io.Writer, string) (io.WriteCloser, func() int) {
	var newDecoder func() agentoutput.Decoder
	switch name {
	case agentoutput.AgentCodex:
		newDecoder = func() agentoutput.Decoder { return agentoutput.NewCodexDecoder() }
	case agentoutput.AgentClaude:
		newDecoder = func() agentoutput.Decoder { return agentoutput.NewClaudeDecoder() }
	case agentoutput.AgentPi:
		newDecoder = func() agentoutput.Decoder { return agentoutput.NewPiDecoder() }
	case agentoutput.AgentOpencode:
		newDecoder = func() agentoutput.Decoder { return agentoutput.NewOpencodeDecoder() }
	default:
		return nil
	}
	return func(out io.Writer, branch string) (io.WriteCloser, func() int) {
		writer := agentoutput.New(out, branch, newDecoder())
		return writer, writer.ExitStatus
	}
}
