package mcp_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/mguley/ixlabs-client/internal/mcp"
)

// labsVersions are the protocol versions Labs MCP named as supported.
var labsVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05", "2024-10-07"}

// captured is one request as the fake server saw it.
type captured struct {
	httpMethod string
	header     http.Header
	body       map[string]any
}

// rpcMethod returns the JSON-RPC method of the request, or "" for a DELETE.
func (c captured) rpcMethod() string {
	m, _ := c.body["method"].(string)
	return m
}

// respondFunc answers a request that isn't part of the handshake; id is its
// JSON-RPC ID.
type respondFunc func(w http.ResponseWriter, id int)

// fakeServer is a Streamable HTTP MCP server for the tests. It answers
// initialize with the offered version if it supports it and with its newest
// version otherwise, can issue session IDs, acknowledges notifications with
// 202, and rejects any other request whose MCP-Protocol-Version header it
// doesn't support with HTTP 400 and a JSON-RPC error that lists the versions
// it supports. Requests that pass go to respond.
type fakeServer struct {
	*httptest.Server

	t        *testing.T
	versions []string // supported, newest first
	sessions bool     // issue Mcp-Session-Id
	respond  respondFunc
	// deleteStatus answers DELETE; 0 means 200 OK.
	deleteStatus int

	mu      sync.Mutex // guards the fields below
	reqs    []captured
	started int             // sessions opened so far
	live    map[string]bool // sessions the server knows
}

// newServer starts a fake server that speaks the versions Labs does and
// issues sessions.
func newServer(t *testing.T, respond respondFunc) *fakeServer {
	t.Helper()
	return startServer(t, &fakeServer{versions: labsVersions, sessions: true, respond: respond})
}

// startServer starts s on the in-memory network of httptest.NewTestServer,
// which also shuts it down when the test ends.
func startServer(t *testing.T, s *fakeServer) *fakeServer {
	t.Helper()
	s.t = t
	s.live = make(map[string]bool)
	s.Server = httptest.NewTestServer(t, s)
	return s
}

func (s *fakeServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if r.Method == http.MethodPost {
		data, err := io.ReadAll(r.Body)
		if err == nil {
			err = json.Unmarshal(data, &body)
		}
		if err != nil {
			s.t.Errorf("server: read request body: %v", err)
		}
	}
	c := captured{httpMethod: r.Method, header: r.Header.Clone(), body: body}
	s.mu.Lock()
	s.reqs = append(s.reqs, c)
	s.mu.Unlock()

	id, _ := body["id"].(float64)
	switch {
	case c.rpcMethod() == "initialize":
		s.initialize(w, c, int(id))
		return
	case r.Method == http.MethodDelete && s.deleteStatus != 0:
		w.WriteHeader(s.deleteStatus)
		return
	case r.Method == http.MethodDelete:
		s.mu.Lock()
		delete(s.live, r.Header.Get("Mcp-Session-Id"))
		s.mu.Unlock()
		return
	}
	if sid := r.Header.Get("Mcp-Session-Id"); s.sessions && !s.knows(sid) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":null,"error":{"code":-32001,"message":"Session not found"}}`)
		return
	}
	if v := r.Header.Get("Mcp-Protocol-Version"); !slices.Contains(s.versions, v) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":null,"error":{"code":-32000,"message":"Bad Request: Unsupported protocol version: %s (supported versions: %s)"}}`,
			v, strings.Join(s.versions, ", "))
		return
	}
	if _, ok := body["id"]; !ok {
		w.WriteHeader(http.StatusAccepted) // a notification
		return
	}
	s.respond(w, int(id))
}

