package mcp

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
)

// maxListPages stops tools/list pagination if a server keeps returning
// cursors.
const maxListPages = 100

// Client calls tools on one MCP endpoint. Set its exported fields before the
// first call and don't change them afterward. A Client is safe for
// concurrent use.
type Client struct {
	// Endpoint is the URL of the MCP endpoint, such as
	// https://labs.iximiuz.com/mcp.
	Endpoint string
	// Token, if set, is sent as "Authorization: Bearer <Token>". Leave it
	// empty for anonymous calls.
	Token string
	// ClientInfo identifies the client in the initialize request and in the
	// User-Agent header.
	ClientInfo Implementation
	// HTTPClient sends the requests. Nil means http.DefaultClient.
	HTTPClient *http.Client

	lastID atomic.Int64 // JSON-RPC ID of the latest request

	// mu guards sess. It is held for the whole handshake, network round
	// trips included, so that concurrent first calls wait for one session
	// instead of each opening their own.
	mu   sync.Mutex
	sess *session // nil before the first request and after Close
}

// session is what the initialize handshake agreed on.
type session struct {
	id      string // Mcp-Session-Id; empty if the server keeps no sessions
	version string // the negotiated protocol version
}

type initializeParams struct {
	ProtocolVersion string         `json:"protocolVersion"`
	Capabilities    struct{}       `json:"capabilities"`
	ClientInfo      Implementation `json:"clientInfo"`
}

type listToolsParams struct {
	Cursor string `json:"cursor,omitempty"`
}

type callToolParams struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

// ListTools returns every tool the server offers to this caller, following
// pagination cursors. The set can depend on the token's scopes.
func (c *Client) ListTools(ctx context.Context) ([]Tool, error) {
	var (
		tools  []Tool
		cursor string
	)
	for range maxListPages {
		raw, err := c.request(ctx, "tools/list", listToolsParams{Cursor: cursor})
		if err != nil {
			return nil, fmt.Errorf("tools/list: %w", err)
		}
		var page struct {
			Tools      []Tool `json:"tools"`
			NextCursor string `json:"nextCursor"`
		}
		if err := json.Unmarshal(raw, &page); err != nil {
			return nil, fmt.Errorf("tools/list: decode result: %w", err)
		}
		tools = append(tools, page.Tools...)
		if page.NextCursor == "" {
			return tools, nil
		}
		cursor = page.NextCursor
	}
	return nil, fmt.Errorf("tools/list: more than %d pages", maxListPages)
}

// CallTool calls the named tool with args. A tool execution error is not a Go
// error: it comes back as a result with IsError set.
func (c *Client) CallTool(ctx context.Context, name string, args map[string]any) (*ToolResult, error) {
	if args == nil {
		args = map[string]any{} // the arguments are an object; nil would encode as null
	}
	raw, err := c.request(ctx, "tools/call", callToolParams{Name: name, Arguments: args})
	if err != nil {
		return nil, fmt.Errorf("call %s: %w", name, err)
	}
	res := &ToolResult{Raw: raw}
	if err := json.Unmarshal(raw, res); err != nil {
		return nil, fmt.Errorf("call %s: decode result: %w", name, err)
	}
	return res, nil
}

// Close ends the session, if the server issued one, with an HTTP DELETE. A
// server that doesn't let clients end sessions (405) or has already
// forgotten the session (404) is not an error. A request after Close opens a
// new session.
func (c *Client) Close(ctx context.Context) error {
	c.mu.Lock()
	s := c.sess
	c.sess = nil
	c.mu.Unlock()
	if s == nil || s.id == "" {
		return nil
	}
	return c.terminate(ctx, *s)
}

// request sends a JSON-RPC request in the current session, opening one first
// if there is none, and returns its result.
func (c *Client) request(ctx context.Context, method string, params any) (json.RawMessage, error) {
	s, err := c.currentSession(ctx)
	if err != nil {
		return nil, err
	}
	result, _, err := c.roundTrip(ctx, s, method, params)
	if s.id == "" || !hasStatus(err, http.StatusNotFound) {
		return result, err
	}
	// The server no longer knows the session: it expired, or the server
	// restarted. The transport spec says to open a new one.
	c.forget(s)
	if s, err = c.currentSession(ctx); err != nil {
		return nil, err
	}
	result, _, err = c.roundTrip(ctx, s, method, params)
	return result, err
}

