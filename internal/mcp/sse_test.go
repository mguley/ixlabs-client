package mcp

import (
	"strings"
	"testing"
)

// FuzzReadEventStream feeds arbitrary bytes to the SSE reader, which parses
// whatever a server sends. Whatever the input, it must return the response
// to the request it waits for, or an error.
func FuzzReadEventStream(f *testing.F) {
	for _, seed := range []string{
		"data: {\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{}}\n\n",
		"id: 7\r\ndata: \r\n\r\n: keep-alive\r\n\r\nevent: message\r\ndata: {\"jsonrpc\":\"2.0\",\"id\":1,\r\ndata: \"result\":{}}",
		"data: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\"}\n\ndata: {\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"ping\"}\n\n",
		"data: {\"jsonrpc\":\"2.0\",\"id\":\"1\",\"error\":{\"code\":-32602,\"message\":\"nope\"}}\n\n",
		"data: {nope\n\n",
		"data\n\n",
		"",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, stream string) {
		msg, err := readEventStream(strings.NewReader(stream), 1)
		if err == nil && !msg.isResponseTo(1) {
			t.Errorf("readEventStream(%q) = %+v, want the response to request 1 or an error", stream, msg)
		}
	})
}