func (s *fakeServer) initialize(w http.ResponseWriter, c captured, id int) {
	params, _ := c.body["params"].(map[string]any)
	version, _ := params["protocolVersion"].(string)
	if !slices.Contains(s.versions, version) {
		version = s.versions[0]
	}
	if s.sessions {
		s.mu.Lock()
		s.started++
		sid := "session-" + strconv.Itoa(s.started)
		s.live[sid] = true
		s.mu.Unlock()
		w.Header().Set("Mcp-Session-Id", sid)
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{"protocolVersion":%q,"capabilities":{"tools":{}},"serverInfo":{"name":"fake","version":"0"}}}`, id, version)
}

func (s *fakeServer) knows(sid string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.live[sid]
}

// endSessions makes the server forget every session, as on a restart.
func (s *fakeServer) endSessions() {
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.live)
}

func (s *fakeServer) requests() []captured {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.reqs)
}

// calls returns the requests that reached respond: tools/list and
// tools/call.
func (s *fakeServer) calls() []captured {
	return slices.DeleteFunc(s.requests(), func(c captured) bool {
		return !strings.HasPrefix(c.rpcMethod(), "tools/")
	})
}

func (s *fakeServer) count(rpcMethod, httpMethod string) int {
	n := 0
	for _, c := range s.requests() {
		if c.rpcMethod() == rpcMethod && c.httpMethod == httpMethod {
			n++
		}
	}
	return n
}

// reply answers with a JSON-RPC result object.
func reply(result string) respondFunc {
	return func(w http.ResponseWriter, id int) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":%s}`, id, result)
	}
}

// respondWith answers with a fixed response; "$ID" in body becomes the
// request's ID, and header holds extra header names and values in pairs.
func respondWith(status int, contentType, body string, header ...string) respondFunc {
	return func(w http.ResponseWriter, id int) {
		for i := 0; i+1 < len(header); i += 2 {
			w.Header().Set(header[i], header[i+1])
		}
		if contentType != "" {
			w.Header().Set("Content-Type", contentType)
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, strings.ReplaceAll(body, "$ID", strconv.Itoa(id)))
	}
}

// newClient returns a client of srv with a token and client info set.
func newClient(srv *httptest.Server) *mcp.Client {
	hc := srv.Client() // starts the in-memory network and sets srv.URL
	return &mcp.Client{
		Endpoint:   srv.URL,
		Token:      "secret-token",
		ClientInfo: mcp.Implementation{Name: "ixlabs-client-test", Version: "1.2.3"},
		HTTPClient: hc,
	}
}

// checkHeaders reports the headers in want that got lacks or has with another
// value. An empty value in want means the header must be absent.
func checkHeaders(t *testing.T, step string, got http.Header, want map[string]string) {
	t.Helper()
	for name, w := range want {
		if v, ok := got[http.CanonicalHeaderKey(name)]; w == "" && ok {
			t.Errorf("%s: header %s = %q, want none", step, name, v)
		} else if g := got.Get(name); w != "" && g != w {
			t.Errorf("%s: header %s = %q, want %q", step, name, g, w)
		}
	}
}

func TestCallTool_Handshake(t *testing.T) {
	t.Parallel()

	srv := newServer(t, reply(`{"content":[]}`))

	_, err := newClient(srv.Server).CallTool(t.Context(), "start_play", map[string]any{"playground": "docker"})
	if err != nil {
		t.Fatalf("CallTool() error = %v", err)
	}

	reqs := srv.requests()
	if len(reqs) != 3 {
		t.Fatalf("server got %d requests, want 3 (initialize, initialized, tools/call)", len(reqs))
	}
	common := map[string]string{
		"Content-Type":  "application/json",
		"Accept":        "application/json, text/event-stream",
		"Authorization": "Bearer secret-token",
		"User-Agent":    "ixlabs-client-test/1.2.3",
	}
	steps := []struct {
		name    string
		headers map[string]string // "" means the header must be absent
		body    map[string]any
	}{
		{
			name:    "initialize",
			headers: map[string]string{"Mcp-Protocol-Version": "", "Mcp-Session-Id": ""},
			body: map[string]any{
				"jsonrpc": "2.0",
				"id":      float64(1),
				"method":  "initialize",
				"params": map[string]any{
					"protocolVersion": "2025-11-25",
					"capabilities":    map[string]any{},
					"clientInfo":      map[string]any{"name": "ixlabs-client-test", "version": "1.2.3"},
				},
			},
		},
		{
			name:    "initialized",
			headers: map[string]string{"Mcp-Protocol-Version": "2025-11-25", "Mcp-Session-Id": "session-1"},
			body:    map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"},
		},
		{
			name:    "tools/call",
			headers: map[string]string{"Mcp-Protocol-Version": "2025-11-25", "Mcp-Session-Id": "session-1"},
			body: map[string]any{
				"jsonrpc": "2.0",
				"id":      float64(2),
				"method":  "tools/call",
				"params": map[string]any{
					"name":      "start_play",
					"arguments": map[string]any{"playground": "docker"},
				},
			},
		},
	}
	for i, step := range steps {
		got := reqs[i]
		if got.httpMethod != http.MethodPost {
			t.Errorf("%s: HTTP method = %s, want POST", step.name, got.httpMethod)
		}
		checkHeaders(t, step.name, got.header, common)
		checkHeaders(t, step.name, got.header, step.headers)
		if diff := cmp.Diff(step.body, got.body); diff != "" {
			t.Errorf("%s: request body mismatch (-want +got):\n%s", step.name, diff)
		}
	}
}

