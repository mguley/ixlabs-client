package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
)

// jsonrpcVersion is the jsonrpc member of every message.
const jsonrpcVersion = "2.0"

// maxResponseBytes caps how much of a response body the client reads, so that
// a misbehaving server can't exhaust memory. Labs pages large results, such
// as playground manifests, so real responses stay far below this.
const maxResponseBytes = 32 << 20

// rpcRequest is a JSON-RPC request: a message that gets a response.
type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params"`
}

// rpcNotification is a JSON-RPC notification: a message without an ID, which
// gets no response.
type rpcNotification struct {
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
}

// rpcMessage is a message from the server: a response (an ID with a Result or
// an Error), a request (an ID with a Method) or a notification (a Method
// only).
type rpcMessage struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Result json.RawMessage `json:"result"`
	Error  *RPCError       `json:"error"`
}

// isResponseTo reports whether m is the response to the request with the
// given ID. Servers echo the ID as it was sent, a number; its string form is
// accepted too.
func (m rpcMessage) isResponseTo(id int64) bool {
	got := strings.Trim(string(bytes.TrimSpace(m.ID)), `"`)
	return m.Method == "" && got == strconv.FormatInt(id, 10)
}

// readResponse returns the result of the JSON-RPC request with the given ID
// from its HTTP response, which holds either one JSON object or an SSE
// stream.
func readResponse(resp *http.Response, id int64) (json.RawMessage, error) {
	if resp.StatusCode != http.StatusOK {
		return nil, statusError(resp)
	}
	body := io.LimitReader(resp.Body, maxResponseBytes)
	// A Content-Type that doesn't parse gives an empty media type, which the
	// default case reports.
	mediaType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	var (
		msg rpcMessage
		err error
	)
	switch mediaType {
	case "application/json":
		err = json.NewDecoder(body).Decode(&msg)
		if err == nil && !msg.isResponseTo(id) {
			err = fmt.Errorf("response id %s does not match request id %d", msg.ID, id)
		}
	case "text/event-stream":
		msg, err = readEventStream(body, id)
	default:
		return nil, fmt.Errorf("unexpected response content type %q", resp.Header.Get("Content-Type"))
	}
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if msg.Error != nil {
		return nil, msg.Error
	}
	if len(msg.Result) == 0 {
		return nil, errors.New("read response: response has neither result nor error")
	}
	return msg.Result, nil
}