// currentSession returns the open session, running the handshake if there
// is none.
func (c *Client) currentSession(ctx context.Context) (session, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sess != nil {
		return *c.sess, nil
	}
	s, err := c.initialize(ctx)
	if err != nil {
		return session{}, err
	}
	c.sess = &s
	return s, nil
}

// forget drops s if it is still the open session, so that the next request
// opens a new one.
func (c *Client) forget(s session) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sess != nil && *c.sess == s {
		c.sess = nil
	}
}

// initialize runs the handshake. It offers the newest version the client
// speaks; the server answers with that version or another one it supports,
// and the client goes on only if it speaks the answer too.
func (c *Client) initialize(ctx context.Context) (session, error) {
	params := initializeParams{ProtocolVersion: supportedVersions[0], ClientInfo: c.ClientInfo}
	raw, header, err := c.roundTrip(ctx, session{}, "initialize", params)
	if err != nil {
		return session{}, fmt.Errorf("initialize: %w", err)
	}
	var res struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return session{}, fmt.Errorf("initialize: decode result: %w", err)
	}
	s := session{id: header.Get("Mcp-Session-Id"), version: res.ProtocolVersion}
	if !slices.Contains(supportedVersions[:], s.version) {
		// The spec says to disconnect. Ending the session the server has
		// just opened is a courtesy, so its error is ignored.
		if s.id != "" {
			_ = c.terminate(ctx, session{id: s.id})
		}
		return session{}, fmt.Errorf("initialize: %w: the server answered %q, this client speaks %s",
			ErrUnsupportedVersion, s.version, strings.Join(supportedVersions[:], ", "))
	}
	if err := c.notify(ctx, s, "notifications/initialized"); err != nil {
		return session{}, fmt.Errorf("initialize: %w", err)
	}
	return s, nil
}

// roundTrip sends a JSON-RPC request in session s and returns its result and
// the response headers.
func (c *Client) roundTrip(ctx context.Context, s session, method string, params any) (json.RawMessage, http.Header, error) {
	id := c.lastID.Add(1)
	resp, err := c.post(ctx, s, rpcRequest{JSONRPC: jsonrpcVersion, ID: id, Method: method, Params: params})
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	result, err := readResponse(resp, id)
	return result, resp.Header, err
}

// notify sends a JSON-RPC notification in session s. Servers acknowledge it
// with 202 Accepted and no body.
func (c *Client) notify(ctx context.Context, s session, method string) error {
	resp, err := c.post(ctx, s, rpcNotification{JSONRPC: jsonrpcVersion, Method: method})
	if err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("%s: %w", method, statusError(resp))
	}
	return nil
}

// terminate asks the server to end session s.
func (c *Client) terminate(ctx context.Context, s session) error {
	req, err := c.newRequest(ctx, s, http.MethodDelete, nil)
	if err != nil {
		return fmt.Errorf("end session: %w", err)
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return fmt.Errorf("end session: %w", err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode/100 == 2,
		resp.StatusCode == http.StatusMethodNotAllowed, // the server doesn't let clients end sessions
		resp.StatusCode == http.StatusNotFound:         // the server has already forgotten the session
		return nil
	}
	return fmt.Errorf("end session: %w", statusError(resp))
}

// post sends the JSON-RPC message msg in session s. The caller closes the
// response body.
func (c *Client) post(ctx context.Context, s session, msg any) (*http.Response, error) {
	body, err := json.Marshal(msg)
	if err != nil {
		return nil, fmt.Errorf("encode request: %w", err)
	}
	req, err := c.newRequest(ctx, s, http.MethodPost, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	return c.httpClient().Do(req)
}

// newRequest builds an HTTP request with the headers every message carries.
// The initialize request goes out in the zero session, so it has no version
// or session header.
func (c *Client) newRequest(ctx context.Context, s session, method string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.Endpoint, body)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	if s.version != "" {
		req.Header.Set("Mcp-Protocol-Version", s.version)
	}
	if s.id != "" {
		req.Header.Set("Mcp-Session-Id", s.id)
	}
	if c.ClientInfo.Name != "" {
		req.Header.Set("User-Agent", c.ClientInfo.Name+"/"+c.ClientInfo.Version)
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	return req, nil
}

// httpClient returns the HTTP client that sends the requests.
func (c *Client) httpClient() *http.Client {
	return cmp.Or(c.HTTPClient, http.DefaultClient)
}
