package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/google/go-cmp/cmp"

	"github.com/mguley/ixlabs-client/internal/mcp"
)

const testToken = "test-token"

// labsVersions are the protocol versions Labs MCP named as supported.
var labsVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05", "2024-10-07"}

// toolCall is one tools/call the fake server received.
type toolCall struct {
	Name string
	Args map[string]any
}

// fakeLabs is an in-memory stand-in for Labs MCP. Like the real server it
// negotiates the protocol version in the initialize handshake, issues a
// session, rejects requests whose MCP-Protocol-Version header it doesn't
// support, and serves discovery tools anonymously while every other tool
// needs testToken.
type fakeLabs struct {
	versions []string // supported, newest first; nil means labsVersions
	stall    bool     // tools/call doesn't answer; it ends when the client gives up

	mu       sync.Mutex // guards the fields below
	urls     []string   // the URL of every request, scheme and host included
	calls    []toolCall
	sessions int             // sessions opened
	live     map[string]bool // sessions not yet ended
}

var fakeTools = []map[string]any{
	{"name": "list_plays", "description": "List running and stopped plays.\nMore detail.",
		"inputSchema": map[string]any{"type": "object"}},
	{"name": "start_play", "description": "Start a fresh <playground>.",
		"inputSchema": map[string]any{"type": "object", "required": []string{"playground"},
			"properties": map[string]any{"playground": map[string]any{"type": "string"}}}},
	{"name": "get_play", "description": "Live status of a play.",
		"inputSchema": map[string]any{"type": "object", "required": []string{"playId"},
			"properties": map[string]any{"playId": map[string]any{"type": "string"}}}},
	{"name": "destroy_play", "description": "Permanently destroy a play - irreversible.",
		"inputSchema": map[string]any{"type": "object", "required": []string{"playId"},
			"properties": map[string]any{"playId": map[string]any{"type": "string"}, "confirm": map[string]any{"type": "boolean"}}}},
	{"name": "search_playgrounds", "description": "Find playgrounds.",
		"inputSchema": map[string]any{"type": "object",
			"properties": map[string]any{"query": map[string]any{"type": "string"}, "limit": map[string]any{"type": "integer"}}}},
	{"name": "set_play_title", "description": "Rename a play.",
		"inputSchema": map[string]any{"type": "object", "required": []string{"playId", "title"},
			"properties": map[string]any{"playId": map[string]any{}, "title": map[string]any{}}}},
}

var anonymousTools = map[string]bool{"search_playgrounds": true}

func (f *fakeLabs) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.recordURL(r)
	sid := r.Header.Get("Mcp-Session-Id")
	if r.Method == http.MethodDelete {
		f.mu.Lock()
		delete(f.live, sid)
		f.mu.Unlock()
		return
	}
	var req struct {
		ID     *int64 `json:"id"`
		Method string `json:"method"`
		Params struct {
			ProtocolVersion string         `json:"protocolVersion"`
			Name            string         `json:"name"`
			Arguments       map[string]any `json:"arguments"`
		} `json:"params"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	versions := f.versions
	if versions == nil {
		versions = labsVersions
	}
	if req.Method == "initialize" {
		f.initialize(w, *req.ID, req.Params.ProtocolVersion, versions)
		return
	}
	if !f.known(sid) {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if v := r.Header.Get("Mcp-Protocol-Version"); !slices.Contains(versions, v) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","error":{"code":-32000,"message":"Bad Request: Unsupported protocol version: %s (supported versions: %s)"},"id":null}`,
			v, strings.Join(versions, ", "))
		return
	}
	if req.ID == nil {
		w.WriteHeader(http.StatusAccepted) // notifications/initialized
		return
	}
	authorized := r.Header.Get("Authorization") == "Bearer "+testToken

	var result any
	switch {
	case req.Method == "tools/list":
		result = map[string]any{"tools": fakeTools}
	case req.Method == "tools/call" && !authorized && !anonymousTools[req.Params.Name]:
		w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="https://example.test/.well-known/oauth-protected-resource"`)
		w.WriteHeader(http.StatusUnauthorized)
		return
	case req.Method == "tools/call" && f.stall:
		<-r.Context().Done() // the client gave up and closed the connection
		return
	case req.Method == "tools/call":
		f.mu.Lock()
		f.calls = append(f.calls, toolCall{Name: req.Params.Name, Args: req.Params.Arguments})
		f.mu.Unlock()
		result = toolResult(req.Params.Name, req.Params.Arguments)
	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"error":{"code":-32601,"message":"Method not found"}}`, *req.ID)
		return
	}
	writeResult(w, *req.ID, result)
}

