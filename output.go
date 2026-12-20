package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/mguley/ixlabs-client/internal/mcp"
)

// printResult writes a tool result for reading, one line or block per
// content item. A result without content items is printed as its structured
// content, in JSON.
func printResult(w io.Writer, res *mcp.ToolResult) error {
	if len(res.Content) == 0 && len(res.StructuredContent) > 0 {
		return printJSON(w, res.StructuredContent)
	}
	for _, c := range res.Content {
		if _, err := fmt.Fprintln(w, strings.TrimRight(contentText(c), "\n")); err != nil {
			return err
		}
	}
	return nil
}

// contentText returns a content item as text: text as it is, a link as
// "name: uri", an embedded resource as its text, and anything else, such as
// an image or a binary resource, as a placeholder in brackets.
func contentText(c mcp.Content) string {
	switch c.Type {
	case "text":
		return c.Text
	case "resource_link":
		if c.Name == "" {
			return c.URI
		}
		return c.Name + ": " + c.URI
	case "resource":
		if c.Resource.Text != "" {
			return c.Resource.Text
		}
		return "[resource " + c.Resource.URI + "]"
	default:
		return fmt.Sprintf("[%s content, %s]", c.Type, c.MIMEType)
	}
}

// printTool writes one tool's name, title, description, annotations and
// input schema.
func printTool(w io.Writer, t mcp.Tool) error {
	var b strings.Builder
	b.WriteString(t.Name + "\n")
	if t.Title != "" {
		b.WriteString(t.Title + "\n")
	}
	if t.Description != "" {
		b.WriteString("\n" + strings.TrimSpace(t.Description) + "\n")
	}
	if len(t.Annotations) > 0 {
		b.WriteString("\nAnnotations:\n")
		if err := printJSON(&b, t.Annotations); err != nil {
			return err
		}
	}
	b.WriteString("\nInput schema:\n")
	if err := printJSON(&b, t.InputSchema); err != nil {
		return err
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// printToolList writes one line per tool: its name and the first line of its
// description, in aligned columns.
func printToolList(w io.Writer, tools []mcp.Tool) error {
	width := 0
	for _, t := range tools {
		width = max(width, len(t.Name))
	}
	var b strings.Builder
	for _, t := range tools {
		summary, _, _ := strings.Cut(strings.TrimSpace(t.Description), "\n")
		fmt.Fprintf(&b, "%-*s  %s\n", width, t.Name, summary)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// printJSON writes v as indented JSON. A json.RawMessage is re-indented as it
// is, so fields this program doesn't model are kept. Characters such as < and
// & stay as they are rather than being escaped for HTML, since the output is
// read in a terminal or by a program.
func printJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
