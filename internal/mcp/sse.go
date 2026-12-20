package mcp

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"strings"
)

// readEventStream reads an SSE stream until it finds the JSON-RPC response to
// the request with the given ID. The messages before it, such as progress
// notifications, log messages and server requests, are skipped.
func readEventStream(r io.Reader, id int64) (rpcMessage, error) {
	for data, err := range eventData(r) {
		if err != nil {
			return rpcMessage{}, err
		}
		var msg rpcMessage
		if err := json.Unmarshal([]byte(data), &msg); err != nil {
			return rpcMessage{}, fmt.Errorf("decode SSE event: %w", err)
		}
		if msg.isResponseTo(id) {
			return msg, nil
		}
	}
	return rpcMessage{}, errors.New("event stream ended without a response")
}

// eventData yields the data of each event in the SSE stream r, with the lines
// of multi-line data joined by "\n". Events without data, such as the one a
// server sends to prime the stream, are skipped. A read error ends the
// sequence.
func eventData(r io.Reader) iter.Seq2[string, error] {
	return func(yield func(string, error) bool) {
		sc := bufio.NewScanner(r) // also drops the \r of \r\n line endings
		sc.Buffer(nil, maxResponseBytes)
		var data strings.Builder
		// flush yields the event read so far, if it has data, and reports
		// whether to go on.
		flush := func() bool {
			if data.Len() == 0 {
				return true
			}
			event := data.String()
			data.Reset()
			return yield(event, nil)
		}
		for sc.Scan() {
			line := sc.Text()
			if line == "" { // a blank line ends the event
				if !flush() {
					return
				}
				continue
			}
			// Comments (":...") and the event, id and retry fields carry
			// nothing this client needs.
			if field, value, _ := strings.Cut(line, ":"); field == "data" {
				if data.Len() > 0 {
					data.WriteByte('\n')
				}
				data.WriteString(strings.TrimPrefix(value, " "))
			}
		}
		if err := sc.Err(); err != nil {
			yield("", err)
			return
		}
		flush() // the stream may end without a blank line after its last event
	}
}
