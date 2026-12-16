# apicat

English | [简体中文](README.zh-CN.md)

**API documentation infrastructure for the agent era.**

AI agents are becoming the primary authors — and consumers — of code. When an agent integrates with an API, it needs structured, machine-readable documentation. Existing API doc tools are built for humans first (fancy UIs, "Try it" buttons) and treat the spec as an afterthought.

apicat inverts that:

> **The OpenAPI spec is the first-class citizen. HTML rendering is just one view of it.**

Agents read the raw spec. Humans browse and debug the same source in a local React workbench. Both stay in sync because there is only one source.

## Features

- **Languages** — Simplified Chinese and English, with browser-language detection and a persistent manual choice in the sidebar. UI messages are translated; API terminology, schema types, document content and request/response data stay unchanged.
- **One command, zero setup** — point it at a directory containing an OpenAPI spec and get browsable docs
- **Multi-file specs** — `$ref` across files resolved out of the box (OpenAPI 3.0 / 3.1)
- **Single binary** — Go-compiled, the production React bundle is embedded; no Node or Python required at runtime
- **React workbench** — React + TypeScript + Vite + shadcn/ui + Tailwind CSS, served by Echo v5; overview, endpoint documentation, reusable definitions, environments, and HTTP debugging
- **Shared definitions** — browse `components` from the sidebar or `/components`, including schemas, parameters, request bodies, responses, and other reusable definitions
- **Direct links** — endpoint pages use `/endpoints/{operationId}`. Missing, duplicate, or non-URL-safe IDs receive a stable generated ID; old query/hash links are not supported.
- **Search** — filter endpoints by method, path, summary, operationId, or description; find shared definitions by category, name, or description
- **Collapsible navigation** — API tags and component categories start collapsed; search reveals matching groups and clearing it restores their state
- **Light / dark theme** — follows your system by default, with a manual override
- **Live reload** — `-watch` reloads the spec when files change; a broken edit keeps the last good version
- **Lint hints** — missing summaries, descriptions, operationIds, and error responses are counted on the overview page and marked inline where they occur

## Install

```bash
go install github.com/apicat/apicat/v3/cmd/apicat-cli@latest
```

Or build from source (Go 1.25+ and Node 24+ / npm):

```bash
git clone https://github.com/apicat/apicat.git
cd apicat
npm --prefix web ci
npm --prefix web run build
go build -o apicat-cli ./cmd/apicat-cli
```

## Usage

apicat is project-based: by default, specs live centrally under `~/.apicat/projects/`, one directory per project, keyed by the project's absolute path with every character outside `[A-Za-z0-9_-]` replaced by `-` (e.g. `/Users/alice/dev/shop` → `-Users-alice-dev-shop`). Run from your project root and apicat finds its spec directory automatically:

```bash
cd path/to/your-project
apicat-cli
```

To configure a project's spec directory, create `.apicat/setting.json` in the project root:

```json
{
  "spec_dir": "docs/api"
}
```

Relative paths resolve against the project root; absolute paths are also supported. Run `apicat-cli`, `apicat-cli -watch`, or `apicat-cli check` from that root to use the setting. Read `<project>/.apicat/setting.json` first. Only when that file is absent, read `~/.apicat/projects/<encoded-path>/setting.json`. Both configs resolve relative paths against the project root; parent directories are not searched. Paths are used literally, without `~` or environment-variable expansion.

If neither config exists, or the selected config has an unset, empty, or whitespace-only `spec_dir`, the existing `~/.apicat/projects/<encoded-path>/` default is used. An existing local config replaces the fallback config entirely. Invalid JSON, unknown fields, invalid field types, and unreadable configs report an error without trying another config. Configuration selects the directory; it does not create it or move existing specs. Restart the CLI after changing the config; `-watch` only reloads specs.

An explicit spec directory overrides the config (and skips reading it):

```bash
apicat-cli path/to/spec-dir
```

Either way, the spec directory must contain an `openapi.yaml`, `openapi.yml`, or `openapi.json` entry file; referenced files are resolved relative to it. Then open http://127.0.0.1:20317.

Flags:

| Flag | Default | Description |
|------|---------|-------------|
| `-port` | `20317` | Port to listen on |
| `-host` | `127.0.0.1` | Host to bind to |
| `-watch` | off | Reload when spec files in the directory change |

## Local workbench

