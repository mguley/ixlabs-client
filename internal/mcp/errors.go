package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// ErrUnsupportedVersion reports that the client and the server have no
// protocol version in common.
var ErrUnsupportedVersion = errors.New("no MCP protocol version in common with the server")

// Limits on what an error keeps of an unsuccessful response's body.
const (
	maxErrorBodyBytes = 64 << 10 // read to look for a JSON-RPC error
	maxErrorTextBytes = 512      // kept in HTTPError.Body when there is none
)

// RPCError is a JSON-RPC error from the server, such as an unknown tool or a
// rejected protocol version.
type RPCError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *RPCError) Error() string {
	msg := fmt.Sprintf("mcp error %d: %s", e.Code, e.Message)
	// A server that rejects the protocol version may list the ones it
	// supports.
	var data struct {
		Supported []string `json:"supported"`
	}
	if len(e.Data) > 0 && json.Unmarshal(e.Data, &data) == nil && len(data.Supported) > 0 {
		msg += " (server supports " + strings.Join(data.Supported, ", ") + ")"
	}
	return msg
}

// Is reports whether e rejects the protocol version, so that
// errors.Is(err, ErrUnsupportedVersion) holds for such an error. Servers use
// different codes for it (-32602 in the spec's example, a generic -32000 from
// the TypeScript SDK), so the message decides.
func (e *RPCError) Is(target error) bool {
	return target == ErrUnsupportedVersion &&
		strings.Contains(strings.ToLower(e.Message), "unsupported protocol version")
}

// HTTPError reports a response with an unsuccessful HTTP status. If the body
// held a JSON-RPC error, RPC is set, and errors.Is and errors.AsType see it
// through Unwrap. WWWAuthenticate holds the server's challenge, which names
// the missing scope when a token lacks one.
type HTTPError struct {
	StatusCode      int
	WWWAuthenticate string
	RPC             *RPCError
	// Body is the start of the response body when it held no JSON-RPC
	// error, for diagnostics.
	Body string
}

func (e *HTTPError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "HTTP %d %s", e.StatusCode, http.StatusText(e.StatusCode))
	if e.WWWAuthenticate != "" {
		fmt.Fprintf(&b, " (WWW-Authenticate: %s)", e.WWWAuthenticate)
	}
	switch {
	case e.RPC != nil:
		fmt.Fprintf(&b, ": %v", e.RPC)
	case e.Body != "":
		fmt.Fprintf(&b, ": %s", e.Body)
	}
	return b.String()
}

// Unwrap returns the JSON-RPC error from the response body, if there was one.
func (e *HTTPError) Unwrap() error {
	if e.RPC == nil {
		return nil // an untyped nil: a nil *RPCError would be a non-nil error
	}
	return e.RPC
}

// statusError returns an *HTTPError for an unsuccessful response, keeping the
// JSON-RPC error that MCP servers put in most 4xx bodies.
func statusError(resp *http.Response) error {
	// The status is the error and the body only adds detail, so a failed
	// read changes nothing.
	data, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodyBytes))
	e := &HTTPError{
		StatusCode:      resp.StatusCode,
		WWWAuthenticate: resp.Header.Get("WWW-Authenticate"),
	}
	var msg rpcMessage
	if json.Unmarshal(data, &msg) == nil && msg.Error != nil {
		e.RPC = msg.Error
	} else {
		e.Body = truncate(strings.TrimSpace(string(data)), maxErrorTextBytes)
	}
	return e
}

// hasStatus reports whether err is an *HTTPError with the given status.
func hasStatus(err error, status int) bool {
	httpErr, ok := errors.AsType[*HTTPError](err)
	return ok && httpErr.StatusCode == status
}

// truncate shortens s to at most n bytes followed by "...", without leaving a
// partial UTF-8 sequence at the cut.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "") + "..."
}
