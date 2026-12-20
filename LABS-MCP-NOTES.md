#### iximiuz Labs MCP: research notes

Notes taken while building ixlabs-client, so that the sources behind it are in one place. 

They cover the five articles under https://labs.iximiuz.com/docs/labs-mcp, the Labs MCP landing page, the Custom Playgrounds docs, and the MCP specification.
Everything below is paraphrased from those pages, except the details marked as coming from the server's `tools/list`.

> **Protocol revision.** The Labs docs describe the stateless 2026-07-28
> revision of MCP (section 7.2). ixlabs-client uses the `initialize` handshake of the
> 2025 revisions (section 7.1), in which client and server agree on a protocol
> version they both speak.

Docs section (all read):

- Labs MCP Server (index): https://labs.iximiuz.com/docs/labs-mcp
- What is Labs MCP: https://labs.iximiuz.com/docs/labs-mcp/what-is-labs-mcp
- Connecting Your AI Tool: https://labs.iximiuz.com/docs/labs-mcp/connecting-your-ai-tool
- Scopes and Tools: https://labs.iximiuz.com/docs/labs-mcp/scopes-and-tools
- Labs MCP in Practice: https://labs.iximiuz.com/docs/labs-mcp/labs-mcp-in-practice
- How Labs MCP Works: https://labs.iximiuz.com/docs/labs-mcp/how-labs-mcp-works

Related pages also read: https://labs.iximiuz.com/labs-mcp (landing page), https://labs.iximiuz.com/docs/custom-playgrounds,
https://labs.iximiuz.com/docs/custom-playgrounds/building-blocks, https://labs.iximiuz.com/docs/custom-playgrounds/manifest-reference.

#### 1. What Labs MCP is

- The official iximiuz Labs MCP server. A remote HTTP server: nothing to install, one URL for every client.
- Endpoint: `https://labs.iximiuz.com/mcp` (POST only, per the docs).
- Transport, as the docs describe it: Streamable HTTP, MCP revision **2026-07-28** ("MCP 2.0"). Stateless: no `initialize` handshake, no sessions, no `Mcp-Session-Id`, no long-lived connections; every request is self-contained. 
  ixlabs-client uses the 2025 handshake instead (see the note at the top).
- Four uses the docs describe:
  1. Tutor: search the catalog, build learning plans, coach through a running challenge without spoilers.
  2. Playground builder: create custom playgrounds from a prompt (machines, distro, software, simulated failures), save them, restart with one call.
  3. Remote infrastructure for agents: up to 5 Linux VMs per playground in any network topology; the agent runs elsewhere (coding tool, CI, sandbox).
  4. Authoring (Pro only): drafts of tutorials, challenges, courses, posts.
- Whatever an agent does shows up in the web UI: running plays under My Playgrounds, custom playgrounds in the custom playgrounds dashboard.
- Progress (attempts, completions) is recorded server side and syncs with the browser.
- Limits such as concurrent playgrounds, play duration, VM size and disk size depend on the Labs plan.

#### 2. Authentication

- **OAuth (default)**: on the first *protected* tool call the client opens a browser consent screen. The client registers itself. 
  OAuth redirects to `http://localhost:<port>/callback`, so in remote VMs, containers and CI an access token is the simpler choice.
- **Access tokens (personal access tokens)** for headless use:
  - Create: Account → Connected apps → Create access token (https://labs.iximiuz.com/account). Pick name, scopes, lifetime. Shown once.
  - Or with labctl: `labctl auth login` then `labctl auth token` (`-q`, `--scope`, `--expires-in` flags).
  - Lifetime 1 to 365 days, no refresh token. Max 20 active tokens per account.
  - Sent as `Authorization: Bearer <token>`.
  - Revoke under Account → Connected apps; takes effect immediately.
- **Anonymous**: discovery tools (catalog/doc search, playground lookup) work without signing in. Authorization is lazy: requested on the first protected call.
- **Scope challenge**: if a tool needs a scope that wasn't granted, the server issues a challenge naming the missing scope (MCP's auth conventions
  use 401/403 with a `WWW-Authenticate: Bearer ...` header for this).