// TestCallTool_VersionNegotiation checks that the initialize handshake agrees
// on a protocol version that both sides speak before any tool is called, and
// that the client stops when they share none.
func TestCallTool_VersionNegotiation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		versions    []string // the server's, newest first
		wantVersion string   // sent on later requests; "" means the call must fail
	}{
		{name: "labs versions", versions: labsVersions, wantVersion: "2025-11-25"},
		{name: "server only on an older version", versions: []string{"2025-06-18", "2025-03-26"}, wantVersion: "2025-06-18"},
		{name: "server on the oldest version the client speaks", versions: []string{"2025-03-26"}, wantVersion: "2025-03-26"},
		{name: "no version in common", versions: []string{"2024-11-05", "2024-10-07"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			srv := startServer(t, &fakeServer{versions: tt.versions, sessions: true, respond: reply(`{"content":[]}`)})

			_, err := newClient(srv.Server).CallTool(t.Context(), "list_plays", nil)

			if tt.wantVersion == "" {
				if !errors.Is(err, mcp.ErrUnsupportedVersion) {
					t.Fatalf("CallTool() error = %v, want mcp.ErrUnsupportedVersion", err)
				}
				for _, want := range []string{`"2024-11-05"`, "2025-11-25, 2025-06-18, 2025-03-26"} {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("CallTool() error = %q, want it to name %s", err, want)
					}
				}
				if n := len(srv.calls()); n != 0 {
					t.Errorf("server got %d tool requests, want none", n)
				}
				if n := srv.count("", http.MethodDelete); n != 1 {
					t.Errorf("server got %d DELETE requests, want 1 to end the session", n)
				}
				return
			}
			if err != nil {
				t.Fatalf("CallTool() error = %v", err)
			}
			calls := srv.calls()
			if len(calls) != 1 {
				t.Fatalf("server got %d tool requests, want 1", len(calls))
			}
			if got := calls[0].header.Get("Mcp-Protocol-Version"); got != tt.wantVersion {
				t.Errorf("tools/call Mcp-Protocol-Version = %q, want %q", got, tt.wantVersion)
			}
		})
	}
}

func TestCallTool_RejectedVersionIsRecognized(t *testing.T) {
	t.Parallel()

	// An HTTP 400 body that rejects the requested protocol version with code
	// -32000 and lists the supported versions in its message.
	const labsRejection = `{"jsonrpc":"2.0","error":{"code":-32000,"message":"Bad Request: Unsupported protocol version: 2026-07-28 (supported versions: 2025-11-25, 2025-06-18, 2025-03-26, 2024-11-05, 2024-10-07)"},"id":null}`
	srv := newServer(t, respondWith(http.StatusBadRequest, "application/json", labsRejection))

	_, err := newClient(srv.Server).CallTool(t.Context(), "list_plays", nil)

	if !errors.Is(err, mcp.ErrUnsupportedVersion) {
		t.Errorf("CallTool() error = %v, want mcp.ErrUnsupportedVersion", err)
	}
	if want := "supported versions: 2025-11-25"; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("CallTool() error = %v, want it to contain %q", err, want)
	}
}