- **Environments** (`/environments`): create development, test, and production environments with a base URL and variables. Global variables apply to every environment; enabled environment variables override matching global names. Use `{{name}}` in request URLs, parameter values, headers, and bodies. Values are substituted literally, not evaluated as scripts.
- **HTTP debugging**: open an endpoint, select **接口调试**, edit path/query parameters, headers, authentication and raw body, then send. Requests execute in Go, so target APIs do not need browser CORS configuration. Supports HTTP(S), Bearer headers, JSON/text/URL-encoded bodies, cancellation, configurable timeouts, response headers/body, and binary responses shown as Base64. No automatic redirects, application-level retries, or shared cookie jar. Responses are capped at 2 MiB and marked when truncated.
- **Parameter handling**: inherits path-level parameters and operation/path-level servers. Common query arrays/objects support form, spaceDelimited, pipeDelimited and shallow deepObject. Complex path serialization and multipart uploads are not automated; unsupported cases are reported. You can edit already-serialized values directly in the URL. This is interactive debugging, not an assertion-based automated test runner.
- **Storage**: environments are saved to `<spec-directory>/.apicat/workspace.json` with owner-only file permissions, atomic replacement, and revision conflict detection within one running workbench. UI “hide” masks values; it does not encrypt the file. Keep this file out of version control if it contains credentials. Request drafts and responses stay in page memory and are not persisted as history.
- **Local access**: the API validates Host/Origin and requires a session token for mutations and request execution. The default listener remains `127.0.0.1`; this local workbench is not a multi-user authenticated server.

### Frontend development

Start Go with `go run ./cmd/apicat-cli -watch /path/to/spec-dir`, then run `npm --prefix web run dev`. Vite serves the development UI and proxies `/api` to `127.0.0.1:20317`. Change the proxy in `web/vite.config.ts` if using another backend port.

`npm --prefix web run build` performs TypeScript checking and builds `web/dist`; rebuild the Go binary to embed those assets. The generated bundle is committed so `go install` and Go-only builds continue to work. Frontend source changes must include the regenerated bundle. `make build` installs locked frontend dependencies, builds assets, and builds the CLI. Run `npm --prefix web test` and `go test ./...` for regression checks. Spec watch reloads the document in the browser without discarding request drafts; failed spec loads keep the last good document.

## Check documentation

Check a spec without starting the web server:

```bash
apicat-cli check                         # current project's spec directory
apicat-cli check /path/to/spec-dir       # explicit directory
apicat-cli check -json                   # structured output for agents and CI
apicat-cli check -json /path/to/spec-dir
```

Put flags before the directory. A directory literally named `check` can still be served as `apicat-cli ./check`.

The command loads the spec, resolves references, and runs the same six documentation-quality rules as the UI. Each operation is checked once even if it has multiple tags. Reports include API-level and endpoint-specific hints; field-description hints aggregate missing fields per operation.

Exit codes: **0** = loaded with no quality hints; **1** = quality hints found; **2** = loading, argument, or output error. `-json` writes one JSON object to stdout with `status` (`ok`, `hints`, or `error`), `spec_dir`, `errors`, `lint_total`, and `hints` (`method`, `path`, `message`; API-level hints omit method/path). Usage errors and parser diagnostics go to stderr. On loading failure, zero lint counts mean lint was not run; inspect `status` and `errors` first.

This is a loading and documentation-quality check, not complete OpenAPI specification validation. It does not verify unique operationIds, agreement with implementation, unused schemas, or schema fields beyond the rendering depth limit. AI authors should run it after writing or updating a spec, fix issues within scope, and rerun it before reporting completion.

## Agent Skill

