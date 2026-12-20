#### Labs MCP tools reference

Every tool the iximiuz Labs MCP server offers, with each one's arguments and result fields. The tables are built from the server's own `tools/list`
response for its 45 tools, captured on 2026-12-14, and the descriptions in them are the server's text, unedited.

Look a tool up here when a call fails over a missing or mistyped argument. 

The server can change after 2026-12-14; `ixlabs-client tools <tool> -json` shows what it says today. 

A *playground* is a reusable environment definition, and a *play* is one running, or stopped but kept, instance of a playground.

[LABS-MCP-NOTES.md](LABS-MCP-NOTES.md) covers the rest: authentication, scopes, and how ixlabs-client talks to the server.

#### Contents

- [Reading the tables](#reading-the-tables)
- [Calling a tool with ixlabs-client](#calling-a-tool-with-ixlabs-client)
- [Arguments that are easy to miss](#arguments-that-are-easy-to-miss)
- [All tools at a glance](#all-tools-at-a-glance)
- The tools, by what they work on:
  - [Catalog and docs](#catalog-and-docs)
  - [Learning content](#learning-content)
  - [Kernel and rootfs images](#kernel-and-rootfs-images)
  - [Plays](#plays)
  - [Inside a play](#inside-a-play)
  - [Custom playgrounds](#custom-playgrounds)
  - [Account](#account)
  - [Authoring](#authoring)

#### Reading the tables

- **Required**: **yes** means the argument is in the schema's `required` list. Any other argument may be left out.
- **Type** is the JSON Schema type (the schemas are draft-07): `string[]` is an array of strings, `map of T` an object with any keys and values of type `T`,
  `any` any JSON value, and `X or Y` either type.
- **Paths**: `a.b` is field `b` of object `a`, `a[].b` is field `b` of each item of array `a`, and `a.<key>.b` is field `b` of each value in map `a`.
  Nested rows follow their parent.
- **Allowed values** come from the schema's `enum`, `minimum`, `maximum`, `minLength` and `maxLength`; for an array they apply to each item. 
  Bounds of ±9007199254740991, JavaScript's largest safe integer, mean no limit and are left out.
- **Result** lists the fields of the result's `structuredContent`, which MCP requires to match the tool's output schema. 
  A result field may be missing unless it says *Always present*. Without `-json`, ixlabs-client prints the result's text content,
  which MCP says should repeat the structured content as JSON; with `-json` it prints the whole result.
- **Scope** is the OAuth scope the tool needs, from the Labs docs' [Scopes and Tools](https://labs.iximiuz.com/docs/labs-mcp/scopes-and-tools)
  page; `tools/list` doesn't include it. *none* means the tool works without a token. A write scope includes its read scope.
- **Hints** are the tool's `annotations`: read-only (`readOnlyHint: true`), destructive (`destructiveHint: true`) or not destructive
  (`destructiveHint: false`, meaning additive changes only). 
  They are advice for clients, not rules the server enforces. A tool without hints declares nothing, and MCP's defaults then treat it as possibly destructive.
- Every tool declares `execution.taskSupport: "forbidden"`: none can be called as an MCP task (the experimental asynchronous calls of protocol 2025-11-25),
  so each call returns its result directly.
- Only `expose_port` forbids arguments that its schema doesn't list. The other schemas allow them, so a misspelled optional argument may be ignored rather
  than reported: compare the name with this file.

#### Calling a tool with ixlabs-client

| To | Run |
|---|---|
| List the tools the server offers now | `ixlabs-client tools` |
| See a tool's description and input schema | `ixlabs-client tools <tool>` |
| See its output schema too | `ixlabs-client tools <tool> -json` |
| Call any tool | `ixlabs-client call <tool> -arg key=value ...` |
| Pass all arguments as one JSON object | `ixlabs-client call <tool> -args '{"key": "value"}'` |
| See the whole result, `structuredContent` included | add `-json` |

`make tools TOOL=<tool>` and `make call TOOL=<tool> ARGS='{...}'` do the same through make.

`-arg key=value` sends the value as JSON when it is valid JSON, and as a string otherwise. 

So each type is written like this:

| Type | Example |
|---|---|
| string | `-arg 'cmd=docker ps'` |
| string that is valid JSON on its own, such as `2024` or `true` | `-arg 'title="2024"'`; without the quotes, `2024` is sent as a number |
| integer or number | `-arg port=8080` |
| boolean | `-arg confirm=true` |
| array | `-arg 'kind=["tutorial","challenge"]'` |
| object | `-arg 'socialProfiles={"github":"<login>"}'` |
| a file's contents, as a string | `-arg content=@nginx.conf` |

The convenience commands call these tools, and `-arg` and `-args` add arguments to any of them:

| Command | Tool | Arguments it sets |
|---|---|---|
| `ixlabs-client list` | `list_plays` | none; `-arg all=true` adds destroyed plays |
| `ixlabs-client create <playground>` | `start_play` | `playground` |
| `ixlabs-client get <play-id>` | `get_play` | `playId` |
| `ixlabs-client delete <play-id> [true]` | `destroy_play` | `playId`, and `confirm` when given |
| `ixlabs-client playgrounds [query]` | `search_playgrounds` | `query`, when given |

#### When a call fails

| The error contains | Meaning |
|---|---|
| `<tool>: tool reported an error` | The tool ran and refused; the lines above the error are its reason. The MCP spec has invalid arguments reported this way. `destroy_play` without `confirm: true`, for example, prints `Destroying is irreversible; pass confirm: true.` |
| `mcp error <code>: <message>` | A protocol error: the server rejected the request itself (an unknown tool, a malformed request, a server failure), and no tool ran. |
| `the server offers no tool "<name>" to this caller` | `ixlabs-client tools <tool>`, `get`, `delete` or `playgrounds` didn't find the tool in `tools/list`. Check the spelling against this file. |
| `HTTP 401 Unauthorized` or `HTTP 403 Forbidden`, then a `hint:` line | The token is missing, expired or revoked (401), or lacks the tool's scope (403). |

#### Arguments that are easy to miss

| Tool | Argument | Why it matters |
|---|---|---|
| `destroy_play` | `confirm: true` | Without it nothing is destroyed, and the server answers `Destroying is irreversible; pass confirm: true.` `ixlabs-client delete <play-id> true` sets it. |
| `remove_playground` | `confirm: true` | Without it nothing is deleted. The call also fails while the playground has an active or stopped persistent play. |
| `expose_port`, `expose_shell` | `access: "public"` with `confirmPublic: true` | URLs are private to the play's owner unless both are set. |
| `run_shell_command` | `machine`, `cmd` | Both are required, besides `playId`; the command goes in `cmd`. `timeoutSeconds` is 60 by default and at most 240. |
| `write_file` | `machine`, `path`, `content` | All are required, besides `playId`. `content` holds at most 46080 bytes. |
| `create_playground` | `base` | Must be an official playground (`search_playgrounds` with `filters: ["official"]`). The manifest's parts are separate arguments, not one document. |
| `update_playground` | the whole manifest | It replaces the manifest: a part you leave out reverts to its default, not to its current value. |
| `start_content` | `safetyDisclaimerConsent: true` | When a call fails asking for a safety disclaimer, confirm that the third-party content is trusted and retry with it set. `start_play` takes it too. |
| `get_content`, `get_doc` | `markdown: true` | Without it, the result has no page text. |
| `get_playground` | `manifest: true` | Without it, the result has no manifest. |
| `get_content`, `get_doc`, `get_playground` | `offset` | Text comes 40000 characters at a time. While the result has `nextOffset`, call again with `offset` set to it. |
| `list_plays` | `all: true` | Without it, destroyed plays are left out. |
| `set_playground_access`, `set_content_access` | `accessControl` | Only the actions you pass change. |
| `manage_daily_practice` | `challenge`, `category` | `challenge` is needed for `action: "hide"` and `category` for `action: "replace"`, as their descriptions say. |

#### All tools at a glance

| Tool | Title | Required arguments | Optional arguments | Scope | Hints |
|---|---|---|---|---|---|
| [`search_content`](#search_content) | Search content | — | `query`, `kind`, `filters`, `authors`, `categories`, `tags`, `difficulties`, `statuses`, `limit` | none | read-only |
| [`search_playgrounds`](#search_playgrounds) | Search playgrounds | — | `query`, `filters`, `authors`, `categories`, `limit` | none | read-only |
| [`list_tags`](#list_tags) | List tags | — | `kind`, `filters`, `categories`, `limit` | none | read-only |
| [`list_authors`](#list_authors) | List authors | — | `limit` | none | read-only |
| [`get_content`](#get_content) | Get content | `kind`, `name` | `lesson`, `markdown`, `offset` | none | read-only |
| [`get_playground`](#get_playground) | Get playground | `playground` | `manifest`, `offset` | none | read-only |
| [`get_doc`](#get_doc) | Get doc | `path` | `markdown`, `offset` | none | read-only |
| [`search_docs`](#search_docs) | Search docs | `query` | `limit` | none | read-only |
| [`start_content`](#start_content) | Start content | `kind`, `name` | `lesson`, `safetyDisclaimerConsent` | `learning:write` | — |
| [`complete_content`](#complete_content) | Complete content | `kind`, `name` | `lesson` | `learning:write` | — |
| [`assist_with_content`](#assist_with_content) | Assist with content | `kind`, `name` | `lesson`, `question` | `learning:read` | read-only |
| [`list_kernel_sources`](#list_kernel_sources) | List kernel sources | — | — | `playground:read` | read-only |
| [`list_rootfs_sources`](#list_rootfs_sources) | List rootfs sources | — | — | `playground:read` | read-only |
| [`list_plays`](#list_plays) | List plays | — | `all` | `playground:read` | read-only |
| [`get_play`](#get_play) | Get play | `playId` | — | `playground:read` | read-only |
| [`get_play_tasks`](#get_play_tasks) | Get play tasks | `playId` | — | `playground:read` | read-only |
| [`start_play`](#start_play) | Start play | `playground` | `initTasks`, `machines`, `startupFiles`, `networks`, `safetyDisclaimerConsent` | `playground:write` | — |
| [`persist_play`](#persist_play) | Persist play | `playId` | — | `playground:write` | not destructive |
| [`stop_play`](#stop_play) | Stop play | `playId` | — | `playground:write` | destructive |
| [`restart_play`](#restart_play) | Restart play | `playId` | — | `playground:write` | — |
| [`destroy_play`](#destroy_play) | Destroy play | `playId` | `confirm` | `playground:write` | destructive |
| [`set_play_title`](#set_play_title) | Set play title | `playId`, `title` | — | `playground:write` | — |
| [`set_play_lifetime`](#set_play_lifetime) | Set play lifetime | `playId`, `minutes` | — | `playground:write` | — |
| [`scan_ports`](#scan_ports) | Scan ports | `playId`, `machine` | — | `playground:read` | read-only |
| [`expose_port`](#expose_port) | Expose port | `playId`, `machine`, `port` | `tls`, `hostRewrite`, `pathRewrite`, `access`, `confirmPublic` | `playground:write` | destructive |
| [`expose_shell`](#expose_shell) | Expose shell | `playId`, `machine` | `access`, `confirmPublic`, `name` | `playground:write` | destructive |
| [`run_shell_command`](#run_shell_command) | Run shell command | `playId`, `machine`, `cmd` | `user`, `timeoutSeconds` | `playground:write` | destructive |
| [`write_file`](#write_file) | Write file | `playId`, `machine`, `path`, `content` | `user`, `mode` | `playground:write` | destructive |
| [`create_playground`](#create_playground) | Create playground | `base` | `name`, `title`, `description`, `machines`, `startupFiles`, `networks`, `tabs`, `initTasks`, `initConditions`, `markdown`, `access`, `categories` | `playground:write` | not destructive |
| [`update_playground`](#update_playground) | Update playground | `playground` | `title`, `description`, `machines`, `startupFiles`, `networks`, `tabs`, `initTasks`, `initConditions`, `markdown`, `access`, `categories` | `playground:write` | destructive |
| [`remove_playground`](#remove_playground) | Remove playground | `playground` | `confirm` | `playground:write` | destructive |
| [`get_playground_access`](#get_playground_access) | Get playground access control | `playground` | — | `playground:read` | read-only |
| [`set_playground_access`](#set_playground_access) | Set playground access control | `playground`, `accessControl` | — | `playground:write` | not destructive |
| [`save_play_as_playground`](#save_play_as_playground) | Save play as playground | `playId` | `name`, `title` | `playground:write` | not destructive |
| [`get_my_profile`](#get_my_profile) | Get my profile | — | — | `account:read` | read-only |
| [`get_my_progress`](#get_my_progress) | Get my progress | — | `tz`, `year` | `account:read` | read-only |
| [`get_daily_practice`](#get_daily_practice) | Get daily practice | — | `tz` | `account:read` | read-only |
| [`manage_daily_practice`](#manage_daily_practice) | Manage daily practice | `action` | `challenge`, `category` | `account:write` | — |
| [`manage_notifications`](#manage_notifications) | Manage email notifications | `action` | `newsletter`, `digest` | `account:write` | — |
| [`get_author_profile`](#get_author_profile) | Get author profile | — | — | `author:read` | read-only |
| [`create_author_profile`](#create_author_profile) | Create author profile | `displayName` | `name`, `bio`, `avatarUrl`, `socialProfiles` | `author:write` | not destructive |
| [`update_author_profile`](#update_author_profile) | Update author profile | — | `displayName`, `bio`, `avatarUrl`, `socialProfiles` | `author:write` | not destructive |
| [`create_content`](#create_content) | Create content | `kind`, `name` | `title`, `description`, `categories`, `tags`, `difficulty`, `difficulties`, `playground`, `variant` | `author:write` | not destructive |
| [`get_content_access`](#get_content_access) | Get content access control | `kind`, `name` | — | `author:read` | read-only |
| [`set_content_access`](#set_content_access) | Set content access control | `kind`, `name`, `accessControl` | — | `author:write` | not destructive |

#### Catalog and docs

Search and read the public catalog and the Labs docs. These tools work without a token; a few of their filters need a signed-in user.

#### `search_content`

**Search content** · scope: none · read-only

> Search iximiuz Labs content (blog posts, tutorials, challenges, courses, skill
> paths, shell gyms, roadmaps, vendors) by free text and/or facets: kind,
> collection, author, categories, tags, difficulty, and - for a signed-in user -
> completion status. The query is optional: browsing by facets alone (e.g. only
> by tags - get the vocabulary with list_tags) can be used for catalog
> exploration. Course lessons are hits too: a lesson hit carries its course
> under `name` and the lesson path under `lesson` - read it with get_content({
> kind: "course", name, lesson }). Playgrounds have their own
> search_playgrounds; the platform docs, search_docs. Works without
> authentication. When the search serves a direct user request (find me
> materials, docs, challenges to practice, etc.), always include each
> recommended hit's url as a link in your answer, so the user can open it on the
> site.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `query` | string | no | | Free-text search query. Omit to browse by the facets alone. |
| `kind` | string[] | no | `blog-post`, `tutorial`, `challenge`, `course`, `skill-path`, `shell-gym`, `roadmap`, `vendor`, `lesson` | Restrict to these content kinds. Defaults to all. |
| `filters` | string[] | no | `official`, `independent`, `community`, `vendor`, `all` | Only content from any of these collections: "official" - the platform's own; "independent" - by certified independent authors; "community" - community-contributed; "vendor" - vendor-published; "all" - no narrowing (the default). |
| `authors` | string[] | no | | Only content by any of these authors, by author name (the URL slug) - list_authors gives the vocabulary. |
| `categories` | string[] | no | `containers`, `kubernetes`, `linux`, `networking`, `gen-ai`, `programming`, `observability`, `security`, `cloud`, `ci-cd`, `iac`, `databases` | Only content in any of these categories. |
| `tags` | string[] | no | | Only content carrying ALL of these tags - list_tags gives the full vocabulary with usage counts. |
| `difficulties` | string[] | no | `easy`, `medium`, `hard` | Only challenges and skill paths of any of these difficulties (other kinds have none and are dropped). |
| `statuses` | string[] | no | `todo`, `in-progress`, `completed` | Only content in any of these completion states for the signed-in user: "todo" - never started; "in-progress" - started, attempted, or enrolled; "completed" - completed or solved. Needs a signed-in user; only kinds with per-user progress (tutorial, challenge, course, skill-path, roadmap) can match. |
| `limit` | integer | no | 1 to 100 | Max hits to return; defaults to 25, up to 100. |

**Result:**

| Field | Type | Description |
|---|---|---|
| `items` | object[] | |
| `items[].kind` | string | |
| `items[].name` | string | |
| `items[].title` | string | |
| `items[].description` | string | |
| `items[].difficulty` | string | |
| `items[].categories` | string[] | |
| `items[].url` | string | Canonical human page URL on the site. |
| `items[].lesson` | string | Lesson hits only: the lesson path - read it with get_content({ kind: "course", name, lesson }). |

#### `search_playgrounds`

**Search playgrounds** · scope: none · read-only

> Search playgrounds - ready-to-start VM environments - by free text, collection
> filters, author, and/or categories; omit the query to list. Reach for it
> whenever the user needs an environment: to practice a tech stack (query
> "kubernetes"), to find their own custom playgrounds (filters ["my-custom"]) or
> ones they used before (["recent"]) - both need a signed-in user -, to look
> around (["popular", "community"]), or to pick a base for create_playground
> (["official"], the default). Works without authentication otherwise. Read a
> hit's details and manifest with get_playground.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `query` | string | no | | Free-text search over title/name/description; omit to just list the filters' playgrounds. |
| `filters` | string[] | no | `official`, `independent`, `community`, `vendor`, `all`, `popular`, `my-custom`, `recent` | Which playgrounds to search (any of): "official" - system playgrounds, the default and the only valid create_playground bases; "independent" - by certified independent authors; "community" - community-contributed; "vendor" - vendor-published; "popular" - the most used official ones; "my-custom" - the signed-in user's own custom playgrounds; "recent" - the ones the signed-in user started lately; "all" - every published playground. "my-custom" and "recent" need a signed-in user. |
| `authors` | string[] | no | | Only custom playgrounds owned by any of these authors, by author name (the URL slug) - list_authors gives the vocabulary. Official playgrounds have no author. |
| `categories` | string[] | no | `containers`, `kubernetes`, `linux`, `networking`, `gen-ai`, `programming`, `observability`, `security`, `cloud`, `ci-cd`, `iac`, `databases` | Only playgrounds in any of these categories, e.g. ["kubernetes"]. |
| `limit` | integer | no | 1 to 100 | Max playgrounds to return; defaults to 25, up to 100. |

**Result:**

| Field | Type | Description |
|---|---|---|
| `playgrounds` | object[] | |
| `playgrounds[].name` | string | |
| `playgrounds[].title` | string | |
| `playgrounds[].description` | string | |
| `playgrounds[].official` | boolean | |
| `playgrounds[].base` | string | |
| `playgrounds[].categories` | string[] | |
| `playgrounds[].url` | string | Canonical human page URL on the site. |

#### `list_tags`

**List tags** · scope: none · read-only

> List the tags used across iximiuz Labs content (blog posts, tutorials,
> challenges, courses, skill paths, shell gyms, roadmaps, vendors) with how many
> pieces carry each, most used first - the vocabulary for search_content's tags
> facet. Narrow by kind, collection, and/or categories exactly like
> search_content. Works without authentication.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `kind` | string[] | no | `blog-post`, `tutorial`, `challenge`, `course`, `skill-path`, `shell-gym`, `roadmap`, `vendor` | Only tags of these content kinds. Defaults to all. |
| `filters` | string[] | no | `official`, `independent`, `community`, `vendor`, `all` | Only content from any of these collections: "official" - the platform's own; "independent" - by certified independent authors; "community" - community-contributed; "vendor" - vendor-published; "all" - no narrowing (the default). |
| `categories` | string[] | no | `containers`, `kubernetes`, `linux`, `networking`, `gen-ai`, `programming`, `observability`, `security`, `cloud`, `ci-cd`, `iac`, `databases` | Only content in any of these categories. |
| `limit` | integer | no | 1 to 200 | Max tags to return; defaults to 200 (also the cap). |

**Result:**

| Field | Type | Description |
|---|---|---|
| `tags` | object[] | |
| `tags[].tag` | string | Always present. |
| `tags[].mentions` | integer | How many pieces of (matching) content carry the tag. Always present. |

#### `list_authors`

**List authors** · scope: none · read-only

> List the iximiuz Labs content authors - everyone with at least one published
> tutorial, challenge, course, skill path, blog post, or playground - each with
> their per-kind published content counts and profile page URL. The vocabulary
> for the authors facet of search_content and search_playgrounds (pass an
> author's name). Works without authentication.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `limit` | integer | no | 1 to 100 | Max authors to return; defaults to 100 (also the cap). |

**Result:**

| Field | Type | Description |
|---|---|---|
| `authors` | object[] | |
| `authors[].name` | string | URL slug of the profile - the value search_content's/search_playgrounds' authors facet takes. |
| `authors[].displayName` | string | |
| `authors[].bio` | string | |
| `authors[].avatarUrl` | string | |
| `authors[].socialProfiles` | object | |
| `authors[].socialProfiles.twitter` | string | |
| `authors[].socialProfiles.linkedin` | string | |
| `authors[].socialProfiles.github` | string | |
| `authors[].socialProfiles.website` | string | |
| `authors[].official` | boolean | |
| `authors[].certified` | boolean | |
| `authors[].independent` | boolean | |
| `authors[].stats` | map of number | Published content count per kind. |
| `authors[].url` | string | Public author profile page URL. |

#### `get_content`

**Get content** · scope: none · read-only

> Fetch a single piece of content's metadata and, with markdown: true, its page
> markdown (access permitting; paged - when the result carries nextOffset, call
> again with that offset). For courses, pass `lesson` to fetch a specific lesson
> (e.g. "module/lesson" or just "lesson" for single-module courses); without it
> you get the course outline. For content backed by a playground (e.g. a
> tutorial), returns the playground name and any manifest overrides under
> `playground`. For roadmaps, returns the path under `roadmap`: modules, their
> blocks, and the content each block lists. When fetched on a direct user
> request (get me this tutorial/challenge/lesson, etc.), always include the
> content's url as a link in your answer, so the user can open it on the site.
> For playgrounds use get_playground.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `kind` | string | **yes** | `blog-post`, `tutorial`, `challenge`, `course`, `skill-path`, `shell-gym`, `roadmap`, `vendor` | |
| `name` | string | **yes** | | |
| `lesson` | string | no | | |
| `markdown` | boolean | no | | Set to true to include the page markdown (paged - see offset). The frontmatter is included for the content's authors only. |
| `offset` | integer | no | ≥ 0 | Character offset to start the paged text (markdown or manifest) from; pass a previous result's nextOffset to read the next page. |

**Result:**

| Field | Type | Description |
|---|---|---|
| `kind` | string | |
| `name` | string | |
| `title` | string | |
| `description` | string | |
| `difficulty` | string | |
| `categories` | string[] | |
| `url` | string | Canonical human page URL on the site. |
| `status` | string | The signed-in user's completion status: "todo" - never started; "in-progress" - started, attempted, or enrolled; "completed" - completed or solved. Absent for anonymous callers and for kinds without per-user progress (blog posts, vendors). One of: `todo`, `in-progress`, `completed`. |
| `paidMembershipRequired` | boolean | true when the full content requires a paid membership. |
| `note` | string | |
| `upgradeUrl` | string | |
| `markdown` | string | Markdown, at most 40000 chars per call starting at offset. |
| `total` | number | Total length of the text in chars. |
| `nextOffset` | number | Set only when more remains: call again with offset = nextOffset. |
| `playground` | object | The playground the content attaches: base name plus override essentials. |
| `playground.name` | string | |
| `playground.machines` | string[] | |
| `playground.networks` | string[] | |
| `playground.initTasks` | map of any | |
| `playground.tasks` | map of any | |
| `playground.hasInitConditions` | boolean | |
| `roadmap` | object | The roadmap's path: modules, their blocks, and the content to work through. Absent for roadmaps with a hand-drawn canvas. |
| `roadmap.intro` | string | |
| `roadmap.modules` | object[] | |
| `roadmap.modules[].name` | string | |
| `roadmap.modules[].title` | string | |
| `roadmap.modules[].description` | string | |
| `roadmap.modules[].blocks` | object[] | |
| `roadmap.modules[].blocks[].name` | string | |
| `roadmap.modules[].blocks[].title` | string | |
| `roadmap.modules[].blocks[].description` | string | |
| `roadmap.modules[].blocks[].view` | string | Coverage level the block belongs to: essential, extended, or complete. |
| `roadmap.modules[].blocks[].prerequisite` | boolean | true when the block is to be done before the module. |
| `roadmap.modules[].blocks[].content` | object[] | The block's content, in order - pass kind and name to get_content/start_content. |
| `roadmap.modules[].blocks[].content[].kind` | string | |
| `roadmap.modules[].blocks[].content[].name` | string | |
| `roadmap.modules[].blocks[].content[].title` | string | |
| `roadmap.modules[].blocks[].content[].lesson` | string | Course kind only: the lesson path, when the block points at one lesson. |
| `roadmap.modules[].blocks[].planned` | string[] | Titles of content that is coming soon. |
| `roadmap.credits` | object[] | The authors of the content the roadmap builds on. |
| `roadmap.credits[].name` | string | Author profile slug - the value search_content's authors facet takes. |
| `roadmap.credits[].displayName` | string | |
| `roadmap.credits[].role` | string | |
| `roadmap.credits[].note` | string | |
| `tasks` | map of any | Task map (spoiler-free), when the content has tasks. |
| `modules` | object[] | Course outline (course kind without a lesson). |
| `modules[].name` | string | |
| `modules[].title` | string | |
| `modules[].lessons` | object[] | |
| `modules[].lessons[].name` | string | |
| `modules[].lessons[].title` | string | |
| `modules[].lessons[].path` | string | |
| `lesson` | object | The requested course lesson. |
| `lesson.name` | string | |
| `lesson.title` | string | |
| `lesson.path` | string | |

#### `get_playground`

**Get playground** · scope: none · read-only

> Fetch a playground's key attributes (title, base, categories, machine and
> network names) and, with manifest: true, its complete rendered manifest as
> YAML. Works without authentication for public playgrounds. Use it to inspect
> an environment before starting it, to pick a base for create_playground, or to
> read a custom playground back before update_playground.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `playground` | string | **yes** | | |
| `manifest` | boolean | no | | Set to true to include the complete rendered manifest as YAML (paged - see offset): the same document update_playground accepts - machines with users/kernel/drives/resources, networks, tabs, init tasks/conditions, access control. The playground's page markdown, if any, is embedded in the manifest's `markdown` field. |
| `offset` | integer | no | ≥ 0 | Character offset to start the paged text (markdown or manifest) from; pass a previous result's nextOffset to read the next page. |

**Result:**

| Field | Type | Description |
|---|---|---|
| `name` | string | |
| `title` | string | |
| `description` | string | |
| `official` | boolean | |
| `base` | string | |
| `categories` | string[] | |
| `url` | string | Canonical human page URL on the site. |
| `machines` | string[] | |
| `networks` | string[] | |
| `paidMembershipRequired` | boolean | true when the full content requires a paid membership. |
| `note` | string | |
| `upgradeUrl` | string | |
| `manifest` | string | Manifest YAML, at most 40000 chars per call starting at offset. |
| `total` | number | Total length of the text in chars. |
| `nextOffset` | number | Set only when more remains: call again with offset = nextOffset. |

#### `get_doc`

**Get doc** · scope: none · read-only

> Fetch a single iximiuz Labs documentation page (the platform's own manual:
> playgrounds, plays, authoring, accounts, etc.) by its path under /docs - find
> pages with search_docs. Consult the docs before answering questions about how
> the platform itself works. Works without authentication. When fetched on a
> direct user request (get/show me this doc page), or when your answer builds on
> the page, always include its url as a link in your answer. Pass markdown: true
> to include the page markdown, paged - when the result carries nextOffset, call
> again with that offset to read the rest.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `path` | string | **yes** | | The doc page's path under /docs, e.g. "playgrounds/overview" for /docs/playgrounds/overview. |
| `markdown` | boolean | no | | Set to true to include the page markdown (paged - see offset). The frontmatter is included for the content's authors only. |
| `offset` | integer | no | ≥ 0 | Character offset to start the paged text (markdown or manifest) from; pass a previous result's nextOffset to read the next page. |

**Result:**

| Field | Type | Description |
|---|---|---|
| `title` | string | |
| `description` | string | |
| `url` | string | |
| `markdown` | string | Markdown, at most 40000 chars per call starting at offset. |
| `total` | number | Total length of the text in chars. |
| `nextOffset` | number | Set only when more remains: call again with offset = nextOffset. |

#### `search_docs`

**Search docs** · scope: none · read-only

> Search the iximiuz Labs documentation (rendered under /docs) by free text.
> Works without authentication. When the search serves a direct user request
> (find me the docs on X), always include each recommended hit's url as a link
> in your answer, so the user can open it on the site.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `query` | string | **yes** | length ≥ 1 | Free-text search query. |
| `limit` | integer | no | 1 to 100 | Max hits to return; defaults to 25, up to 100. |

**Result:**

| Field | Type | Description |
|---|---|---|
| `items` | object[] | |
| `items[].title` | string | |
| `items[].description` | string | |
| `items[].url` | string | |
| `note` | string | |

#### Learning content

Start and complete challenges, tutorials, courses and other learning content, and get coaching on them.

#### `start_content`

**Start content** · scope: `learning:write` · no hints

> Start a challenge, tutorial, shell gym, course lesson, skill path, or roadmap
> for the user. Challenges, tutorials, shell gyms, and play-backed course
> lessons provision a play (one or more VMs) and return the play id, its
> machines, and the human page URL where the user does the hands-on part in the
> browser IDE - use the play id with run_command/write_file to help from there.
> Skill paths and roadmaps are enrollment-only (no VM). Fails with an actionable
> message for premium-gated content. If it fails asking for a safety disclaimer,
> ask the user to confirm 3rd-party content is trusted, then retry with
> safetyDisclaimerConsent: true.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `kind` | string | **yes** | `challenge`, `tutorial`, `shell-gym`, `course`, `skill-path`, `roadmap` | |
| `name` | string | **yes** | | |
| `lesson` | string | no | | Course lesson path, e.g. "module/lesson". Course-only. |
| `safetyDisclaimerConsent` | boolean | no | | |

**Result:**

| Field | Type | Description |
|---|---|---|
| `kind` | string | |
| `name` | string | |
| `title` | string | |
| `description` | string | |
| `difficulty` | string | |
| `categories` | string[] | |
| `url` | string | Human page URL (browser IDE). |
| `id` | string | Play id - use it with run_shell_command/write_file/get_play/etc. |
| `playground` | string | |
| `content` | object | The challenge/tutorial/course lesson this play is attached to, if any. |
| `content.kind` | string | |
| `content.name` | string | |
| `content.lesson` | string | |
| `machines` | string[] | |
| `createdAt` | string | |
| `expiresIn` | number | Seconds until expiry; only set while running. |
| `running` | boolean | |
| `lesson` | string | |
| `note` | string | |

#### `complete_content`

**Complete content** · scope: `learning:write` · no hints

> Mark a tutorial, course lesson, skill path, roadmap, or shell gym complete -
> requires the underlying requirement (all tasks/challenges/lessons) to already
> be satisfied, else it fails with an actionable message. Challenges are never
> completed through this tool - they complete automatically server-side when
> their grading tasks pass; call it anyway and it'll point you at get_play_tasks
> / get_my_progress instead of erroring. Shell gyms can be completed once the
> user has trained in them at least once - completion stops their
> spaced-repetition schedule (reversible; reopen it later).

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `kind` | string | **yes** | `tutorial`, `course`, `skill-path`, `roadmap`, `challenge`, `shell-gym` | |
| `name` | string | **yes** | | |
| `lesson` | string | no | | Course lesson path, e.g. "module/lesson". Course-only. |

**Result:**

| Field | Type | Description |
|---|---|---|
| `completed` | boolean | |
| `kind` | string | |
| `name` | string | |
| `title` | string | |
| `description` | string | |
| `difficulty` | string | |
| `categories` | string[] | |
| `url` | string | Canonical human page URL on the site. |
| `lesson` | string | |
| `note` | string | |

#### `assist_with_content`

**Assist with content** · scope: `learning:read` · read-only

> Coaching aid for a challenge, tutorial, or course lesson the user is (or
> should be) working on: checks whether it's currently running for them,
> surfaces task status, and returns the problem statement plus guidance on how
> to help without revealing the solution. Doesn't run commands itself - use
> run_command / get_play_tasks for that.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `kind` | string | **yes** | `challenge`, `tutorial`, `course` | |
| `name` | string | **yes** | | |
| `lesson` | string | no | | Course lesson path, e.g. "module/lesson". Course-only. |
| `question` | string | no | | The user's specific question, if any. |

**Result:**

| Field | Type | Description |
|---|---|---|
| `kind` | string | |
| `name` | string | |
| `title` | string | |
| `description` | string | |
| `difficulty` | string | |
| `categories` | string[] | |
| `url` | string | Canonical human page URL on the site. |
| `paidMembershipRequired` | boolean | true when the full content requires a paid membership. |
| `note` | string | |
| `upgradeUrl` | string | |
| `lesson` | string | |
| `running` | boolean | Whether the content is currently running for the user. |
| `suggestion` | string | |
| `playId` | string | |
| `tasks` | object[] | Each item may have other fields too. |
| `tasks[].name` | string | |
| `tasks[].init` | boolean | |
| `tasks[].helper` | boolean | |
| `tasks[].status` | string | "none" \| "created" \| "blocked" \| "running" \| "completed". |
| `firstPendingTask` | object or null | May have other fields too. |
| `firstPendingTask.name` | string | |
| `firstPendingTask.init` | boolean | |
| `firstPendingTask.helper` | boolean | |
| `firstPendingTask.status` | string | "none" \| "created" \| "blocked" \| "running" \| "completed". |
| `guidance` | string | |
| `body` | string | The problem statement (truncated). |

#### Kernel and rootfs images

The kernels and root filesystems a custom machine can use, for its `kernel` and `drives` fields.

#### `list_kernel_sources`

**List kernel sources** · scope: `playground:read` · read-only

> List available playground kernel images (for the "kernel" field of a machine
> override).

**Arguments:** none.

**Result:**

| Field | Type | Description |
|---|---|---|
| `kernels` | object[] | |
| `kernels[].name` | string | |
| `kernels[].image` | string | |
| `kernels[].experimental` | boolean | |
| `kernels[].default` | boolean | |

### `list_rootfs_sources`

**List rootfs sources** · scope: `playground:read` · read-only

> List available playground root filesystem images (for the "drives" field of a
> machine override).

**Arguments:** none.

**Result:**

| Field | Type | Description |
|---|---|---|
| `rootfs` | object[] | |
| `rootfs[].name` | string | |
| `rootfs[].image` | string | |
| `rootfs[].minKernelVersion` | string | |
| `rootfs[].experimental` | boolean | |

#### Plays

A play is a running, or stopped but kept, instance of a playground.

#### `list_plays`

**List plays** · scope: `playground:read` · read-only

> List the user's plays: by default the current ones (running or
> stopped-but-kept), or with all: true, recent runs including destroyed ones.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `all` | boolean | no | | |

**Result:**

| Field | Type | Description |
|---|---|---|
| `plays` | object[] | |
| `plays[].id` | string | Play id - use it with run_shell_command/write_file/get_play/etc. |
| `plays[].playground` | string | |
| `plays[].content` | object | The challenge/tutorial/course lesson this play is attached to, if any. |
| `plays[].content.kind` | string | |
| `plays[].content.name` | string | |
| `plays[].content.lesson` | string | |
| `plays[].machines` | string[] | |
| `plays[].createdAt` | string | |
| `plays[].expiresIn` | number | Seconds until expiry; only set while running. |
| `plays[].running` | boolean | |
| `plays[].url` | string | Human page URL (browser IDE). |

#### `get_play`

**Get play** · scope: `playground:read` · read-only

> Fetch a play's live status: machines, conditions, attached content, and
> expiry.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `playId` | string | **yes** | | |

**Result:**

| Field | Type | Description |
|---|---|---|
| `id` | string | Play id - use it with run_shell_command/write_file/get_play/etc. |
| `playground` | string | |
| `content` | object | The challenge/tutorial/course lesson this play is attached to, if any. |
| `content.kind` | string | |
| `content.name` | string | |
| `content.lesson` | string | |
| `machines` | object[] | |
| `machines[].name` | string | |
| `machines[].state` | string | |
| `machines[].conditions` | any | |
| `createdAt` | string | |
| `expiresIn` | number | Seconds until expiry; only set while running. |
| `running` | boolean | |
| `url` | string | Human page URL (browser IDE). |

#### `get_play_tasks`

**Get play tasks** · scope: `playground:read` · read-only

> List a play's tasks with their current status - spoiler-free (no run/check
> scripts, just status and any hint output already surfaced). Use this to see
> what the user still needs to do before you coach or diagnose.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `playId` | string | **yes** | | |

**Result:**

| Field | Type | Description |
|---|---|---|
| `tasks` | object[] | Each item may have other fields too. |
| `tasks[].name` | string | |
| `tasks[].init` | boolean | |
| `tasks[].helper` | boolean | |
| `tasks[].status` | string | "none" \| "created" \| "blocked" \| "running" \| "completed". |

#### `start_play`

**Start play** · scope: `playground:write` · no hints

> Start a fresh playground VM (not tied to a specific challenge/tutorial): a
> sandbox with internet access you provision via run_command/write_file. Returns
> the play id, machines, and page URL.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `playground` | string | **yes** | | Base playground name, e.g. "docker", "k3s", "ubuntu". |
| `initTasks` | map of any | no | | Boot-time init tasks (name -> task definition) to run as root before the play is ready - useful for seeding practice scenarios. |
| `machines` | any[] | no | | Machine overrides, when the base playground allows customization. |
| `startupFiles` | any[] | no | | Files written into the machines' rootfs before boot: { path, content \| source, mode, owner, append, machines }. |
| `networks` | any[] | no | | Network overrides, when the base playground allows customization. |
| `safetyDisclaimerConsent` | boolean | no | | |

**Result:**

| Field | Type | Description |
|---|---|---|
| `id` | string | Play id - use it with run_shell_command/write_file/get_play/etc. |
| `playground` | string | |
| `content` | object | The challenge/tutorial/course lesson this play is attached to, if any. |
| `content.kind` | string | |
| `content.name` | string | |
| `content.lesson` | string | |
| `machines` | string[] | |
| `createdAt` | string | |
| `expiresIn` | number | Seconds until expiry; only set while running. |
| `running` | boolean | |
| `url` | string | Human page URL (browser IDE). |
| `note` | string | |

#### `persist_play`

**Persist play** · scope: `playground:write` · not destructive

> Make a running play persistent, so it will be STOPPED (state kept) instead of
> destroyed once its lifetime expires.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `playId` | string | **yes** | | |

**Result:**

| Field | Type | Description |
|---|---|---|
| `ok` | boolean | |
| `playId` | string | |
| `note` | string | |

#### `stop_play`

**Stop play** · scope: `playground:write` · destructive

> Stop a running play. Its state (files, processes) is preserved and it
> auto-persists - restart it later with restart_play. Use destroy_play instead
> for a permanent teardown.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `playId` | string | **yes** | | |

**Result:**

| Field | Type | Description |
|---|---|---|
| `ok` | boolean | |
| `playId` | string | |
| `note` | string | |

#### `restart_play`

**Restart play** · scope: `playground:write` · no hints

> Restart a stopped play, resuming from its preserved state.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `playId` | string | **yes** | | |

**Result:**

| Field | Type | Description |
|---|---|---|
| `id` | string | Play id - use it with run_shell_command/write_file/get_play/etc. |
| `playground` | string | |
| `content` | object | The challenge/tutorial/course lesson this play is attached to, if any. |
| `content.kind` | string | |
| `content.name` | string | |
| `content.lesson` | string | |
| `machines` | string[] | |
| `createdAt` | string | |
| `expiresIn` | number | Seconds until expiry; only set while running. |
| `running` | boolean | |
| `url` | string | Human page URL (browser IDE). |
| `note` | string | |

#### `destroy_play`

**Destroy play** · scope: `playground:write` · destructive

> Permanently destroy a play - irreversible. Prefer stop_play if the user might
> want to resume later.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `playId` | string | **yes** | | |
| `confirm` | boolean | no | | Must be true to actually destroy. |

**Result:**

| Field | Type | Description |
|---|---|---|
| `ok` | boolean | |
| `playId` | string | |

#### `set_play_title`

**Set play title** · scope: `playground:write` · no hints

> Set (or, with an empty string, clear) a play's display title.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `playId` | string | **yes** | | |
| `title` | string | **yes** | length ≤ 120 | |

**Result:**

| Field | Type | Description |
|---|---|---|
| `ok` | boolean | |
| `playId` | string | |
| `title` | string | |

#### `set_play_lifetime`

**Set play lifetime** · scope: `playground:write` · no hints

> Set a running play's max play/idle time, in minutes (paid tier only).

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `playId` | string | **yes** | | |
| `minutes` | integer | **yes** | ≥ 1 | |

**Result:**

| Field | Type | Description |
|---|---|---|
| `ok` | boolean | |
| `playId` | string | |
| `minutes` | number | |

#### Inside a play

Run commands and write files in a play's machines, and expose its ports and shells as HTTPS URLs.

### `scan_ports`

**Scan ports** · scope: `playground:read` · read-only

> Scan a play's machine for listening ports before deciding what to expose. This
> is read-only and does not expose any ports. Only ports accessible from outside
> of the VM are returned. The tool is best effort and may return incommplete
> results.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `playId` | string | **yes** | | |
| `machine` | string | **yes** | | |

**Result:**

| Field | Type | Description |
|---|---|---|
| `ports` | object[] | |
| `ports[].machine` | string | |
| `ports[].ip` | string | |
| `ports[].number` | number | |
| `ports[].transport` | string | |
| `ports[].protocol` | string | |

#### `expose_port`

**Expose port** · scope: `playground:write` · destructive

> Expose a port on a play's machine as an HTTPS URL. Private by default: the URL
> opens only in a browser signed in to iximiuz Labs as the play's owner.
> Publicly exposed URLs can be opened in any browser or accessed from the
> command line (e.g., with curl). Public exposure requires explicit
> confirmation. Only ports available on the machine's external interface(s) can
> be exposed. To expose a localhost port or a port listening on an internal-only
> interface, forward it first (e.g., using socat). When in doubt, use scan_ports
> first to detect exposable ports.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `playId` | string | **yes** | | |
| `machine` | string | **yes** | | |
| `port` | integer | **yes** | 1 to 65535 | |
| `tls` | boolean | no | | Set to true if the target service speaks HTTPS (self-signed certificates are accepted). Defaults to false (plain HTTP). |
| `hostRewrite` | string | no | | Override the Host header sent to the service (e.g., "example.com"). |
| `pathRewrite` | string | no | | Path prefix to prepend to every proxied request (e.g., "/api"); must start with a slash. |
| `access` | string | no | `public`, `private` | Defaults to "private". |
| `confirmPublic` | boolean | no | | Must be true when access is "public". |

The schema allows no other arguments (`additionalProperties: false`).

**Result:**

| Field | Type | Description |
|---|---|---|
| `url` | string | HTTPS URL of the exposed endpoint. |
| `machine` | string | |
| `port` | number | |
| `access` | string | "private" or "public". |

#### `expose_shell`

**Expose shell** · scope: `playground:write` · destructive

> Expose an interactive shell on a play's machine as an HTTPS page with a web
> terminal. Private by default: the URL opens only in a browser signed in to
> iximiuz Labs as the play's owner. Public exposure requires explicit
> confirmation.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `playId` | string | **yes** | | |
| `machine` | string | **yes** | | |
| `access` | string | no | `public`, `private` | Defaults to "private". |
| `confirmPublic` | boolean | no | | Must be true when access is "public". |
| `name` | string | no | | |

**Result:**

| Field | Type | Description |
|---|---|---|
| `url` | string | HTTPS URL of the exposed endpoint. |
| `machine` | string | |
| `port` | number | |
| `access` | string | "private" or "public". |

#### `run_shell_command`

**Run shell command** · scope: `playground:write` · destructive

> Run a shell command inside a play's VM (bash -euo pipefail, verbatim - no
> templating). Each call must finish well under a minute: the MCP client
> enforces its own hard timeout regardless of timeoutSeconds. Anything that may
> take longer (clones, installs, pulls, builds, servers) must run detached - the
> whole job, including any preparatory steps, not just its last command - with
> stdin/stdout/stderr redirected (e.g. "nohup ... > /tmp/job.log 2>&1 \<
> /dev/null &"); then poll its output/exit status with quick follow-up calls.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `playId` | string | **yes** | | |
| `machine` | string | **yes** | | |
| `cmd` | string | **yes** | | |
| `user` | string | no | | In-VM unix user to run as. Defaults to the machine's default login user (the one the browser IDE logs in as); pass "root" explicitly for root. |
| `timeoutSeconds` | integer | no | 1 to 240 | Defaults to 60, max 240. |

**Result:**

| Field | Type | Description |
|---|---|---|
| `exitCode` | number or null | |
| `timedOut` | boolean | |
| `durationMs` | number | |
| `truncated` | boolean | true when the output was truncated VM-side before the caps below. |
| `stdout` | string | Truncated at 16000 chars. |
| `stderr` | string | Truncated at 16000 chars. |

#### `write_file`

**Write file** · scope: `playground:write` · destructive

> Write a file inside a play's VM (creates parent directories, writes via base64
> so there's no shell-quoting to fight). The file is always written as root;
> when "user" is given, it's chowned to that user afterwards. Content is capped
> at 46080 bytes (it travels inside a "single shell command) - for anything
> larger, run_command a download/generation step instead.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `playId` | string | **yes** | | |
| `machine` | string | **yes** | | |
| `path` | string | **yes** | | Absolute path, e.g. "/etc/app/config.yaml". |
| `content` | string | **yes** | | File content, up to 46080 bytes. |
| `user` | string | no | | In-VM unix user to chown the file to after writing. |
| `mode` | string | no | | Octal file mode, e.g. "644" or "0644". |

**Result:**

| Field | Type | Description |
|---|---|---|
| `ok` | boolean | |
| `path` | string | |
| `bytes` | number | Bytes written. |

#### Custom playgrounds

Your own playgrounds: create, change, share and delete them, or save a play as one.

#### `create_playground`

**Create playground** · scope: `playground:write` · not destructive

> Create a custom playground by layering overrides on top of a base playground's
> manifest. Only official playgrounds can be used as a base currently. Free-tier
> accounts are limited to one custom playground.
> machines/networks/tabs/initTasks/initConditions/categories/startupFiles
> default to the base playground's own when omitted.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `base` | string | **yes** | | Name of a system playground to build on (e.g. "docker", "k3s", "ubuntu") - see search_content/get_content for options. Must have no owner. |
| `name` | string | no | | Playground name; defaults to "my-\<base>". A unique suffix is appended automatically. |
| `title` | string | no | | |
| `description` | string | no | | |
| `machines` | any[] | no | | Machine overrides, merged by name onto the base playground's machines. |
| `startupFiles` | any[] | no | | Files written into the machines' rootfs before boot: { path, content \| source, mode, owner, append, machines }. |
| `networks` | any[] | no | | |
| `tabs` | any[] | no | | |
| `initTasks` | map of any | no | | Boot-time init tasks (name -> task definition). |
| `initConditions` | any | no | | |
| `markdown` | string | no | | Playground page body (markdown), up to 100000 characters. |
| `access` | string | no | `private`, `public` | "private" (default) - owner only; "public" - anyone can list/read/start it. |
| `categories` | string[] | no | | |

**Result:**

| Field | Type | Description |
|---|---|---|
| `kind` | string | |
| `name` | string | |
| `title` | string | |
| `description` | string | |
| `difficulty` | string | |
| `categories` | string[] | |
| `url` | string | Canonical human page URL on the site. |
| `base` | string | |

#### `update_playground`

**Update playground** · scope: `playground:write` · destructive

> REPLACE a custom playground's manifest wholesale - this is not a partial
> update. Pass the full desired manifest; any field you omit reverts to its
> default/empty state, not its previous value.
> machines/networks/tabs/initTasks/initConditions/categories/startupFiles
> default to the base playground's own when omitted. Only the owner can update a
> playground.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `playground` | string | **yes** | | Name of the custom playground to update. |
| `title` | string | no | | |
| `description` | string | no | | |
| `machines` | any[] | no | | |
| `startupFiles` | any[] | no | | Files written into the machines' rootfs before boot: { path, content \| source, mode, owner, append, machines }. |
| `networks` | any[] | no | | |
| `tabs` | any[] | no | | |
| `initTasks` | map of any | no | | |
| `initConditions` | any | no | | |
| `markdown` | string | no | | |
| `access` | string | no | `private`, `public` | "private" (default when omitted) - owner only; "public" - anyone can list/read/start it. |
| `categories` | string[] | no | | |

**Result:**

| Field | Type | Description |
|---|---|---|
| `kind` | string | |
| `name` | string | |
| `title` | string | |
| `description` | string | |
| `difficulty` | string | |
| `categories` | string[] | |
| `url` | string | Canonical human page URL on the site. |
| `base` | string | |

#### `remove_playground`

**Remove playground** · scope: `playground:write` · destructive

> Permanently delete a custom playground (only the owner can). Fails if it has
> an active or stopped persistent play - destroy those first.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `playground` | string | **yes** | | |
| `confirm` | boolean | no | | Must be true to actually delete. |

**Result:**

| Field | Type | Description |
|---|---|---|
| `ok` | boolean | |
| `playground` | string | |

#### `get_playground_access`

**Get playground access control** · scope: `playground:read` · read-only

> Show who can list, read, and start a custom playground the user owns: its
> access control (canList, canRead, canStart role lists). Use it before
> set_playground_access.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `playground` | string | **yes** | | |

**Result:**

| Field | Type | Description |
|---|---|---|
| `name` | string | |
| `accessControl` | map of any | The current access control: every action of this kind with its roles (courses also carry a `lessons` map of per-lesson overrides). |

#### `set_playground_access`

**Set playground access control** · scope: `playground:write` · not destructive

> Change who can list, read, and start a custom playground the user owns, e.g.
> make it public ({ canList: ["anyone"], canRead: ["anyone"], canStart:
> ["anyone"] }), private ("owner"), or share it with specific users. Partial:
> only the actions you pass change. Returns the resulting access control. Unlike
> update_playground's `access` flag, this does not touch the manifest.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `playground` | string | **yes** | | |
| `accessControl` | map of any | **yes** | | Actions to change, each an array of roles, e.g. { "canRead": ["anyone"] }; actions you omit keep their current roles. Roles: "anyone"; "authenticated" (any signed-in user); "owner" (only the authors/owner - private); "nobody" (disables the action even for the owner); "user:\<userId or nickname>"; "github:\<login>"; "has-pack:\<content-pack-name>" (buyers of that content pack; "has-pack:official-all" = paid members); "student:\<training-name>"; "instructor". |

**Result:**

| Field | Type | Description |
|---|---|---|
| `name` | string | |
| `accessControl` | map of any | The current access control: every action of this kind with its roles (courses also carry a `lessons` map of per-lesson overrides). |

#### `save_play_as_playground`

**Save play as playground** · scope: `playground:write` · not destructive

> Snapshot a stopped, persistent play's VM state into a brand-new reusable
> custom playground. The play must be stopped and persistent first - use
> persist_play then stop_play if it isn't yet, and note the stop takes ~30s to
> fully settle, so retry once if it reports the play is still finalizing.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `playId` | string | **yes** | | |
| `name` | string | no | | Defaults to "playground-\<playId>". |
| `title` | string | no | | Defaults to the play's title, or "Run \<playId>". |

**Result:**

| Field | Type | Description |
|---|---|---|
| `kind` | string | |
| `name` | string | |
| `title` | string | |
| `description` | string | |
| `difficulty` | string | |
| `categories` | string[] | |
| `url` | string | Canonical human page URL on the site. |
| `base` | string | |

#### Account

Your profile, learning progress, daily practice and email notifications.

#### `get_my_profile`

**Get my profile** · scope: `account:read` · read-only

> The authenticated user's plan/tier, join date, lifetime play/challenge stats,
> sign-in provider identity, email notification subscription, and active
> purchases (tier/bundle/content-pack).

**Arguments:** none.

**Result:**

| Field | Type | Description |
|---|---|---|
| `tier` | string | |
| `paid` | boolean | |
| `lifetime` | boolean | |
| `trial` | boolean | |
| `joinedAt` | string | |
| `totalPlayCount` | number | |
| `totalPlayMinutes` | number | |
| `solvedChallengeCount` | number | |
| `githubProfileId` | string | |
| `githubLogin` | string | |
| `gitlabProfileId` | string | |
| `googleProfileId` | string | |
| `emailNotifications` | object | |
| `emailNotifications.subscribed` | boolean | |
| `emailNotifications.email` | string | |
| `emailNotifications.newsletter` | boolean | |
| `emailNotifications.digest` | string or boolean | "daily" \| "weekly" \| false. |
| `purchases` | object[] | Each item may have other fields too. |
| `purchases[].type` | string | |
| `purchases[].name` | string | |
| `purchases[].title` | string | |
| `purchases[].lifetime` | boolean | |
| `purchases[].paid` | boolean | |

#### `get_my_progress`

**Get my progress** · scope: `account:read` · read-only

> The user's daily learning-activity streaks and recent history, derived from
> the practice calendar (started/completed challenges, tutorials, courses,
> roadmaps, skill paths, playgrounds).

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `tz` | string | no | | IANA timezone, e.g. "Europe/Berlin". Defaults to UTC. |
| `year` | integer | no | | Calendar year to report on. Defaults to the trailing 365-day window. |

**Result:**

| Field | Type | Description |
|---|---|---|
| `ready` | boolean | false while activity is still being backfilled - retry shortly. |
| `totalActiveDays` | number | |
| `totalEvents` | number | |
| `currentStreak` | number | |
| `longestStreak` | number | |
| `recentDays` | object[] | |
| `recentDays[].date` | string | |
| `recentDays[].count` | number | |
| `note` | string | |

#### `get_daily_practice`

**Get daily practice** · scope: `account:read` · read-only

> Today's daily-practice challenge suggestions (one per category) and whether
> each is solved.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `tz` | string | no | | IANA timezone, e.g. "Europe/Berlin". Defaults to the server's. |

**Result:**

| Field | Type | Description |
|---|---|---|
| `disabled` | boolean | |
| `date` | string | |
| `items` | object[] | |
| `items[].category` | string | |
| `items[].challenge` | object or null | |
| `items[].challenge.name` | string | |
| `items[].challenge.title` | string | |
| `items[].challenge.url` | string | |
| `items[].solved` | boolean | |
| `stats` | map of object | Per-category solved/total counts. |
| `stats.<key>.total` | number | |
| `stats.<key>.solved` | number | |

#### `manage_daily_practice`

**Manage daily practice** · scope: `account:write` · no hints

> Enable/disable daily practice, hide a suggested challenge (and replace it), or
> replace the suggestion for a category.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `action` | string | **yes** | `enable`, `disable`, `hide`, `replace` | |
| `challenge` | string | no | | Challenge name to hide. Required for action="hide". |
| `category` | string | no | `linux`, `networking`, `containers`, `kubernetes` | Category to replace. Required for action="replace". |

**Result:**

| Field | Type | Description |
|---|---|---|
| `ok` | boolean | |
| `disabled` | boolean | |
| `items` | object[] | |
| `items[].category` | string | |
| `items[].challenge` | object or null | |
| `items[].challenge.name` | string | |
| `items[].challenge.title` | string | |
| `items[].challenge.url` | string | |
| `items[].solved` | boolean | |

#### `manage_notifications`

**Manage email notifications** · scope: `account:write` · no hints

> Manage the user's email notification subscription (newsletter + digest
> cadence). "disable" turns off both the newsletter and digest tags but keeps
> the underlying email subscription intact - it does not unsubscribe the email
> address entirely. Changing the subscribed email address is not supported by
> this tool.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `action` | string | **yes** | `enable`, `disable`, `set_cadence` | |
| `newsletter` | boolean | no | | Include on the newsletter list. Ignored for action="disable" (always turned off). |
| `digest` | string | no | `daily`, `weekly`, `off` | Digest cadence. Ignored for action="disable" (always turned off). |

**Result:**

| Field | Type | Description |
|---|---|---|
| `ok` | boolean | |
| `newsletter` | boolean | |
| `digest` | string or boolean | "daily" \| "weekly" \| false. |

#### Authoring

Your author profile and the content you write.

#### `get_author_profile`

**Get author profile** · scope: `author:read` · read-only

> The authenticated user's author profile: bio, avatar, social links,
> official/certified/independent status, per-kind content stats, and the public
> profile page URL. If the user has no profile yet, returns a note pointing at
> create_author_profile instead of an error.

**Arguments:** none.

**Result:**

| Field | Type | Description |
|---|---|---|
| `exists` | boolean | |
| `note` | string | |
| `name` | string | URL slug of the profile - the value search_content's/search_playgrounds' authors facet takes. |
| `displayName` | string | |
| `bio` | string | |
| `avatarUrl` | string | |
| `socialProfiles` | object | |
| `socialProfiles.twitter` | string | |
| `socialProfiles.linkedin` | string | |
| `socialProfiles.github` | string | |
| `socialProfiles.website` | string | |
| `official` | boolean | |
| `certified` | boolean | |
| `independent` | boolean | |
| `stats` | map of number | Published content count per kind. |
| `url` | string | Public author profile page URL. |

#### `create_author_profile`

**Create author profile** · scope: `author:write` · not destructive

> Create the authenticated user's author profile - a prerequisite for
> create_content. Requires a paid/pro plan.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `name` | string | no | | URL slug; derived from displayName if omitted. |
| `displayName` | string | **yes** | | |
| `bio` | string | no | | |
| `avatarUrl` | string | no | | Defaults to the user's GitHub avatar, if their account is linked. |
| `socialProfiles` | object | no | | |
| `socialProfiles.twitter` | string | no | | |
| `socialProfiles.linkedin` | string | no | | |
| `socialProfiles.github` | string | no | | |
| `socialProfiles.website` | string | no | | |

**Result:**

| Field | Type | Description |
|---|---|---|
| `name` | string | URL slug of the profile - the value search_content's/search_playgrounds' authors facet takes. |
| `displayName` | string | |
| `bio` | string | |
| `avatarUrl` | string | |
| `socialProfiles` | object | |
| `socialProfiles.twitter` | string | |
| `socialProfiles.linkedin` | string | |
| `socialProfiles.github` | string | |
| `socialProfiles.website` | string | |
| `official` | boolean | |
| `certified` | boolean | |
| `independent` | boolean | |
| `stats` | map of number | Published content count per kind. |
| `url` | string | Public author profile page URL. |

#### `update_author_profile`

**Update author profile** · scope: `author:write` · not destructive

> Update the authenticated user's author profile - displayName, bio, avatarUrl,
> and/or socialProfiles. Only the fields you pass are changed.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `displayName` | string | no | | |
| `bio` | string | no | | |
| `avatarUrl` | string | no | | |
| `socialProfiles` | object | no | | |
| `socialProfiles.twitter` | string | no | | |
| `socialProfiles.linkedin` | string | no | | |
| `socialProfiles.github` | string | no | | |
| `socialProfiles.website` | string | no | | |

**Result:**

| Field | Type | Description |
|---|---|---|
| `name` | string | URL slug of the profile - the value search_content's/search_playgrounds' authors facet takes. |
| `displayName` | string | |
| `bio` | string | |
| `avatarUrl` | string | |
| `socialProfiles` | object | |
| `socialProfiles.twitter` | string | |
| `socialProfiles.linkedin` | string | |
| `socialProfiles.github` | string | |
| `socialProfiles.website` | string | |
| `official` | boolean | |
| `certified` | boolean | |
| `independent` | boolean | |
| `stats` | map of number | Published content count per kind. |
| `url` | string | Public author profile page URL. |

#### `create_content`

**Create content** · scope: `author:write` · not destructive

> Create a new draft piece of content - tutorial, challenge, course, shell gym,
> or skill path - seeded from the sample template. Requires an author profile
> first (create_author_profile) and a paid/pro plan.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `kind` | string | **yes** | `tutorial`, `challenge`, `course`, `shell-gym`, `skill-path`, `roadmap`, `blog-post` | |
| `name` | string | **yes** | | Content name/slug; a random suffix will be appended (unless the user is an official author). |
| `title` | string | no | | |
| `description` | string | no | | |
| `categories` | string[] | no | | |
| `tags` | string[] | no | | |
| `difficulty` | string | no | | Challenge only, e.g. "easy". |
| `difficulties` | string[] | no | | Skill path only. |
| `playground` | string | no | | Base playground for the sample content. Tutorial/challenge/shell-gym only; challenges default to "docker", shell gyms to "ubuntu-24-04". |
| `variant` | string | no | `simple`, `modular` | Course only; defaults to "simple". |

**Result:**

| Field | Type | Description |
|---|---|---|
| `kind` | string | |
| `name` | string | |
| `title` | string | |
| `description` | string | |
| `difficulty` | string | |
| `categories` | string[] | |
| `url` | string | Canonical human page URL on the site. |

#### `get_content_access`

**Get content access control** · scope: `author:read` · read-only

> Show who can do what with a piece of content the user authored: its access
> control (per-action role lists). Actions vary by kind: canList, canRead,
> canStart, plus canPreview (tutorials, skill paths) and canReadSolution
> (challenges); courses also carry per-lesson overrides under `lessons`. Use it
> before set_content_access.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `kind` | string | **yes** | `tutorial`, `challenge`, `course`, `shell-gym`, `skill-path`, `roadmap`, `blog-post` | |
| `name` | string | **yes** | | |

**Result:**

| Field | Type | Description |
|---|---|---|
| `kind` | string | |
| `name` | string | |
| `accessControl` | map of any | The current access control: every action of this kind with its roles (courses also carry a `lessons` map of per-lesson overrides). |

#### `set_content_access`

**Set content access control** · scope: `author:write` · not destructive

> Change who can do what with a piece of content the user authored, e.g. make a
> draft public ({ canList: ["anyone"], canRead: ["anyone"], canStart: ["anyone"]
> }), private ("owner"), or share it with specific users. Partial: only the
> actions you pass change. Returns the resulting access control. Note the draft
> stays unpublished (not listed in the catalog) - publishing is a separate,
> admin-side step.

**Arguments:**

| Argument | Type | Required | Allowed values | Description |
|---|---|---|---|---|
| `kind` | string | **yes** | `tutorial`, `challenge`, `course`, `shell-gym`, `skill-path`, `roadmap`, `blog-post` | |
| `name` | string | **yes** | | |
| `accessControl` | map of any | **yes** | | Actions to change, each an array of roles, e.g. { "canRead": ["anyone"] }; actions you omit keep their current roles. Roles: "anyone"; "authenticated" (any signed-in user); "owner" (only the authors/owner - private); "nobody" (disables the action even for the owner); "user:\<userId or nickname>"; "github:\<login>"; "has-pack:\<content-pack-name>" (buyers of that content pack; "has-pack:official-all" = paid members); "student:\<training-name>"; "instructor". |

**Result:**

| Field | Type | Description |
|---|---|---|
| `kind` | string | |
| `name` | string | |
| `accessControl` | map of any | The current access control: every action of this kind with its roles (courses also carry a `lessons` map of per-lesson overrides). |