- Recommended for autonomous agents: a token limited to `playground:*` (VM access without touching learning progress, account settings, author profile).
- Client-side approval prompts are not the security boundary; the server enforces the grant on every request.
- Shell commands run only in plays you own, whatever the scopes.

#### 3. Scopes (8)

| Scope | Grants |
|---|---|
| `account:read` | profile, progress, daily practice |
| `account:write` | manage daily practice and email notifications |
| `learning:read` | see what you're working on, get coaching |
| `learning:write` | start/complete challenges, tutorials, courses, skill paths |
| `playground:read` | list and inspect playgrounds and plays |
| `playground:write` | start/manage plays, run shell commands, expose ports, create custom playgrounds |
| `author:read` | read author profile (Pro) |
| `author:write` | create/update author profile and content drafts (Pro) |

Rules: every protected tool needs exactly one scope; a write scope implies its read sibling; all requested scopes start checked on the consent screen and can
be unchecked; there is no separate "read-only token" type, read-only means granting only `*:read` scopes.

#### 4. Tool catalog (45 tools)

Terminology: a **playground** is a reusable environment definition (official, community or custom). A **play** is one running (or stopped-but-kept) instance of a playground.

The docs list each tool's name, scope and a one-line description. The server publishes each tool's input schema in `tools/list` (`ixlabs-client tools <name>`);
[LABS-MCP-TOOLS.md](LABS-MCP-TOOLS.md) has all of them. The docs' example call is `start_play` with `{"playground": "<name>"}` (example: `docker`).

#### Discovery (anonymous, no scope)

- `search_content`: search tutorials/challenges/courses/skill paths by text and facets (collection, author, categories, tags, difficulty, completion status).
- `list_tags`, `list_authors`
- `get_content`: metadata (+ optional markdown) of a content item.
- `search_playgrounds`: find official, community or your custom playgrounds.
- `get_playground`: a playground's machines and networks, optionally its full manifest. Manifests are paged inline with `offset` / `nextOffset`.
- `search_docs`, `get_doc`: iximiuz Labs documentation.

#### Playground: read (`playground:read`)

- `list_plays`: running and stopped plays, or recent runs.
- `get_play`: live status of a play: machines, conditions, expiry.
- `get_play_tasks`: task progress in a running challenge.
- `list_kernel_sources`, `list_rootfs_sources`: kernels and base OS images for custom machines.
- `scan_ports`: listening ports in a VM, without exposing them.
- `get_playground_access`: who can list/read/start your custom playground.

#### Playground: write (`playground:write`)

- `start_play`: start a fresh playground (VMs with internet access).
- `run_shell_command`: run a command in your VM. Has a per-call timeout; run long jobs detached (`nohup ... &`) and poll.
  From `tools/list`: `playId`, `machine` and `cmd` are required; `user` and `timeoutSeconds` (default 60, at most 240) are optional.
- `write_file`: write a file into a VM.
- `expose_port`: publish a VM port as an HTTPS URL. 
  From `tools/list`: private by default (it opens only for the play's owner, signed in to Labs); `access: public` with `confirmPublic: true` makes it public.
- `expose_shell`: share a browser terminal by URL; private or public like `expose_port`.
- `persist_play`: keep a play's state instead of destroying it at expiry.
- `stop_play`: stop, preserving state. `restart_play`: restart a stopped play.
- `destroy_play`: permanently delete a play and its state (**irreversible**).
  From `tools/list`: destroys only with `confirm: true`; without it the server answers `Destroying is irreversible; pass confirm: true.`
- `set_play_title`, `set_play_lifetime` (extend expiry).
- `create_playground`: create a custom playground from a base and a manifest.
  From `tools/list`: the manifest's parts are separate arguments (`base`, `name`, `title`, `machines`, `networks`, `tabs`, `initTasks`, `startupFiles`, 
  `markdown`, `access`, ...), not one YAML document.
- `update_playground`: replace a custom playground's manifest. 
  From `tools/list`: the playground is named by `playground`, its parts are separate arguments as for `create_playground`,
  and any part left out reverts to its default.