[`skills/apicat-spec/`](skills/apicat-spec/SKILL.md) is an [Agent Skill](https://code.claude.com/docs/en/skills) that teaches a coding agent to write OpenAPI specs the way apicat expects them — stored in apicat's project directory and rendering with zero lint hints. To use it in your project:

```bash
mkdir -p .claude/skills
cp -r skills/apicat-spec .claude/skills/
```

Then ask your agent to create or update your API spec; it picks up the conventions automatically: where the spec lives (local or fallback `setting.json` → `spec_dir`, defaulting to `~/.apicat/projects/<encoded-path>/`), entry-file naming, multi-file `$ref` layout, required descriptions, error responses, and examples. The skill file is plain Markdown, so it also works with other tools that read skill/instruction files.

If you explicitly choose a spec directory inside your project, the skill also creates or updates `.apicat/setting.json` to point to it, unless you ask not to persist the choice. If you leave the directory unspecified, existing configuration takes precedence; using apicat's default directory does not require creating a settings file.

## Cloud documentation hosting

`apicat-server` serves read-only documentation. Create a project in your personal workspace or a team, publish from the CLI and share project or endpoint links. Supply a PostgreSQL database and an existing private S3-compatible bucket.

| Server environment variable | Purpose |
|---|---|
| `APICAT_DATABASE_URL` | PostgreSQL connection string with permission to create the application tables |
| `APICAT_S3_BUCKET`, `APICAT_S3_ACCESS_KEY`, `APICAT_S3_SECRET_KEY` | Snapshot bucket and read/write credentials |
| `APICAT_S3_ENDPOINT`, `APICAT_S3_REGION` | Custom S3 endpoint and region. The default region is `us-east-1` |
| `APICAT_OPEN_REGISTRATION` | Set to `true` to allow registration, including initial account setup. Defaults to closed |
| `APICAT_LISTEN`, `APICAT_COOKIE_SECURE` | Defaults to `127.0.0.1:20318` and secure cookies. Set the cookie option to `false` for local HTTP development only |

For local development, copy [`.env.example`](.env.example) to `.env` in the repository root and edit the database and storage settings. The example enables registration and allows cookies over local HTTP. Git ignores the root `.env` file.

Run `go run ./cmd/apicat-server` from the repository root. At startup the server reads an optional `.env` from its working directory. Existing environment variables take precedence. Restart the server after editing the file.

After signing in, open **My projects**, click **Create project** and choose a personal or team workspace. Open **…** → **Connect & share** in the top right of the project page to copy the project link, the binding command or the agent command for a published document. Run the following commands from your local project root.

```bash
apicat-cli login http://127.0.0.1:20318 you@example.com
apicat-cli bind http://127.0.0.1:20318/projects/<project-id>
apicat-cli publish
```

After signing in with the CLI, you can create and bind a private project. The CLI uses your personal workspace automatically when it is your only option. If you also belong to a team, the terminal prompts for a workspace. Run the following command to publish the configured local spec as revision 1.

```bash
apicat-cli create orders --publish
```

Omit `--publish` to create and bind only. To use a specific spec directory for the first publication, run `apicat-cli create orders --publish ./spec`. The CLI uses the instance from your most recent successful login. Use `--server <instance-url>` to select another saved login or one from an older CLI. An existing local binding stops creation before the CLI contacts the server. If publication fails, the binding is saved. Fix the issue and retry with `apicat-cli publish`, passing the same spec directory if you specified one.

`publish [spec-directory]` collects the entry file and its relative YAML/JSON references, up to 512 files and 8 MiB of source in total. The client and server validate the snapshot. Refresh the project page after publication. Bindings live in the project's `.apicat/setting.json`. Login and revision state live under the user's `.apicat/cloud/` directory. Use `login <server-url> <email> --password-stdin` to read a password from standard input. Remote instances use HTTPS.

### Change your password

After signing in, click your avatar in the upper right and choose **Change password**. Enter your current password, enter the new password twice and click **Save password**. Choose a different password with at least 10 characters and at most 72 UTF-8 bytes.

This browser stays signed in. Other browsers and the CLI need to sign in again. Run `apicat-cli login <server-url> <email>` with your new password to resume using your existing project bindings.

### Public and private projects

New projects default to private. Existing projects also stay private after upgrading. Project owners can choose **Public project** at creation or open **…** → **Project visibility** on the project page to review the current setting and confirm a change. Anyone with a public link can browse the latest endpoints and schemas without signing in. Only project members can browse revision history.

Give an agent the **Raw OpenAPI document** link from **…** → **Connect & share** on the project page to read the latest entry and its relative `$ref` files. The entry URL, `/api/cloud/projects/<project-id>/raw/openapi`, stays the same across publications. Switching back to private applies private access rules to subsequent requests for those links immediately. Using `apicat-cli read` still requires signing in to the instance.

### Pulling and merging documents

Run `apicat-cli pull` from a bound project to retrieve the latest entry file and its references. Read-only members can also pull. If you publish from an explicit directory such as `apicat-cli publish ./spec`, pass the same directory to pull and confirmation. Use `apicat-cli read` to access dependency projects online.

A first pull into an empty directory creates the source files. If existing local files differ at the same paths, the CLI keeps them and reports conflicts. Subsequent pulls compare the last synchronized revision, local edits and incoming changes. Non-overlapping line edits merge automatically. Overlapping edits, delete/modify conflicts and files too large for automatic comparison are left for you or your agent to resolve.

```bash
apicat-cli pull
# If conflicts are reported, compare base/ and remote/ at the printed path.
# Edit the files in your local spec directory, then confirm the resolution.
apicat-cli pull --continue
apicat-cli publish
```

Run `pull --continue` only when prompted. It validates the merged document and records the revision you reviewed. For example, after pulling revision 5 onto revision 4, the next publish requires the server to still be at revision 5. If someone has published revision 6, pull again. The server checks both the revision and publishing permission on every publish.

### Team workspaces

Open **My teams** after signing in to create a team. On the team page, open **Manage team members**, select **Invite members**, enter an email address and share the invitation link. Links expire after seven days. Issuing a new link for the same email replaces the previous one. The team owner can revoke pending invitations. Invited users can register with the matching email when open registration is disabled.

Members can create projects on the team page and become the owners of those projects. Team members can browse public team projects. Access to another member’s private project requires a separate project invitation, which grants read access by default. Team owners can read the latest documentation for projects they do not belong to under **Other team projects**. Revision history and publishing follow project membership and publishing permissions.

Open an existing project, choose **…** → **Move project**, select a team you belong to and confirm. You can move your own personal projects and projects from teams you own. The project owner must also belong to the destination team, which must have no project with the same name. The project keeps its owner, members, invitations, visibility, revision history, document links and CLI bindings. The destination team owner takes over the right to view the latest revision and transfer project ownership.

On the team page, the team owner can choose **Transfer ownership** beside any project and select an existing team member. The new owner can publish, manage members and change project visibility. The previous owner keeps publishing access until the new owner changes it. Existing document links, CLI bindings and revision history continue to work.

In **Manage team members**, the team owner can choose **Remove from team** and confirm. Removal revokes the member’s access to private projects, revision history, publishing and management across that team, and invalidates their team and project invitations there. The team owner takes over any projects the departing member owns. To choose a different successor, transfer those projects first. The former member can still read the latest public documentation as a visitor. Rejoining the team requires new project grants to regain member access.

Run this command from the local project root to create a project in a specific team, bind it and publish revision 1.

```bash
apicat-cli create orders --team "Commerce" --publish
```

`--team` accepts an exact, case-sensitive team name or a team ID. If a name matches multiple teams, the CLI lists their IDs. The team page URL also contains the ID at `/teams/<team-id>`. Use `--personal` to select your personal workspace explicitly. Non-interactive scripts with multiple workspaces must specify one. For an existing Cloud project, use the `apicat-cli bind` command on its project page.

### Members and dependency documentation

From the project page, the owner can open **…** → **Manage members**, select **Invite members**, enter an email, and share the invitation link. Invitees sign in or register with that email and accept to gain read access. An active invitation allows registration even when public registration is closed. Links expire after seven days. Generating a replacement link or revoking a pending invitation invalidates the old link. Owners can grant or revoke publishing rights and remove members. Subsequent browser and CLI requests check the current membership.

From the root of an API consumer project, run:

```bash
apicat-cli deps add orders https://docs.example.com/projects/<project-id>
apicat-cli docs
apicat-cli read orders
apicat-cli read orders createOrder
```

Dependency aliases live in the project's `.apicat/setting.json` under `dependencies` and can be shared through Git. A frontend project can have dependencies without a publish target. Each user signs in to the corresponding instance. The CLI reads online and prints JSON. Use a `routeId` from the endpoint list to get the original operation, inherited parameters and referenced definitions, or copy the `apicat-cli read <endpoint-url>` command from the web UI. Reference keys are relative to the snapshot root. Nested references resolve relative to the file containing their definition. Use `read self` for the bound project. Publishing always targets the bound project.

### Revision history and restore

Open **…** → **Version history** on the project page to see revisions, authors and publication times, newest first. Select a revision to browse its endpoints and schemas. Navigation and shareable URLs in a historical document stay on that revision. Read-only members can also browse history.

Members with publish access can choose **Restore** on an earlier revision. For example, restoring revision 5 when revision 8 is current publishes revision 9, marked “Restored from revision 5”. All earlier revisions remain available. If someone publishes while the confirmation is open, review the refreshed history and confirm again. After a restore, the project page, `apicat-cli read` and the next `apicat-cli pull` all use the new revision.

## Roadmap

- **Agent-native access** — API discovery/search, MCP server for Claude Code / Cursor and friends

## v3 rewrite

This is a ground-up rewrite. The previous 2.x codebase is preserved on the [`old`](https://github.com/apicat/apicat/tree/old) branch; 2.x releases remain available under [tags](https://github.com/apicat/apicat/tags).

## License

[AGPL-3.0](LICENSE)