func TestClient_ReusesSession(t *testing.T) {
	t.Parallel()

	srv := newServer(t, reply(`{"tools":[],"content":[]}`))
	c := newClient(srv.Server)

	if _, err := c.ListTools(t.Context()); err != nil {
		t.Fatalf("ListTools() error = %v", err)
	}
	if _, err := c.CallTool(t.Context(), "list_plays", nil); err != nil {
		t.Fatalf("CallTool() error = %v", err)
	}

	if n := srv.count("initialize", http.MethodPost); n != 1 {
		t.Errorf("server got %d initialize requests, want 1", n)
	}
	for _, call := range srv.calls() {
		if sid := call.header.Get("Mcp-Session-Id"); sid != "session-1" {
			t.Errorf("%s Mcp-Session-Id = %q, want session-1", call.rpcMethod(), sid)
		}
	}
}

func TestClient_ConcurrentFirstCallsShareOneHandshake(t *testing.T) {
	t.Parallel()

	srv := newServer(t, reply(`{"content":[]}`))
	c := newClient(srv.Server)

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := c.CallTool(t.Context(), "list_plays", nil); err != nil {
				t.Errorf("CallTool() error = %v", err)
			}
		})
	}
	wg.Wait()

	if n := srv.count("initialize", http.MethodPost); n != 1 {
		t.Errorf("server got %d initialize requests, want 1", n)
	}
}

func TestClient_ExpiredSessionStartsANewOne(t *testing.T) {
	t.Parallel()

	srv := newServer(t, reply(`{"content":[]}`))
	c := newClient(srv.Server)
	if _, err := c.CallTool(t.Context(), "list_plays", nil); err != nil {
		t.Fatalf("first CallTool() error = %v", err)
	}

	srv.endSessions()
	if _, err := c.CallTool(t.Context(), "list_plays", nil); err != nil {
		t.Fatalf("CallTool() after the session expired error = %v", err)
	}

	if n := srv.count("initialize", http.MethodPost); n != 2 {
		t.Errorf("server got %d initialize requests, want 2", n)
	}
	calls := srv.calls()
	got := make([]string, 0, len(calls))
	for _, call := range calls {
		got = append(got, call.header.Get("Mcp-Session-Id"))
	}
	if want := []string{"session-1", "session-1", "session-2"}; !slices.Equal(got, want) {
		t.Errorf("tools/call session IDs = %q, want %q (the rejected call is retried once)", got, want)
	}
}

func TestClient_StatelessServer(t *testing.T) {
	t.Parallel()

	srv := startServer(t, &fakeServer{versions: labsVersions, respond: reply(`{"content":[]}`)})
	c := newClient(srv.Server)

	if _, err := c.CallTool(t.Context(), "list_plays", nil); err != nil {
		t.Fatalf("CallTool() error = %v", err)
	}
	if err := c.Close(t.Context()); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	for _, r := range srv.requests() {
		if v, ok := r.header["Mcp-Session-Id"]; ok {
			t.Errorf("%s sent Mcp-Session-Id %q, want none", r.rpcMethod(), v)
		}
	}
	if n := srv.count("", http.MethodDelete); n != 0 {
		t.Errorf("server got %d DELETE requests, want none without a session", n)
	}
}

