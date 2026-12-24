package main

import "testing"

func TestProtocolSignal(t *testing.T) {
	for _, c := range []struct{ method, kind, want string }{
		{"turn/started", "", "received"},
		{"item/started", "fileChange", "editing"},
		{"item/started", "commandExecution", "working"},
		{"item/started", "mcpToolCall", "working"},
		{"item/completed", "commandExecution", "activity"},
		{"item/commandExecution/outputDelta", "", "activity"},
		{"item/started", "reasoning", ""},
		{"item/agentMessage/delta", "", ""},
		{"unknown", "", ""},
	} {
		p := Row{"item": map[string]any{"type": c.kind, "text": "private content"}}
		if got := protocolSignal(c.method, p); got != c.want {
			t.Errorf("%s/%s: got %q", c.method, c.kind, got)
		}
	}
}