// initialize answers the handshake with the offered version if the server
// supports it, and with its newest version otherwise.
func (f *fakeLabs) initialize(w http.ResponseWriter, id int64, offered string, versions []string) {
	version := offered
	if !slices.Contains(versions, version) {
		version = versions[0]
	}
	f.mu.Lock()
	f.sessions++
	sid := fmt.Sprintf("session-%d", f.sessions)
	if f.live == nil {
		f.live = make(map[string]bool)
	}
	f.live[sid] = true
	f.mu.Unlock()
	w.Header().Set("Mcp-Session-Id", sid)
	writeResult(w, id, map[string]any{
		"protocolVersion": version,
		"capabilities":    map[string]any{"tools": map[string]any{}},
		"serverInfo":      map[string]any{"name": "fake-labs", "version": "0"},
	})
}

func writeResult(w http.ResponseWriter, id int64, result any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
}

func toolResult(name string, args map[string]any) map[string]any {
	text := func(s string) []map[string]any { return []map[string]any{{"type": "text", "text": s}} }
	switch name {
	case "list_plays":
		return map[string]any{"content": text("play-1  docker  running")}
	case "start_play":
		return map[string]any{"content": text(fmt.Sprintf("started %v as play-2", args["playground"]))}
	case "destroy_play":
		// Like Labs MCP, destroy nothing unless confirm is true.
		switch {
		case args["confirm"] != true:
			return map[string]any{"isError": true, "content": text("Destroying is irreversible; pass confirm: true.")}
		case args["playId"] == "missing":
			return map[string]any{"isError": true, "content": text("play missing not found")}
		}
		return map[string]any{"content": text("destroyed")}
	default:
		return map[string]any{"content": text("ok")}
	}
}

func (f *fakeLabs) recordURL(r *http.Request) {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.urls = append(f.urls, scheme+"://"+r.Host+r.URL.Path)
}

func (f *fakeLabs) known(sid string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.live[sid]
}

// openSessions reports how many sessions were opened and not ended.
func (f *fakeLabs) openSessions() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.live)
}

func (f *fakeLabs) recorded() []toolCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *fakeLabs) requestURLs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.urls)
}

// runFake runs ixlabs-client with token against a fresh fake server and returns
// what it printed, the tool calls the server received, and the error.
func runFake(t *testing.T, token string, args ...string) (string, []toolCall, error) {
	t.Helper()
	return runAgainst(t, &fakeLabs{}, map[string]string{envToken: token}, args...)
}

// runAgainst runs ixlabs-client against labs, served on the in-memory network of
// httptest.NewTestServer, with env as its environment variables.
func runAgainst(t *testing.T, labs *fakeLabs, env map[string]string, args ...string) (string, []toolCall, error) {
	t.Helper()
	srv := httptest.NewTestServer(t, labs)
	var stdout bytes.Buffer
	err := run(t.Context(), args, func(k string) string { return env[k] }, srv.Client(), &stdout, io.Discard)
	return stdout.String(), labs.recorded(), err
}

func noEnv(string) string { return "" }

