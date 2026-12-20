package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/mguley/ixlabs-client/internal/mcp"
)

// Labs MCP tools the convenience commands call.
const (
	toolListPlays         = "list_plays"
	toolStartPlay         = "start_play"
	toolGetPlay           = "get_play"
	toolDestroyPlay       = "destroy_play"
	toolSearchPlaygrounds = "search_playgrounds"
)

// argConfirm is the argument of destroy_play that must be true for the play
// to be destroyed, as the tool's input schema describes it.
const argConfirm = "confirm"

// A command is one ixlabs-client subcommand.
type command struct {
	usage            string // the command line after "ixlabs-client", for usage errors
	minArgs, maxArgs int    // how many positional arguments it takes
	run              func(ctx context.Context, a *app, args []string) error
}

// commands are the subcommands by name; run handles version and help itself.
var commands = map[string]command{
	"list":        {usage: "list [-arg key=value]...", run: runList},
	"create":      {usage: "create <playground> [-arg key=value]...", minArgs: 1, maxArgs: 1, run: runCreate},
	"get":         {usage: "get <play-id>", minArgs: 1, maxArgs: 1, run: runGet},
	"delete":      {usage: "delete <play-id> [true]", minArgs: 1, maxArgs: 2, run: runDelete},
	"playgrounds": {usage: "playgrounds [query] [-arg key=value]...", maxArgs: 1, run: runPlaygrounds},
	"tools":       {usage: "tools [tool]", maxArgs: 1, run: runTools},
	"call":        {usage: "call <tool> [-arg key=value]... [-args json]", minArgs: 1, maxArgs: 1, run: runCall},
}

// app is what a command works with: the Labs MCP client, the flags, and where
// results go.
type app struct {
	client *mcp.Client
	opts   options
	stdout io.Writer
}

func runList(ctx context.Context, a *app, _ []string) error {
	return a.callAndPrint(ctx, toolListPlays, nil)
}

// runCreate starts a play. The Labs docs give start_play's argument as
// {"playground": "<name>"}, so no schema lookup is needed.
func runCreate(ctx context.Context, a *app, args []string) error {
	return a.callAndPrint(ctx, toolStartPlay, map[string]any{"playground": args[0]})
}

func runGet(ctx context.Context, a *app, args []string) error {
	return a.callWithID(ctx, toolGetPlay, args[0], nil)
}

// runDelete destroys a play. destroy_play destroys only when its confirm
// argument is true, which "delete <play-id> true" sets; "false" sets it to
// false. Without a confirm value the server declines, nothing changes, and
// the error says how to confirm.
func runDelete(ctx context.Context, a *app, args []string) error {
	id := args[0]
	var extra map[string]any
	if len(args) == 2 {
		confirm, err := parseConfirm(args[1])
		if err != nil {
			return err
		}
		extra = map[string]any{argConfirm: confirm}
	}
	err := a.callWithID(ctx, toolDestroyPlay, id, extra)
	confirmGiven := extra != nil || a.opts.args[argConfirm] != nil // as an argument, or with -arg or -args
	if !confirmGiven && errors.Is(err, errToolFailed) {
		return withHint(err, "to destroy the play, confirm it: ixlabs-client delete "+id+" true")
	}
	return err
}

