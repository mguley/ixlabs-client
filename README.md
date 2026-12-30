#### ixlabs-client

`ixlabs-client` is a small command-line client for [iximiuz Labs MCP](https://labs.iximiuz.com/docs/labs-mcp).
It lists, starts, inspects and deletes Labs playgrounds, and can call any of the 45 Labs MCP tools.

It is meant to be run by people and by agents (LLMs) that need throwaway Linux, Docker or Kubernetes sandboxes.

It speaks MCP over HTTP directly, on the Streamable HTTP transport. Each run opens a session with the `initialize` handshake, where client and server agree
on a protocol version (ixlabs-client speaks 2025-11-25, 2025-06-18 and 2025-03-26), and ends the session when it's done. 

It has no dependencies outside the Go standard library; `go-cmp` is used only in tests.

- [LABS-MCP-NOTES.md](LABS-MCP-NOTES.md) collects what the Labs docs and the MCP specification say about the server, and which protocol revision ixlabs-client uses with it.
- [LABS-MCP-TOOLS.md](LABS-MCP-TOOLS.md) lists all 45 tools with every argument and result field, as the server's `tools/list` described them on 2026-12-14.

#### How is this different from labctl?

[labctl](https://github.com/iximiuz/labctl) is the official, general-purpose CLI for iximiuz Labs. It provides playground lifecycle management, SSH access, port forwarding, file transfers, IDE integration, content authoring, and skills for AI agents.

**ixlabs-client is not a replacement for labctl.** It is a small, MCP-focused CLI that communicates directly with the iximiuz Labs MCP server over Streamable HTTP.

Its focus is on:

- Dynamic MCP tool discovery through `tools/list`.
- Runtime inspection of tool input schemas.
- Generic invocation of MCP tools through `tools/call`.
- Machine-readable JSON output.
- Non-interactive, token-based authentication.
- A standard library only - Go implementation.

It is useful for shell scripts, CI pipelines, MCP testing and debugging, and agents that have shell access but do not require a native MCP integration.

Both clients operate on the same underlying iximiuz Labs platform and have overlapping functionality. 
If you need interactive SSH, port forwarding, remote development, or comprehensive platform management, labctl is the better choice.

If you specifically need to discover, inspect, and invoke Labs MCP tools from the command line, ixlabs-client provides a minimal interface for that purpose.

#### Install

Requires Go 1.27.5 or newer.

```sh
go install github.com/mguley/ixlabs-client@latest
ixlabs-client version
```

Or build from a checkout, into `bin/ixlabs-client`:

```sh
make build            # or: go build -o bin/ixlabs-client .
bin/ixlabs-client version
```

#### Go and golangci-lint for this repository

On Linux (amd64 or arm64), two scripts install the pinned Go (1.27.5) and golangci-lint (2.16.0) into `.tools/` in the repository, after checking each
download against its published SHA-256 checksum. They change nothing outside the repository, so they need no `sudo`, and running one again changes nothing.

```sh
bash tool/install-go.sh               # or: make install-go
bash tool/install-golangci-lint.sh    # or: make install-golangci-lint
```

Each script ends by printing the `export PATH=...` line that puts its tool first on `PATH` in your shell.

`make` doesn't need it: once the tools are in `.tools/`, every target uses them, whatever else is on `PATH`.

#### Authentication

The token is read **only** from the `IXLABS_TOKEN` environment variable. 

It is never taken from a flag or argument, so it doesn't end up in shell history, process listings or an agent's transcript of commands.

1. In Labs, open **Account → Connected apps** and create a personal access token (lifetime 1 to 365 days). `labctl auth token` also prints one.
2. For agents, give the token only the `playground:read` and `playground:write` scopes. That is all the commands below need.
3. Export it in the shell or agent runtime that runs `ixlabs-client`:

```sh
export IXLABS_TOKEN='...'   # paste it here, not into a chat
```

Without a token only the discovery tools work (`ixlabs-client tools`, `ixlabs-client playgrounds`, `search_content`, `get_playground`, and so on). 
Calls that need a token fail with a hint that says what to fix.

`IXLABS_MCP_URL` overrides the endpoint (default `https://labs.iximiuz.com/mcp`); it's for testing. 

The token is sent to that endpoint, so point it only at a server you trust.

#### Commands

| Command | What it does | Labs MCP tool |
|---|---|---|
| `ixlabs-client list` | List your plays, running and stopped | `list_plays` |
| `ixlabs-client create <playground>` | Start a new play from an official, community or custom playground (`docker`, `k3s`, `ubuntu-24-04`, your own) | `start_play` |
| `ixlabs-client get <play-id>` | Show a play's status, machines and expiry | `get_play` |
| `ixlabs-client delete <play-id> [true]` | Destroy a play and all its state. **Irreversible.** Only `true` destroys: it sets the tool's `confirm` argument, and without it the server declines and nothing changes | `destroy_play` |
| `ixlabs-client playgrounds [query]` | Search playgrounds you can start | `search_playgrounds` |
| `ixlabs-client tools [tool]` | List all tools, or show one tool's description and input schema | `tools/list` |
| `ixlabs-client call <tool>` | Call any Labs MCP tool with the arguments you give | any |
| `ixlabs-client version` | Print the version and the MCP protocol versions it speaks | |

Flags work with every command, before or after the positional argument:

- `-arg key=value` adds one tool argument. Repeat it for more. The value is parsed as JSON when it is valid JSON (`42`, `true`, `{"a":1}`, `"quoted"`),
  and is a plain string otherwise. `key=@path` reads a file as a string, which is how you pass a playground manifest.
- `-args '{"key": "value"}'` passes all arguments as one JSON object. `-arg` wins when both set the same key.
- `-json` prints the tool's full JSON result instead of its text.
- `-timeout 5m` gives up after this long (default 5 minutes). The session is still ended after a timeout or Ctrl-C.

Exit status is 0 on success and 1 on any failure, including a tool that reports an error (its message is still printed). 
If the server and ixlabs-client share no protocol version, the error says which versions each side has.

#### Why `get` and `delete` read the tool schema first

Each tool's argument names come from its input schema, which the server publishes in `tools/list`. 

`get` and `delete` read the tool's input schema from the server and pick the argument that takes the play ID (`playId`, `play_id`, `play`, `id`, or the only required one).

If the schema is ever ambiguous, the error names the arguments and suggests the `ixlabs-client call` form. `create` doesn't need this: the docs' example gives `start_play` the
argument `{"playground": "<name>"}`.

`destroy_play` also takes `confirm`, which must be `true` for the play to be destroyed. 
Without it the server answers `Destroying is irreversible; pass confirm: true.`, destroys nothing, and ixlabs-client adds a hint with the command that confirms.
`true` (or `false`) after the play ID sets `confirm`; so does `-arg confirm=true`, which wins when both are given.

#### Examples

```sh
# What can I start?
ixlabs-client playgrounds docker

# Start a Docker sandbox, then check on it
ixlabs-client create docker
ixlabs-client get <play-id>

# Run a command in it (look up the exact arguments first)
ixlabs-client tools run_shell_command
ixlabs-client call run_shell_command -arg playId=<play-id> -arg "cmd=docker ps" -arg machine=<machine-id>

# Clean up: true confirms; without it nothing is destroyed
ixlabs-client delete <play-id> true

# Machine-readable output for an agent
ixlabs-client list -json
```

The argument names in the `run_shell_command` example are an illustration; `ixlabs-client tools <tool>` shows every argument a tool takes, as the server describes it.

#### Custom environments

A custom playground is defined by a YAML manifest (machines, drives, networks, init tasks, tabs, access control) on top of a base such as `flexbox`, `docker` or `k3s`.

See the [manifest reference](https://labs.iximiuz.com/docs/custom-playgrounds/manifest-reference).

```sh
# 1. See what create_playground expects
ixlabs-client tools create_playground

# 2. Create it, with the arguments from step 1 in a JSON file
ixlabs-client call create_playground -args "$(cat my-lab.json)"

# 3. Start a play from it like any other playground
ixlabs-client create <your-playground-name>
```

`create_playground` takes the manifest's parts as separate arguments (`base`, `title`, `machines`, `networks`, `tabs`, `initTasks`, and so on),
not one YAML document.

`update_playground`, `remove_playground` and `save_play_as_playground` work the same way through `ixlabs-client call`; `remove_playground`, like `destroy_play`,
deletes only with `confirm: true`.

#### Make targets

`make help` lists every target. The Labs MCP ones run `bin/ixlabs-client`, building it first when a Go file has changed:

| Target | Runs |
|---|---|
| `make list` | `ixlabs-client list` |
| `make create PLAYGROUND=docker` | `ixlabs-client create docker` |
| `make get PLAY=<play-id>` | `ixlabs-client get <play-id>` |
| `make delete PLAY=<play-id> CONFIRM=true` | `ixlabs-client delete <play-id> true` (**irreversible**; without `CONFIRM=true` nothing is destroyed) |
| `make playgrounds [QUERY=k3s]` | `ixlabs-client playgrounds [k3s]` |
| `make tools [TOOL=get_play]` | `ixlabs-client tools [get_play]` |
| `make call TOOL=<tool> [ARGS='{"key":"value"}']` | `ixlabs-client call <tool> -args '{"key":"value"}'` |
| `make version` | `ixlabs-client version` |

`FLAGS` adds flags to any of them, as in `make list FLAGS=-json` or `make create PLAYGROUND=k3s FLAGS='-arg title=demo -timeout 10m'`. 

make prints each command before running it; `make -s` prints only what ixlabs-client prints, which is what a program reading `-json` output needs.

The token still comes only from `IXLABS_TOKEN` in your environment. Don't put it on the make command line (`make list IXLABS_TOKEN=...`), where your shell
would keep it in its history. 

make expands `$` in the values you pass, so write `$$` for a `$` that should reach the tool, as in `make call TOOL=run_shell_command ARGS='{"playId":"<play-id>","command":"echo $$HOME"}'`.

#### For agents

- Run `ixlabs-client tools <name>` before calling a tool you haven't used, and use `-json` when you need to parse the result.
- Plays expire on their own, but delete them when the work is done: `ixlabs-client delete <play-id> true`. Use `stop_play` instead to keep a play's state for later.
- `destroy_play` can't be undone. `expose_port` and `expose_shell` return URLs that only the play's owner, signed in to Labs, can open,
  unless the call sets `access: public` and `confirmPublic: true`; then anyone with the link can open them.
- Never print or log `IXLABS_TOKEN`.

#### Development

```sh
make check   # gofmt check, go vet, go fix -diff, then go test -race ./...
make lint    # golangci-lint run ./...
make fuzz    # fuzz the event-stream reader for 30s; FUZZTIME=5m for longer
```

`make fmt` and `make fix` apply what `make check` checks. Each target is a command or two you can also run by hand; `make help` lists them all.

The tests need no network. They run the whole CLI, and the MCP client, against fake Labs MCP servers on the in-memory network of `httptest.NewTestServer`.
They cover the handshake and version negotiation, sessions and their renewal, request headers, JSON and event-stream responses, HTTP and JSON-RPC errors,
and the hints the CLI prints. The timeout test runs in a `testing/synctest` bubble, so its fake clock passes 30 seconds at once.

The event-stream reader parses what a server sends, so it has a fuzz test, which `make fuzz` runs.