func TestClose(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		deleteStatus int
	}{
		{name: "server ends the session"},
		{name: "server does not let clients end sessions", deleteStatus: http.StatusMethodNotAllowed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			srv := startServer(t, &fakeServer{
				versions:     labsVersions,
				sessions:     true,
				respond:      reply(`{"content":[]}`),
				deleteStatus: tt.deleteStatus,
			})
			c := newClient(srv.Server)
			if _, err := c.CallTool(t.Context(), "list_plays", nil); err != nil {
				t.Fatalf("CallTool() error = %v", err)
			}

			if err := c.Close(t.Context()); err != nil {
				t.Errorf("Close() error = %v", err)
			}
			if err := c.Close(t.Context()); err != nil {
				t.Errorf("second Close() error = %v", err)
			}

			var deletes []captured
			for _, r := range srv.requests() {
				if r.httpMethod == http.MethodDelete {
					deletes = append(deletes, r)
				}
			}
			if len(deletes) != 1 {
				t.Fatalf("server got %d DELETE requests, want 1", len(deletes))
			}
			checkHeaders(t, "DELETE", deletes[0].header, map[string]string{
				"Mcp-Session-Id":       "session-1",
				"Mcp-Protocol-Version": "2025-11-25",
				"Authorization":        "Bearer secret-token",
			})
		})
	}
}

func TestCallTool_NoTokenSendsNoAuthorization(t *testing.T) {
	t.Parallel()

	srv := newServer(t, reply(`{"content":[]}`))
	c := newClient(srv.Server)
	c.Token = ""

	if _, err := c.CallTool(t.Context(), "search_playgrounds", nil); err != nil {
		t.Fatalf("CallTool() error = %v", err)
	}
	for _, r := range srv.requests() {
		if v, ok := r.header["Authorization"]; ok {
			t.Errorf("%s sent Authorization %q, want none", r.rpcMethod(), v)
		}
	}
	calls := srv.calls()
	if len(calls) != 1 {
		t.Fatalf("server got %d tool requests, want 1", len(calls))
	}
	want := map[string]any{"name": "search_playgrounds", "arguments": map[string]any{}}
	if diff := cmp.Diff(want, calls[0].body["params"]); diff != "" {
		t.Errorf("tools/call params for nil args mismatch (-want +got):\n%s", diff)
	}
}

func TestCallTool_Results(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		respond respondFunc
		want    *mcp.ToolResult
	}{
		{
			name:    "json text",
			respond: reply(`{"content":[{"type":"text","text":"2 plays"}]}`),
			want:    &mcp.ToolResult{Content: []mcp.Content{{Type: "text", Text: "2 plays"}}},
		},
		{
			name:    "tool execution error",
			respond: reply(`{"isError":true,"content":[{"type":"text","text":"no such play"}]}`),
			want:    &mcp.ToolResult{IsError: true, Content: []mcp.Content{{Type: "text", Text: "no such play"}}},
		},
		{
			name:    "structured content",
			respond: reply(`{"content":[],"structuredContent":{"plays":[]}}`),
			want:    &mcp.ToolResult{Content: []mcp.Content{}, StructuredContent: json.RawMessage(`{"plays":[]}`)},
		},
		{
			name: "embedded resource",
			respond: reply(`{"content":[{"type":"resource","resource":` +
				`{"uri":"file:///etc/hostname","mimeType":"text/plain","text":"dev-01"}}]}`),
			want: &mcp.ToolResult{Content: []mcp.Content{{
				Type:     "resource",
				Resource: mcp.ResourceContents{URI: "file:///etc/hostname", MIMEType: "text/plain", Text: "dev-01"},
			}}},
		},
		{
			name:    "id echoed as a string",
			respond: respondWith(http.StatusOK, "application/json", `{"jsonrpc":"2.0","id":"$ID","result":{"content":[]}}`),
			want:    &mcp.ToolResult{Content: []mcp.Content{}},
		},
		{
			name: "event stream with notifications and a server request",
			respond: respondWith(http.StatusOK, "text/event-stream",
				"id: 1\r\ndata: \r\n\r\n"+
					": keep-alive\r\n\r\n"+
					"event: message\r\n"+
					`data: {"jsonrpc":"2.0","method":"notifications/progress","params":{"progress":1}}`+"\r\n\r\n"+
					`data: {"jsonrpc":"2.0","id":$ID,"method":"ping"}`+"\n\n"+
					"event: message\n"+
					`data: {"jsonrpc":"2.0","id":$ID,`+"\n"+
					`data: "result":{"content":[{"type":"text","text":"started"}]}}`+"\n\n"),
			want: &mcp.ToolResult{Content: []mcp.Content{{Type: "text", Text: "started"}}},
		},
		{
			name: "event stream without final blank line",
			respond: respondWith(http.StatusOK, "text/event-stream; charset=utf-8",
				`data: {"jsonrpc":"2.0","id":$ID,"result":{"content":[{"type":"text","text":"done"}]}}`),
			want: &mcp.ToolResult{Content: []mcp.Content{{Type: "text", Text: "done"}}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			srv := newServer(t, tt.respond)
			got, err := newClient(srv.Server).CallTool(t.Context(), "list_plays", nil)
			if err != nil {
				t.Fatalf("CallTool() error = %v", err)
			}
			if diff := cmp.Diff(tt.want, got, cmpopts.IgnoreFields(mcp.ToolResult{}, "Raw")); diff != "" {
				t.Errorf("CallTool() mismatch (-want +got):\n%s", diff)
			}
			if !json.Valid(got.Raw) {
				t.Errorf("CallTool().Raw = %q, want the raw result JSON", got.Raw)
			}
		})
	}
}

