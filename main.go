// The ixlabs-client command manages iximiuz Labs playgrounds through Labs MCP
// (https://labs.iximiuz.com/mcp). It lists, starts, inspects and destroys
// plays, and can call any other Labs MCP tool, so that people and coding
// agents can use Labs VMs as sandboxes from a shell.
//
// The access token comes from the IXLABS_TOKEN environment variable, never
// from flags or arguments, so it stays out of shell history and process
// listings.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/mguley/ixlabs-client/internal/mcp"
)

// defaultEndpoint is the Labs MCP endpoint used unless IXLABS_MCP_URL is set.
const defaultEndpoint = "https://labs.iximiuz.com/mcp"

// Environment variables ixlabs-client reads.
const (
	envToken    = "IXLABS_TOKEN"
	envEndpoint = "IXLABS_MCP_URL"
)

// endSessionTimeout bounds how long ixlabs-client waits for the server to end the
// MCP session after a command.
const endSessionTimeout = 5 * time.Second

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Getenv, http.DefaultClient, os.Stdout, os.Stderr)
	stop()
	if err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "ixlabs-client:", err)
		os.Exit(1)
	}
}

// run executes one ixlabs-client command line. It reads the token and the endpoint
// with getenv, sends its requests with httpClient, writes results to stdout
// and usage text to stderr, and returns any failure as an error.
func run(
	ctx context.Context,
	args []string,
	getenv func(string) string,
	httpClient *http.Client,
	stdout, stderr io.Writer,
) error {
	if len(args) == 0 {
		printUsage(stderr)
		return errors.New("no command given")
	}
	name, rest := args[0], args[1:]
	switch name {
	case "-h", "-help", "--help", "help":
		printUsage(stderr)
		return flag.ErrHelp
	case "version":
		_, err := fmt.Fprintf(stdout, "ixlabs-client %s (MCP protocol versions %s)\n",
			version(), strings.Join(mcp.SupportedVersions(), ", "))
		return err
	}
	cmd, ok := commands[name]
	if !ok {
		printUsage(stderr)
		return fmt.Errorf("unknown command %q", name)
	}
	opts, positional, err := parseFlags(name, rest, stderr)
	if err != nil {
		return err
	}
	if len(positional) < cmd.minArgs || len(positional) > cmd.maxArgs {
		return fmt.Errorf("usage: ixlabs-client %s", cmd.usage)
	}

	token := getenv(envToken)
	client := &mcp.Client{
		Endpoint:   cmp.Or(getenv(envEndpoint), defaultEndpoint),
		Token:      token,
		ClientInfo: mcp.Implementation{Name: "ixlabs-client", Version: version()},
		HTTPClient: httpClient,
	}
	ctx, cancel := context.WithTimeout(ctx, opts.timeout)
	defer cancel()
	err = cmd.run(ctx, &app{client: client, opts: opts, stdout: stdout}, positional)
	endSession(ctx, client)
	return explain(err, token != "")
}

// endSession asks the server to end the MCP session the command used. It has
// a deadline of its own, so it also runs after the command timed out or was
// interrupted. A failure is ignored: servers expire idle sessions anyway.
func endSession(ctx context.Context, c *mcp.Client) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), endSessionTimeout)
	defer cancel()
	_ = c.Close(ctx)
}

// explain adds a hint to err when there is advice a person or agent can act
// on. It returns other errors, nil included, unchanged.
func explain(err error, haveToken bool) error {
	var hint string
	httpErr, isHTTP := errors.AsType[*mcp.HTTPError](err)
	switch {
	case errors.Is(err, mcp.ErrUnsupportedVersion):
		hint = "ixlabs-client speaks MCP protocol versions " + strings.Join(mcp.SupportedVersions(), ", ") +
			" and the server accepts none of them; ixlabs-client needs an update"
	case !isHTTP:
		return err
	case httpErr.StatusCode == http.StatusUnauthorized && !haveToken:
		hint = "this tool needs a Labs access token; create one under Account → Connected apps and export it as " + envToken
	case httpErr.StatusCode == http.StatusUnauthorized:
		hint = "the server rejected " + envToken + "; it may be expired or revoked"
	case httpErr.StatusCode == http.StatusForbidden:
		hint = "the token lacks the scope this tool needs (playground tools need playground:read or playground:write)"
	default:
		return err
	}
	return withHint(err, hint)
}

// withHint adds advice on how to fix err, which main prints on a line of its
// own after the error.
func withHint(err error, hint string) error {
	return fmt.Errorf("%w\nhint: %s", err, hint)
}

// version reports the module version ixlabs-client was built from: the tag for
// "go install ...@v1.2.3", a pseudo-version for a build in a Git checkout,
// and "devel" for a build without version information, such as a test.
func version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return "devel"
	}
	return info.Main.Version
}

// printUsage writes the usage text to w. A failed write is ignored: w is
// stderr, and there is nowhere left to report it.
func printUsage(w io.Writer) {
	_, _ = io.WriteString(w, usage)
}

const usage = `ixlabs-client manages iximiuz Labs playgrounds through Labs MCP.

Usage:
  ixlabs-client <command> [flags] [arguments]

Commands:
  list                    list your plays, running and stopped (list_plays)
  create <playground>     start a new play from an official, community or
                          custom playground, e.g. docker, k3s (start_play)
  get <play-id>           show a play's status, machines and expiry (get_play)
  delete <play-id> [true] destroy a play and all its state, irreversibly. Only
                          true destroys: it sets the tool's confirm argument,
                          and without it the server declines (destroy_play)
  playgrounds [query]     search official, community and your custom
                          playgrounds (search_playgrounds)
  tools [tool]            list Labs MCP tools, or show one tool's input schema
  call <tool>             call any Labs MCP tool, e.g. run_shell_command
  version                 print the version

Flags (any command, before or after arguments):
  -json                   print the full JSON result instead of text
  -timeout duration       give up after this long (default 5m0s)
  -arg key=value          tool argument, repeatable; value is parsed as JSON
                          when valid (42, true, {"a":1}, "quoted") and is a
                          string otherwise; key=@path reads the file as a string
  -args json              tool arguments as one JSON object; -arg wins on
                          conflicts

Environment:
  IXLABS_TOKEN            Labs access token (Account → Connected apps, or
                          labctl auth token). Only discovery tools work
                          without it. Use a token limited to playground:*
                          scopes for agents.
  IXLABS_MCP_URL          MCP endpoint (default https://labs.iximiuz.com/mcp)

Exit status is 0 on success and 1 on any failure, including a tool that
reports an error.
`