func TestRun_Commands(t *testing.T) {
	t.Parallel()

	manifest := filepath.Join(t.TempDir(), "lab.yaml")
	if err := os.WriteFile(manifest, []byte("kind: playground\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name      string
		args      []string
		wantCalls []toolCall
		wantOut   string // substring of stdout
	}{
		{
			name:      "list",
			args:      []string{"list"},
			wantCalls: []toolCall{{Name: "list_plays", Args: map[string]any{}}},
			wantOut:   "play-1  docker  running\n",
		},
		{
			name:      "create",
			args:      []string{"create", "docker"},
			wantCalls: []toolCall{{Name: "start_play", Args: map[string]any{"playground": "docker"}}},
			wantOut:   "started docker as play-2",
		},
		{
			name: "create with flags after the playground",
			args: []string{"create", "k3s", "-arg", "title=demo", "-arg", "persistent=true"},
			wantCalls: []toolCall{{Name: "start_play", Args: map[string]any{
				"playground": "k3s", "title": "demo", "persistent": true,
			}}},
		},
		{
			name:      "get resolves the id argument from the schema",
			args:      []string{"get", "play-1"},
			wantCalls: []toolCall{{Name: "get_play", Args: map[string]any{"playId": "play-1"}}},
		},
		{
			name:      "delete",
			args:      []string{"delete", "play-1", "true"},
			wantCalls: []toolCall{{Name: "destroy_play", Args: map[string]any{"playId": "play-1", "confirm": true}}},
			wantOut:   "destroyed",
		},
		{
			name:      "playgrounds with a query",
			args:      []string{"playgrounds", "kubernetes", "-arg", "limit=5"},
			wantCalls: []toolCall{{Name: "search_playgrounds", Args: map[string]any{"query": "kubernetes", "limit": float64(5)}}},
		},
		{
			name: "call merges -args and -arg, -arg wins",
			args: []string{"call", "write_file", "-args", `{"playId":"p1","path":"/tmp/a","mode":"0644"}`,
				"-arg", "path=/etc/lab.yaml", "-arg", "content=@" + manifest},
			wantCalls: []toolCall{{Name: "write_file", Args: map[string]any{
				"playId": "p1", "path": "/etc/lab.yaml", "mode": "0644", "content": "kind: playground\n",
			}}},
		},
		{
			name:    "tools lists names and first description lines",
			args:    []string{"tools"},
			wantOut: "list_plays          List running and stopped plays.\n",
		},
		{
			name:    "tools shows one input schema",
			args:    []string{"tools", "get_play"},
			wantOut: "Input schema:\n{\n  \"properties\"",
		},
		{
			name:    "tools json keeps < and > as they are",
			args:    []string{"tools", "start_play", "-json"},
			wantOut: `"description": "Start a fresh <playground>."`,
		},
		{
			name:      "json output keeps the raw result",
			args:      []string{"list", "-json"},
			wantCalls: []toolCall{{Name: "list_plays", Args: map[string]any{}}},
			wantOut:   "\"text\": \"play-1  docker  running\"",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			out, calls, err := runFake(t, testToken, tt.args...)
			if err != nil {
				t.Fatalf("run(%q) error = %v", tt.args, err)
			}
			if diff := cmp.Diff(tt.wantCalls, calls); diff != "" {
				t.Errorf("run(%q) tool calls mismatch (-want +got):\n%s", tt.args, diff)
			}
			if !strings.Contains(out, tt.wantOut) {
				t.Errorf("run(%q) stdout = %q, want it to contain %q", tt.args, out, tt.wantOut)
			}
		})
	}
}

