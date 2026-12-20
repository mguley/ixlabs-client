// Package mcp is a minimal client for MCP servers on the Streamable HTTP
// transport, such as iximiuz Labs MCP. It covers what a tool runner needs:
// listing tools and calling them.
//
// A [Client] opens a session with the initialize handshake on its first
// request. In the handshake the client and the server agree on a protocol
// version (see [SupportedVersions]). Every later request carries that version
// in the MCP-Protocol-Version header and, if the server issued one, the
// session ID in the Mcp-Session-Id header. [Client.Close] ends the session.
package mcp

import (
	"encoding/json"
	"slices"
)

// supportedVersions are the protocol revisions this client speaks, newest
// first. All of them use the Streamable HTTP transport; 2024-11-05 and older
// used the HTTP+SSE transport, which this package doesn't implement.
var supportedVersions = [...]string{"2025-11-25", "2025-06-18", "2025-03-26"}

// SupportedVersions returns the MCP protocol revisions the client speaks,
// newest first. The client offers the newest in the initialize handshake and
// accepts the server's answer if it is any of them.
func SupportedVersions() []string {
	return slices.Clone(supportedVersions[:])
}

// Implementation identifies an MCP client or server by name and version.
type Implementation struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// Tool describes one tool from tools/list. The schemas and annotations are
// kept as the server sent them.
type Tool struct {
	Name         string          `json:"name"`
	Title        string          `json:"title,omitempty"`
	Description  string          `json:"description,omitempty"`
	InputSchema  json.RawMessage `json:"inputSchema,omitempty"`
	OutputSchema json.RawMessage `json:"outputSchema,omitempty"`
	Annotations  json.RawMessage `json:"annotations,omitempty"`
}

// ToolResult is the result of tools/call. IsError reports a tool execution
// error, such as bad input or a failed API call: the call reached the tool,
// and Content says what went wrong.
type ToolResult struct {
	Content           []Content       `json:"content"`
	StructuredContent json.RawMessage `json:"structuredContent,omitempty"`
	IsError           bool            `json:"isError,omitempty"`

	// Raw is the complete result object as the server sent it, including
	// the fields this package doesn't model.
	Raw json.RawMessage `json:"-"`
}

// Content is one item of a tool result's content list. Which fields are set
// depends on Type: Text for "text"; URI, Name and MIMEType for
// "resource_link"; Resource for "resource"; MIMEType for "image" and
// "audio", whose data this package doesn't keep.
type Content struct {
	Type     string           `json:"type"`
	Text     string           `json:"text,omitempty"`
	URI      string           `json:"uri,omitempty"`
	Name     string           `json:"name,omitempty"`
	MIMEType string           `json:"mimeType,omitempty"`
	Resource ResourceContents `json:"resource,omitzero"`
}

// ResourceContents is a resource embedded in a tool result. Text is set for
// a text resource; of a binary one, only the URI and MIME type are kept.
type ResourceContents struct {
	URI      string `json:"uri"`
	MIMEType string `json:"mimeType,omitempty"`
	Text     string `json:"text,omitempty"`
}