func TestCallTool_HTTPError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		respond respondFunc
		want    *mcp.HTTPError
	}{
		{
			name: "unauthorized with challenge",
			respond: respondWith(http.StatusUnauthorized, "application/json", `{"error":"invalid_token"}`,
				"WWW-Authenticate", `Bearer resource_metadata="https://labs.iximiuz.com/.well-known/oauth-protected-resource"`),
			want: &mcp.HTTPError{
				StatusCode:      http.StatusUnauthorized,
				WWWAuthenticate: `Bearer resource_metadata="https://labs.iximiuz.com/.well-known/oauth-protected-resource"`,
				Body:            `{"error":"invalid_token"}`,
			},
		},
		{
			name: "forbidden with json-rpc body",
			respond: respondWith(http.StatusForbidden, "application/json",
				`{"jsonrpc":"2.0","id":$ID,"error":{"code":-32001,"message":"insufficient scope: playground:write"}}`,
				"WWW-Authenticate", `Bearer error="insufficient_scope", scope="playground:write"`),
			want: &mcp.HTTPError{
				StatusCode:      http.StatusForbidden,
				WWWAuthenticate: `Bearer error="insufficient_scope", scope="playground:write"`,
				RPC:             &mcp.RPCError{Code: -32001, Message: "insufficient scope: playground:write"},
			},
		},
		{
			name:    "server error with text body",
			respond: respondWith(http.StatusBadGateway, "text/plain", "upstream down\n"),
			want:    &mcp.HTTPError{StatusCode: http.StatusBadGateway, Body: "upstream down"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			srv := newServer(t, tt.respond)
			_, err := newClient(srv.Server).CallTool(t.Context(), "list_plays", nil)
			got, ok := errors.AsType[*mcp.HTTPError](err)
			if !ok {
				t.Fatalf("CallTool() error = %v, want *mcp.HTTPError", err)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("CallTool() HTTPError mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestInitialize_HTTPError(t *testing.T) {
	t.Parallel()

	srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="labs"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))

	_, err := newClient(srv).ListTools(t.Context())

	got, ok := errors.AsType[*mcp.HTTPError](err)
	if !ok || got.StatusCode != http.StatusUnauthorized {
		t.Fatalf("ListTools() error = %v, want an HTTP 401 *mcp.HTTPError", err)
	}
	if !strings.Contains(err.Error(), "initialize") {
		t.Errorf("ListTools() error = %q, want it to say the handshake failed", err)
	}
}

func TestCallTool_RPCError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		respond     respondFunc
		wantCode    int
		wantMessage string // substring of err.Error()
	}{
		{
			name:        "unknown tool in a 200 response",
			respond:     respondWith(http.StatusOK, "application/json", `{"jsonrpc":"2.0","id":$ID,"error":{"code":-32602,"message":"Unknown tool: nope"}}`),
			wantCode:    -32602,
			wantMessage: "Unknown tool: nope",
		},
		{
			name: "error with supported versions in its data",
			respond: respondWith(http.StatusBadRequest, "application/json",
				`{"jsonrpc":"2.0","id":$ID,"error":{"code":-32602,"message":"Unsupported protocol version","data":{"supported":["2027-01-01"],"requested":"2025-11-25"}}}`),
			wantCode:    -32602,
			wantMessage: "HTTP 400 Bad Request: mcp error -32602: Unsupported protocol version (server supports 2027-01-01)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			srv := newServer(t, tt.respond)
			_, err := newClient(srv.Server).CallTool(t.Context(), "nope", nil)
			got, ok := errors.AsType[*mcp.RPCError](err)
			if !ok {
				t.Fatalf("CallTool() error = %v, want *mcp.RPCError", err)
			}
			if got.Code != tt.wantCode {
				t.Errorf("CallTool() error code = %d, want %d", got.Code, tt.wantCode)
			}
			if !strings.Contains(err.Error(), tt.wantMessage) {
				t.Errorf("CallTool() error = %q, want it to contain %q", err, tt.wantMessage)
			}
		})
	}
}