func TestRun_Errors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		token   string
		args    []string
		wantErr string // substring of the error
	}{
		{name: "no command", token: testToken, wantErr: "no command given"},
		{name: "unknown command", token: testToken, args: []string{"launch"}, wantErr: `unknown command "launch"`},
		{name: "unknown flag", token: testToken, args: []string{"list", "-verbose"}, wantErr: "flag provided but not defined: -verbose"},
		{name: "missing playground", token: testToken, args: []string{"create"}, wantErr: "usage: ixlabs-client create"},
		{name: "extra argument", token: testToken, args: []string{"delete", "a", "true", "c"}, wantErr: "usage: ixlabs-client delete <play-id> [true]"},
		{name: "delete confirmed by a word other than true", token: testToken, args: []string{"delete", "a", "yes"}, wantErr: `want true or false after the play ID, got "yes"`},
		{name: "malformed -arg", token: testToken, args: []string{"list", "-arg", "nokey"}, wantErr: "want key=value"},
		{name: "-args not an object", token: testToken, args: []string{"list", "-args", "[1]"}, wantErr: "want a JSON object"},
		{name: "-args with trailing data", token: testToken, args: []string{"list", "-args", `{"a":1} {}`}, wantErr: "-args: invalid character"},
		{name: "non-positive timeout", token: testToken, args: []string{"list", "-timeout", "0s"}, wantErr: "-timeout must be positive"},
		{name: "protected tool without token", args: []string{"list"}, wantErr: "export it as IXLABS_TOKEN"},
		{name: "rejected token", token: "revoked", args: []string{"list"}, wantErr: "may be expired or revoked"},
		{name: "tool reports an error", token: testToken, args: []string{"delete", "missing", "true"}, wantErr: "destroy_play: tool reported an error"},
		{name: "unknown tool", token: testToken, args: []string{"tools", "nope"}, wantErr: `no tool "nope"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, _, err := runFake(t, tt.token, tt.args...)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("run(%q) error = %v, want it to contain %q", tt.args, err, tt.wantErr)
			}
		})
	}
}

func TestRun_FlagErrorPrintsOnlyUsage(t *testing.T) {
	t.Parallel()

	var stderr bytes.Buffer
	err := run(t.Context(), []string{"list", "-verbose"}, noEnv, nil, io.Discard, &stderr)
	if err == nil {
		t.Fatal("run(list -verbose) error = nil, want an error")
	}
	if !strings.HasPrefix(stderr.String(), "ixlabs-client manages") {
		t.Errorf("run(list -verbose) stderr = %q, want only the usage text, since main prints the error", stderr.String())
	}
}

func TestRun_Endpoint(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		env     map[string]string
		wantURL string
	}{
		{
			name:    "default",
			env:     map[string]string{envToken: testToken},
			wantURL: "https://labs.iximiuz.com/mcp",
		},
		{
			name:    "IXLABS_MCP_URL",
			env:     map[string]string{envToken: testToken, envEndpoint: "http://localhost:8080/custom"},
			wantURL: "http://localhost:8080/custom",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			labs := &fakeLabs{}
			if _, _, err := runAgainst(t, labs, tt.env, "list"); err != nil {
				t.Fatalf("run(list) error = %v", err)
			}
			// initialize, notifications/initialized, tools/call and DELETE
			want := slices.Repeat([]string{tt.wantURL}, 4)
			if diff := cmp.Diff(want, labs.requestURLs()); diff != "" {
				t.Errorf("run(list) request URLs mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestRun_Help(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	err := run(t.Context(), []string{"help"}, noEnv, nil, &stdout, &stderr)
	if !errors.Is(err, flag.ErrHelp) {
		t.Errorf("run(help) error = %v, want flag.ErrHelp", err)
	}
	if !strings.Contains(stderr.String(), "Commands:") {
		t.Errorf("run(help) stderr = %q, want the usage text", stderr.String())
	}
}

func TestRun_ToolErrorStillPrintsResult(t *testing.T) {
	t.Parallel()

	out, _, err := runFake(t, testToken, "delete", "missing", "true")
	if !errors.Is(err, errToolFailed) {
		t.Fatalf("run(delete missing true) error = %v, want errToolFailed", err)
	}
	if want := "play missing not found\n"; out != want {
		t.Errorf("run(delete missing true) stdout = %q, want %q", out, want)
	}
}

func TestRun_DeleteConfirmation(t *testing.T) {
	t.Parallel()

	const hint = "hint: to destroy the play, confirm it: ixlabs-client delete play-1 true"
	tests := []struct {
		name     string
		args     []string
		wantArgs map[string]any // what destroy_play receives
		wantOut  string
		wantErr  error // nil means success
		wantHint bool
	}{
		{
			name:     "true destroys",
			args:     []string{"delete", "play-1", "true"},
			wantArgs: map[string]any{"playId": "play-1", "confirm": true},
			wantOut:  "destroyed\n",
		},
		{
			name:     "no confirmation",
			args:     []string{"delete", "play-1"},
			wantArgs: map[string]any{"playId": "play-1"},
			wantOut:  "Destroying is irreversible; pass confirm: true.\n",
			wantErr:  errToolFailed,
			wantHint: true,
		},
		{
			name:     "false",
			args:     []string{"delete", "play-1", "false"},
			wantArgs: map[string]any{"playId": "play-1", "confirm": false},
			wantOut:  "Destroying is irreversible; pass confirm: true.\n",
			wantErr:  errToolFailed,
		},
		{
			name:     "true before the flags",
			args:     []string{"delete", "play-1", "true", "-json"},
			wantArgs: map[string]any{"playId": "play-1", "confirm": true},
			wantOut:  `"text": "destroyed"`,
		},
		{
			name:     "-arg confirms too",
			args:     []string{"delete", "play-1", "-arg", "confirm=true"},
			wantArgs: map[string]any{"playId": "play-1", "confirm": true},
			wantOut:  "destroyed\n",
		},
		{
			name:     "-arg false",
			args:     []string{"delete", "play-1", "-arg", "confirm=false"},
			wantArgs: map[string]any{"playId": "play-1", "confirm": false},
			wantOut:  "Destroying is irreversible; pass confirm: true.\n",
			wantErr:  errToolFailed,
		},
		{
			name:     "-arg wins over the argument",
			args:     []string{"delete", "play-1", "true", "-arg", "confirm=false"},
			wantArgs: map[string]any{"playId": "play-1", "confirm": false},
			wantOut:  "Destroying is irreversible; pass confirm: true.\n",
			wantErr:  errToolFailed,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			out, calls, err := runFake(t, testToken, tt.args...)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("run(%q) error = %v, want %v", tt.args, err, tt.wantErr)
			}
			if diff := cmp.Diff([]toolCall{{Name: "destroy_play", Args: tt.wantArgs}}, calls); diff != "" {
				t.Errorf("run(%q) tool calls mismatch (-want +got):\n%s", tt.args, diff)
			}
			if !strings.Contains(out, tt.wantOut) {
				t.Errorf("run(%q) stdout = %q, want it to contain %q", tt.args, out, tt.wantOut)
			}
			if gotHint := err != nil && strings.Contains(err.Error(), hint); gotHint != tt.wantHint {
				t.Errorf("run(%q) error = %v; contains %q: %v, want %v", tt.args, err, hint, gotHint, tt.wantHint)
			}
		})
	}
}

func TestRun_EndsTheSession(t *testing.T) {
	t.Parallel()

	labs := &fakeLabs{}
	if _, _, err := runAgainst(t, labs, map[string]string{envToken: testToken}, "get", "play-1"); err != nil {
		t.Fatalf("run(get play-1) error = %v", err)
	}
	if n := labs.openSessions(); n != 0 {
		t.Errorf("sessions left open after run = %d, want 0", n)
	}
}

// TestRun_EndsTheSessionAfterATimeout runs in a synctest bubble, whose fake
// clock lets the 30-second timeout pass as soon as every goroutine waits.
func TestRun_EndsTheSessionAfterATimeout(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		labs := &fakeLabs{stall: true}
		_, _, err := runAgainst(t, labs, map[string]string{envToken: testToken}, "list", "-timeout", "30s")
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("run(list -timeout 30s) error = %v, want context.DeadlineExceeded", err)
		}
		if n := labs.openSessions(); n != 0 {
			t.Errorf("sessions left open after the timeout = %d, want 0", n)
		}
	})
}

func TestRun_NoCommonProtocolVersion(t *testing.T) {
	t.Parallel()

	labs := &fakeLabs{versions: []string{"2024-11-05"}}
	_, calls, err := runAgainst(t, labs, map[string]string{envToken: testToken}, "list")
	if !errors.Is(err, mcp.ErrUnsupportedVersion) {
		t.Fatalf("run(list) error = %v, want mcp.ErrUnsupportedVersion", err)
	}
	if want := "hint: ixlabs-client speaks MCP protocol versions 2025-11-25, 2025-06-18, 2025-03-26"; !strings.Contains(err.Error(), want) {
		t.Errorf("run(list) error = %q, want it to contain %q", err, want)
	}
	if len(calls) != 0 {
		t.Errorf("run(list) made tool calls %v, want none", calls)
	}
}

func TestRun_Version(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	if err := run(t.Context(), []string{"version"}, noEnv, nil, &stdout, io.Discard); err != nil {
		t.Fatalf("run(version) error = %v", err)
	}
	if want := "ixlabs-client devel (MCP protocol versions 2025-11-25, 2025-06-18, 2025-03-26)\n"; stdout.String() != want {
		t.Errorf("run(version) stdout = %q, want %q", stdout.String(), want)
	}
}

func TestPickParam(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		schema  json.RawMessage
		want    string
		wantErr error
	}{
		{name: "preferred name", schema: json.RawMessage(`{"properties":{"id":{},"playId":{}}}`), want: "playId"},
		{name: "single required property", schema: json.RawMessage(`{"properties":{"play_ref":{},"x":{}},"required":["play_ref"]}`), want: "play_ref"},
		{name: "ambiguous", schema: json.RawMessage(`{"properties":{"a":{},"b":{}},"required":["a","b"]}`), wantErr: errNoParam},
		{name: "no schema", wantErr: errNoParam},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tool := mcp.Tool{Name: "get_play", InputSchema: tt.schema}
			got, err := pickParam(tool, "playId", "play_id", "play", "id")
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("pickParam(%s) error = %v, want %v", tt.schema, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("pickParam(%s) = %q, want %q", tt.schema, got, tt.want)
			}
		})
	}
}

func TestParseArg(t *testing.T) {
	t.Parallel()

	files := map[string]string{"lab.yaml": "kind: playground\n"}
	readFile := func(path string) ([]byte, error) {
		s, ok := files[path]
		if !ok {
			return nil, os.ErrNotExist
		}
		return []byte(s), nil
	}
	tests := []struct {
		in       string
		wantKey  string
		wantVal  any
		wantFail bool
	}{
		{in: "playground=docker", wantKey: "playground", wantVal: "docker"},
		{in: "cmd=uname -a", wantKey: "cmd", wantVal: "uname -a"},
		{in: "port=8080", wantKey: "port", wantVal: json.Number("8080")},
		{in: "big=12345678901234567890", wantKey: "big", wantVal: json.Number("12345678901234567890")},
		{in: "on=true", wantKey: "on", wantVal: true},
		{in: `title="2024"`, wantKey: "title", wantVal: "2024"},
		{in: `obj={"a":[1]}`, wantKey: "obj", wantVal: map[string]any{"a": []any{json.Number("1")}}},
		{in: "empty=", wantKey: "empty", wantVal: ""},
		{in: "eq=a=b", wantKey: "eq", wantVal: "a=b"},
		{in: "manifest=@lab.yaml", wantKey: "manifest", wantVal: "kind: playground\n"},
		{in: "manifest=@missing.yaml", wantFail: true},
		{in: "novalue", wantFail: true},
		{in: "=v", wantFail: true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			t.Parallel()
			key, val, err := parseArg(tt.in, readFile)
			if (err != nil) != tt.wantFail {
				t.Fatalf("parseArg(%q) error = %v, want failure %v", tt.in, err, tt.wantFail)
			}
			if key != tt.wantKey {
				t.Errorf("parseArg(%q) key = %q, want %q", tt.in, key, tt.wantKey)
			}
			if diff := cmp.Diff(tt.wantVal, val); diff != "" {
				t.Errorf("parseArg(%q) value mismatch (-want +got):\n%s", tt.in, diff)
			}
		})
	}
}

func TestPrintResult(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		res  *mcp.ToolResult
		want string
	}{
		{
			name: "text without its trailing newlines",
			res:  &mcp.ToolResult{Content: []mcp.Content{{Type: "text", Text: "line 1\nline 2\n\n"}}},
			want: "line 1\nline 2\n",
		},
		{
			name: "resource links",
			res: &mcp.ToolResult{Content: []mcp.Content{
				{Type: "resource_link", Name: "terminal", URI: "https://labs.iximiuz.com/playgrounds/p1"},
				{Type: "resource_link", URI: "https://labs.iximiuz.com/playgrounds/p2"},
			}},
			want: "terminal: https://labs.iximiuz.com/playgrounds/p1\nhttps://labs.iximiuz.com/playgrounds/p2\n",
		},
		{
			name: "embedded resources",
			res: &mcp.ToolResult{Content: []mcp.Content{
				{Type: "resource", Resource: mcp.ResourceContents{URI: "file:///etc/hostname", Text: "dev-01\n"}},
				{Type: "resource", Resource: mcp.ResourceContents{URI: "file:///bin/true", MIMEType: "application/octet-stream"}},
			}},
			want: "dev-01\n[resource file:///bin/true]\n",
		},
		{
			name: "image",
			res:  &mcp.ToolResult{Content: []mcp.Content{{Type: "image", MIMEType: "image/png"}}},
			want: "[image content, image/png]\n",
		},
		{
			name: "structured content only",
			res:  &mcp.ToolResult{StructuredContent: json.RawMessage(`{"plays":[{"id":"p1","note":"<b>&"}]}`)},
			want: "{\n  \"plays\": [\n    {\n      \"id\": \"p1\",\n      \"note\": \"<b>&\"\n    }\n  ]\n}\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var out strings.Builder
			if err := printResult(&out, tt.res); err != nil {
				t.Fatalf("printResult() error = %v", err)
			}
			if got := out.String(); got != tt.want {
				t.Errorf("printResult() wrote %q, want %q", got, tt.want)
			}
		})
	}
}