- `remove_playground`: delete a custom playground. 
  From `tools/list`: deletes only with `confirm: true`.
- `save_play_as_playground`: snapshot a stopped play into a reusable playground.
- `set_playground_access`: public, private, or shared with named people.

#### Learning

- `assist_with_content` (`learning:read`), `start_content`, `complete_content` (`learning:write`; challenges can't be marked complete by the assistant).

#### Account

- `get_my_profile`, `get_my_progress`, `get_daily_practice` (`account:read`), `manage_daily_practice`, `manage_notifications` (`account:write`).

#### Author (Pro)

- `get_author_profile`, `get_content_access` (`author:read`), `create_author_profile`, `update_author_profile`, `create_content`, `set_content_access` (`author:write`).

#### 5. How it works (wire level)

The docs show this request, in the 2026-07-28 form (section 7.2). Section 7.1 shows what ixlabs-client sends.

```http
POST /mcp HTTP/1.1
Host: labs.iximiuz.com
Authorization: Bearer <token>
Content-Type: application/json
MCP-Protocol-Version: 2026-07-28
Mcp-Method: tools/call
Mcp-Name: start_play

{"jsonrpc":"2.0","id":1,"method":"tools/call", "params":{"name":"start_play","arguments":{"playground":"docker"}}}
```

- MCP tools are thin adapters over the same handlers as the REST API and web UI: `start_play` runs the same handler as `POST /api/plays`;
  `get_playground` relates to `GET /api/playgrounds/<name>`. Plan limits, play expiry and access control apply equally to MCP calls.
- Search was split into three tools (`search_content`, `search_playgrounds`, `search_docs`) because one `search` tool confused models.
- Tool descriptions tell the model to show the returned URLs.
- Authors always get fresh (uncached) reads after `update_playground`.
- The endpoint is plain HTTP, so it can be scripted with curl and an access token, no LLM needed.

#### 6. Connecting clients (server name `ixlabs` is just a suggestion)

- Claude Code: `claude mcp add --transport http ixlabs https://labs.iximiuz.com/mcp` then `/mcp` → Authenticate. With a token: add `--header "Authorization: Bearer <token>"`.
- Codex: `codex mcp add ixlabs --url https://labs.iximiuz.com/mcp`; with a token: `export IXLABS_TOKEN=<token>` and 
  add `--bearer-token-env-var IXLABS_TOKEN` (Codex stores the variable name, not the token).
- OpenCode: `opencode mcp add ixlabs --url ...`; connect it with a token rather than OAuth, via `"headers": {"Authorization": "Bearer <token>"}` in `opencode.json`.
- Cursor (`~/.cursor/mcp.json`): `{"mcpServers":{"ixlabs":{"url":"https://labs.iximiuz.com/mcp"}}}` (+ `"headers"` for a token).
- VS Code Copilot (`settings.json`): `{"mcp":{"servers":{"ixlabs":{"type":"http","url":"..."}}}}`.
- Gemini CLI (`~/.gemini/settings.json`): `{"mcpServers":{"ixlabs":{"httpUrl":"..."}}}`.
- Antigravity: `serverUrl`; Devin: `"transport":"HTTP","url"`; Warp: `serverUrl`; Zed: `{"context_servers":{"ixlabs":{"url":"..."}}}`.
- Claude/ChatGPT apps: add a custom connector with the URL.
- Optional agent skills: `labctl skills install playgrounds --user --agent <agent>`.
- Tested clients: ChatGPT, Claude, Claude Code, Codex, OpenCode. Long
  playground tasks (5 to 30 min) suit agent/cowork modes, not plain chat.

#### 7. The MCP transport

#### 7.1 Streamable HTTP with a handshake (2025-11-25), what ixlabs-client implements

Sources: the transport page https://modelcontextprotocol.io/specification/2025-11-25/basic/transports and the lifecycle page https://modelcontextprotocol.io/specification/2025-11-25/basic/lifecycle.

2025-06-18 differs only in details ixlabs-client doesn't use; 2025-03-26 had no protocol version header.

- Every JSON-RPC message from the client is its own HTTP POST to the endpoint, with `Accept: application/json, text/event-stream` and `Content-Type: application/json`.
- Handshake: `initialize` with `protocolVersion` (the newest the client speaks), `capabilities` (`{}` is fine) and `clientInfo` (`{name, version}`).
  The server answers with that version if it supports it, and otherwise with another one it supports; a client that doesn't speak the answer should disconnect. 
  The client then sends the notification `notifications/initialized`.
- A notification or response the server accepts gets 202 Accepted with no body. One it can't accept gets an HTTP error status, optionally with a JSON-RPC error that has no `id`.
- After the handshake every request carries `MCP-Protocol-Version: <negotiated version>`. A server must answer an invalid or unsupported version with 400 Bad Request. 
  A server that gets no version header and has no other way to tell should assume 2025-03-26.
- Sessions: the server may return `MCP-Session-Id` on the response to `initialize`; the client must then send it on every later request. 
  The server may end a session at any time and then answers 404 for that ID; the client must start a new session with a new `initialize` that carries no ID.
  A client that is done should send HTTP DELETE with the ID; the server may answer 405 if it doesn't let clients end sessions.
- A request is answered with either `Content-Type: application/json` (one JSON-RPC message) or `text/event-stream` (SSE); clients must support both.
  An SSE stream may begin with an event that has an ID and empty data, may carry requests and notifications related to the request before the response, and should end after the response.
- Not used by ixlabs-client: the GET stream for server-initiated messages, stream resumption with `Last-Event-ID`, and the fallback to the 2024-11-05 HTTP+SSE transport.

#### 7.2 Stateless Streamable HTTP (2026-07-28), what the Labs docs describe

Spec: https://modelcontextprotocol.io/specification/2026-07-28 (transport page: .../basic/transports/streamable-http, tools: .../server/tools, versioning: .../basic/versioning).

ixlabs-client doesn't implement this revision.

- Every message is its own HTTP POST to the endpoint; there is no handshake and no session.
- Required headers: `Accept: application/json, text/event-stream`, `Content-Type: application/json`, `MCP-Protocol-Version: 2026-07-28`,
  `Mcp-Method: <method>`; `Mcp-Name: <tool name>` for `tools/call` (also `resources/read`, `prompts/get`). Non-ASCII/unsafe values use the sentinel `=?base64?<b64>?=`.
- Every request's `params._meta` MUST carry `io.modelcontextprotocol/protocolVersion` (must equal the header) and `io.modelcontextprotocol/clientCapabilities` (`{}` is fine); 
  SHOULD carry `io.modelcontextprotocol/clientInfo` (`{name, version}`). Missing required fields → 400 + JSON-RPC -32602.
- Response is either `application/json` (one JSON-RPC response) or `text/event-stream` (SSE: optional `notifications/progress` / `notifications/message`, then the final response).
  Clients must support both.
- Results carry `resultType`: `complete` (or absent = complete), `input_required` (multi round-trip: elicitation etc.).
- `tools/list`: `{tools[], nextCursor, ttlMs, cacheScope}`; paginate with `params.cursor`. The tool set MAY vary with the caller's granted scopes.
- `tools/call` result: `content[]` (text, image, audio, resource_link, resource), optional `structuredContent`, `isError: true` for tool execution errors (API failures, validation, business logic).
- Protocol errors: JSON-RPC `error {code, message, data}`. MCP codes: -32020 HeaderMismatch, -32021 MissingRequiredClientCapability, -32022 UnsupportedProtocolVersion (`data.supported`, `data.requested`),
  -32601 method not found (HTTP 404), -32602 invalid params / unknown tool.
- `x-mcp-header` in a tool's inputSchema asks clients to mirror that argument into an `Mcp-Param-<Name>` header; on a -32020 the client should refetch `tools/list` and retry. 
  The Labs docs show no such parameters.
- `server/discover` exists for learning supported versions up front (optional).

#### 8. Custom playgrounds (manifest), for custom environments

- Building blocks: machines (1 to 5 microVMs with their own kernels), drives, networks (isolated L2 bridges), init tasks, UI tabs.
- Every custom playground derives from a **base** (`ubuntu-24-04`, `docker`, `k3s`, `flexbox`, ...). Only `flexbox` allows an arbitrary machine set (any hostnames, any rootfs per machine);
  other bases let you drop/modify machines but not add or rename them.
- Popular official playgrounds: `docker` (Docker Engine), `k8s-omni` (multi-node kubeadm), `ubuntu-26-04`, `flexbox`; `k3s` and `k0s` are used in the MCP examples.
- Ways to create: YAML manifest + labctl (`labctl playground create <name> --base <base> -f manifest.yaml`, `labctl playground manifest <name>`, `update`, `start`, `remove`),
  the constructor UI at `/new/playground`, saving a stopped play, or the MCP `create_playground` / `update_playground` / `save_play_as_playground` tools (same manifest format).
- Manifest top level: `kind: playground`, `name`, `base` (on create), `title` (5 to 120 chars), `description` (≤ 500), `categories`, `markdown` (≤ 100k),
  `playground: {networks, machines, startupFiles, tabs, initTasks, initConditions, registryAuth, accessControl}`.
- Machine: `name`, `users[]` (`name`, `default`, `welcome`), `drives[]` (`source` image or `oci://` ref, `mount` (exactly one `/`), `size` 1 to 100 GiB, 240 GiB total, `filesystem`, `readOnly`;
  up to 24 drives), `network.interfaces[]` (`network`, `address`), `resources` (`cpuCount`, `ramSize` like `2GiB`), `kernel` (`source` default `6.1`, `lsm`, `selinux`,`lockdown`),
  `backend` (`firecracker` default, `cloud-hypervisor` paid), `nestedVirt`, `noSSH`.
- Resource caps: Free 2 vCPU / 4 GiB per VM, 5 vCPU / 8 GiB per playground; Paid 4 vCPU / 10 GiB per VM, 10 vCPU / 16 GiB per playground. 
  Over-budget requests are scaled down, not rejected.
- Networks: `name`, `subnet` (CIDR), `gateway`, `private` (true = no internet). Default network `local` 172.16.0.0/24. Machines resolve each other by name.
- Tabs (1 to 10): `kind` terminal|ide|http-port|web-page|kexp, `machine`, `name`, `number` (port), `tls`, `url`, `pane`, `target`.
- Init tasks: map of named tasks with `init: true`, `machine`, `user` (root), `run` (bash), `needs`, `timeout_seconds` (60), `conditions`.
- Access control: `canList`, `canRead`, `canStart` with principals `owner`, `anyone`, `authenticated`, `user:<...>`.
- Each playground has a built-in registry `registry.iximiuz.com` reachable only from its VMs.

Condensed example (from the manifest reference):

```yaml
kind: playground
name: my-playground
base: flexbox
title: My Playground
playground:
  networks:
    - name: local
      subnet: 172.16.0.0/24
  machines:
    - name: dev-01
      users:
        - name: laborant
          default: true
      drives:
        - source: ubuntu-24-04
          mount: /
          size: 10GiB
      network:
        interfaces:
          - network: local
      resources:
        cpuCount: 2
        ramSize: 2GiB
  initTasks:
    install_tools:
      init: true
      machine: dev-01
      run: apt-get update && apt-get install -y jq
  accessControl:
    canList: [owner]
    canRead: [owner]
    canStart: [owner]
```

#### 9. Practical patterns from "Labs MCP in Practice"

- Cross-distro testing: `search_playgrounds` → `start_play` per distro → `write_file` + `run_shell_command`, fix locally, repeat.
- Demo app on K3s: `start_play` (`k3s`) → `write_file`/`run_shell_command` → `expose_port`. Save it: `stop_play` → `save_play_as_playground` → `update_playground` (tabs, markdown).
- One play per feature branch, each with its own `expose_port` URL.
- Multi-network lab: `search_playgrounds` → `get_playground` (read a base manifest) → `create_playground` with a multi-network manifest.
- A running play expires; a custom playground doesn't. Use `persist_play` or `set_play_lifetime` to keep a play.
- You can SSH into any play (labctl) to watch or take over an agent's work.