func TestCallTool_InvalidResponse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		respond respondFunc
	}{
		{name: "unexpected content type", respond: respondWith(http.StatusOK, "text/html", "<html></html>")},
		{name: "mismatched id", respond: respondWith(http.StatusOK, "application/json", `{"jsonrpc":"2.0","id":77,"result":{}}`)},
		{name: "neither result nor error", respond: respondWith(http.StatusOK, "application/json", `{"jsonrpc":"2.0","id":$ID}`)},
		{
			name: "stream without a response",
			respond: respondWith(http.StatusOK, "text/event-stream",
				`data: {"jsonrpc":"2.0","method":"notifications/progress","params":{}}`+"\n\n"),
		},
		{name: "malformed stream event", respond: respondWith(http.StatusOK, "text/event-stream", "data: {nope\n\n")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			srv := newServer(t, tt.respond)
			if _, err := newClient(srv.Server).CallTool(t.Context(), "list_plays", nil); err == nil {
				t.Fatal("CallTool() error = nil, want an error")
			}
		})
	}
}

func TestListTools_FollowsCursor(t *testing.T) {
	t.Parallel()

	pages := []string{
		`{"tools":[{"name":"list_plays","inputSchema":{"type":"object"}}],"nextCursor":"page-2"}`,
		`{"tools":[{"name":"start_play"}]}`,
	}
	next := make(chan string, len(pages)) // holds every page up front
	for _, p := range pages {
		next <- p
	}
	srv := newServer(t, func(w http.ResponseWriter, id int) {
		reply(<-next)(w, id)
	})

	got, err := newClient(srv.Server).ListTools(t.Context())
	if err != nil {
		t.Fatalf("ListTools() error = %v", err)
	}
	want := []mcp.Tool{
		{Name: "list_plays", InputSchema: json.RawMessage(`{"type":"object"}`)},
		{Name: "start_play"},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("ListTools() mismatch (-want +got):\n%s", diff)
	}

	calls := srv.calls()
	if len(calls) != 2 {
		t.Fatalf("server got %d tools/list requests, want 2", len(calls))
	}
	if diff := cmp.Diff(map[string]any{}, calls[0].body["params"]); diff != "" {
		t.Errorf("first tools/list params mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(map[string]any{"cursor": "page-2"}, calls[1].body["params"]); diff != "" {
		t.Errorf("second tools/list params mismatch (-want +got):\n%s", diff)
	}
}

func TestSupportedVersions(t *testing.T) {
	t.Parallel()

	got := mcp.SupportedVersions()
	if want := []string{"2025-11-25", "2025-06-18", "2025-03-26"}; !slices.Equal(got, want) {
		t.Errorf("SupportedVersions() = %q, want %q", got, want)
	}
	got[0] = "changed"
	if mcp.SupportedVersions()[0] != "2025-11-25" {
		t.Error("SupportedVersions() returned the package's own slice; changing it changed the client")
	}
}