// parseConfirm parses the optional argument of delete, which becomes
// destroy_play's confirm argument. Like that JSON boolean, it is true or false.
func parseConfirm(s string) (bool, error) {
	switch s {
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	return false, fmt.Errorf("want true or false after the play ID, got %q", s)
}

// runPlaygrounds searches the playgrounds. A query goes into whichever
// argument of search_playgrounds' schema takes it.
func runPlaygrounds(ctx context.Context, a *app, args []string) error {
	if len(args) == 0 {
		return a.callAndPrint(ctx, toolSearchPlaygrounds, nil)
	}
	tool, err := a.tool(ctx, toolSearchPlaygrounds)
	if err != nil {
		return err
	}
	param, err := pickParam(tool, "query", "q", "text", "search")
	if err != nil {
		return err
	}
	return a.callAndPrint(ctx, toolSearchPlaygrounds, map[string]any{param: args[0]})
}

// runTools lists the tools, or describes the one named.
func runTools(ctx context.Context, a *app, args []string) error {
	if len(args) == 1 {
		tool, err := a.tool(ctx, args[0])
		if err != nil {
			return err
		}
		if a.opts.jsonOutput {
			return printJSON(a.stdout, tool)
		}
		return printTool(a.stdout, tool)
	}
	tools, err := a.client.ListTools(ctx)
	if err != nil {
		return err
	}
	if a.opts.jsonOutput {
		return printJSON(a.stdout, tools)
	}
	return printToolList(a.stdout, tools)
}

func runCall(ctx context.Context, a *app, args []string) error {
	return a.callAndPrint(ctx, args[0], nil)
}

// callWithID calls a tool that takes a play ID, plus the arguments in extra,
// if any. The name of the ID argument is read from the tool's input schema.
func (a *app) callWithID(ctx context.Context, name, id string, extra map[string]any) error {
	tool, err := a.tool(ctx, name)
	if err != nil {
		return err
	}
	param, err := pickParam(tool, "playId", "play_id", "play", "id")
	if err != nil {
		return err
	}
	args := map[string]any{param: id}
	maps.Copy(args, extra)
	return a.callAndPrint(ctx, name, args)
}

// tool returns the named tool's definition from tools/list.
func (a *app) tool(ctx context.Context, name string) (mcp.Tool, error) {
	tools, err := a.client.ListTools(ctx)
	if err != nil {
		return mcp.Tool{}, err
	}
	i := slices.IndexFunc(tools, func(t mcp.Tool) bool { return t.Name == name })
	if i < 0 {
		return mcp.Tool{}, fmt.Errorf("the server offers no tool %q to this caller "+
			"(run \"ixlabs-client tools\" to see the tools; protected tools may need %s)", name, envToken)
	}
	return tools[i], nil
}

// errToolFailed reports a tool execution error: the tool ran, and its result,
// already printed, says what went wrong.
var errToolFailed = errors.New("tool reported an error")

// callAndPrint calls a tool with the base arguments, overridden by -args and
// -arg, and prints the result. A tool execution error is printed like any
// other result and then returned, wrapping errToolFailed, so that the exit
// status is non-zero.
func (a *app) callAndPrint(ctx context.Context, name string, base map[string]any) error {
	args := make(map[string]any, len(base)+len(a.opts.args))
	maps.Copy(args, base)
	maps.Copy(args, a.opts.args)

	res, err := a.client.CallTool(ctx, name, args)
	if err != nil {
		return err
	}
	if a.opts.jsonOutput {
		err = printJSON(a.stdout, res.Raw)
	} else {
		err = printResult(a.stdout, res)
	}
	if err != nil {
		return err
	}
	if res.IsError {
		return fmt.Errorf("%s: %w", name, errToolFailed)
	}
	return nil
}

// errNoParam reports that a tool's input schema has no argument a command
// can put its value in.
var errNoParam = errors.New("cannot tell which argument takes the value")

// pickParam chooses the argument of tool that a command's positional value
// belongs to: the first of preferred that the schema defines, or else the
// schema's only required property.
func pickParam(tool mcp.Tool, preferred ...string) (string, error) {
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
	}
	if len(tool.InputSchema) > 0 {
		if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
			return "", fmt.Errorf("%s: decode input schema: %w", tool.Name, err)
		}
	}
	for _, p := range preferred {
		if _, ok := schema.Properties[p]; ok {
			return p, nil
		}
	}
	if len(schema.Required) == 1 {
		return schema.Required[0], nil
	}
	props := slices.Sorted(maps.Keys(schema.Properties))
	return "", fmt.Errorf("%s: %w (arguments: %s); use \"ixlabs-client call %s -arg name=value\"",
		tool.Name, errNoParam, strings.Join(props, ", "), tool.Name)
}
