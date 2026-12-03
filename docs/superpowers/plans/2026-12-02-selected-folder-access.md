# Selected folder access: implementation plan

Date: 2026-12-02. Acceptance criteria:
`docs/superpowers/specs/2026-12-02-resource-access-acceptance.md`; this plan
delivers the part an admin needs first: add a person to the workspace who
reaches only the folders chosen for them, to view or to edit.

There is no new kind of person. Everyone in a workspace holds
`Workspace:<ws>#members`. What they reach is their grants:

- **Whole workspace**: `project:<ws>-root#reader`, as every member has today.
- **Selected folders**: no root grant; `reader` (view) or `reader` + `writer`
  (edit) on each chosen `project:<id>`. Subfolders follow through `parent`.

The model (`internal/profiles/cluster/authz/model/model.fga`) does not change.
Paths are relative to `agentarea-platform/` unless they start with
`agentarea-webapp/` or `.github/`.

## Why a route list

Most workspace routes do not check access per object: a caller admitted to the
workspace reads everything there. Until those reads are checked where the data
is read (the next piece of work), a person without the root grant is admitted
only to routes that check per object. Every other route and every other door
(A2A, the MCP endpoint, OAuth connect, client MCP, the MCP proxy) refuses them,
because they are not in `AccessibleWorkspaces`. A route added later is closed
to them until it checks per object and joins the list.

## Backend

### 1. Graph tests run in CI

- `.github/workflows/ci.yml`, the job that sets `AGENTAREA_DB_TEST_URL`: add an
  `openfga/openfga` service (in-memory datastore, `run`, health check) and set
  `AGENTAREA_TEST_OPENFGA_URL`. Root `Makefile` `db-test-up`/`db-test-down`
  start and stop the same container.
- The integration tests in `internal/profiles/cluster/authz/` run instead of
  skipping. Put the store-per-test helper in a small package other tests can
  import.

### 2. Folders are graph objects

- `internal/kernel/authz/grants.go`: `ProjectSeed(projectID, workspaceID string,
  parentID *string, creator string) []Tuple` writes
  `project:<id>#workspace@Workspace:<ws>`,
  `project:<id>#parent@project:<parent or <ws>-root>`, and `reader`, `writer`,
  `manager` for the creator. `RevokeProject` deletes every tuple on
  `project:<id>`. Idempotent writes, as `GrantResourceOwner`.
- `internal/modules/projects/service`: `Create` writes the seed before commit
  (a failed write rolls the insert back, `OwnershipError`). `Update` that
  changes the parent rewrites the `parent` tuple. `Delete` revokes after
  commit.
- A recorded graph step in `migrate` (see `internal/kernel/authz/migrations.go`
  and `app/graph_migrations.go`) seeds every existing project: `workspace`,
  `parent` (its DB parent or the root), creator tuples when the creator is
  still a member. Idempotent.

### 3. The gate knows who reads the root

- `internal/profiles/cluster/authn/gate.go` `resolveAccess`: for each workspace
  in `Workspace#members` of the user, decide whether the user reads
  `project:<ws>-root` (`Check can_read`). Those that do go to
  `AccessibleWorkspaces` as today. Those that do not go to a new
  `Principal.FolderWorkspaces`. A graph error fails the request; it never puts
  a workspace into `AccessibleWorkspaces`.
- Agents and admins read the root (agent enrollment writes it; `admin from
  workspace` gives it), so nothing changes for them.
- `internal/kernel/authn`: `Route.PerObject bool`; `Principal.EnterPerObject`
  admits a `FolderWorkspaces` workspace only when the route is `PerObject`;
  `Caller.ReadsRoot bool` (true for every caller admitted through
  `AccessibleWorkspaces`). Refusal: 403 with code `workspace_scope`.
- `app/edge.go`: `edge.Workspace` marks the route `PerObject` from one table in
  a new `app/per_object_routes.go`, keyed by method and chi route pattern:

  | Method | Pattern under `/v1/workspaces/{workspace}` |
  |---|---|
  | GET | the workspace itself, if the webapp shell needs it |
  | GET | `/projects/`, `/projects/{project_id}` |
  | GET | `/projects/{project_id}/files`, `/projects/{project_id}/files/*`, `/projects/{project_id}/files/download/*` |
  | POST | `/projects/{project_id}/files/upload-urls` |
  | DELETE | `/projects/{project_id}/files/*` |

  A test walks the built router and fails when a table entry matches no
  route. Read which calls the webapp shell makes on every page and add only
  those that are safe (the caller's own profile, the workspace's name and
  logo); the rest the webapp stops calling for such a person (Webapp, 3).
- `GET /v1/workspaces` lists `FolderWorkspaces` too, each with
  `access: "all" | "selected"`.

### 4. Project routes check per object

- When `Caller.ReadsRoot`, nothing changes (every folder is open in this
  piece of work, so a root reader reads them all; no graph call).
- Otherwise: `List` returns the projects of `ListObjects(user, can_read,
  project)` in the workspace; `Get`, `ListFiles`, `Download`, `FileURL` need
  `can_read`; `PlanUploads`, `DeleteFile` need `can_write`. Not readable
  answers 404, readable but not writable 403.
- Project responses carry the caller's `can_write` and `can_manage`.

### 5. Folder permissions

`GET/POST /projects/{project_id}/permissions`,
`PATCH/DELETE /projects/{project_id}/permissions/{permission_id}`, in the
identity module (or projects, whichever keeps the layering clean), designed to
mount later for other kinds from one table of kinds and roles.

- Permission: `{id, type: "user", subject: {id, name, email}, role: "viewer" |
  "editor" | "manager", inherited, inherited_from, status: "active" |
  "pending"}`. `id` is `u_<user id>` or `i_<invitation id>`. Inherited
  entries come from parent folders (`inherited_from` names the folder) and
  from the root (`{"type": "workspace"}`, everyone with whole-workspace
  access). Inherited entries are read-only.
- `viewer` = `reader`; `editor` = `reader`, `writer`; `manager` = all three.
  A role change is one graph `Write` computed from a fresh read of the
  subject's tuples on the folder.
- Needs `can_manage` on the folder (its creator, a manager, an admin).
- `POST` with `subject.id` of a workspace member grants. `POST` with
  `subject.email` of someone not in the workspace creates an invitation with
  selected access carrying that grant (section 6) and answers 202 with a
  `pending` entry.
- Every change is audited: `access.grant`, `access.update`, `access.revoke`.
- OpenAPI in `agentarea-webapp/src/api/openapi.json` and
  `tools/openapigen/routes.json`; regenerate. Before `make generate`, check
  that `git diff --stat` of the generated paths shows nothing you did not
  write.

### 6. Invitations carry access

- Migration `internal/schema/migrations/00017_invitation_access.sql` (next
  goose file; `SET LOCAL lock_timeout` and a `Down`, as `00013`):
  `workspace_invitations.grants jsonb NOT NULL DEFAULT '[]'`
  (`[{"project_id": "<uuid>", "role": "viewer" | "editor"}]`) and
  `whole_workspace boolean NOT NULL DEFAULT true`.
- `POST /invitations` accepts both. `whole_workspace: false` needs at least
  one grant. Each grant is checked when the invitation is made: the folder is
  in the workspace and the inviter has `can_manage` on it.
- `admit` (`internal/modules/identity/service/service.go`) writes `members`,
  the root `reader` only when `whole_workspace`, then each grant. A folder
  gone by then is skipped and logged. A person already in the workspace keeps
  what they have and receives the grants.
- `ListMembers` reports each member's `access: "all" | "selected"` from the
  root's `reader` tuples (one graph read).

### 7. Removal

`finishRemoval` (`internal/modules/identity/service/members.go`) also deletes
the user's `reader`, `writer`, `manager` tuples on every project of the
workspace. Invited back, they start with nothing.

### Tests (written first, seen red)

Real Postgres (`AGENTAREA_DB_TEST_URL`) and OpenFGA
(`AGENTAREA_TEST_OPENFGA_URL`).

- An acceptance test through the built router (`app/selected_access_db_test.go`):
  invite with `whole_workspace: false` and one folder as viewer; accept; the
  person lists exactly that folder and its subfolder, reads its files, gets
  403 on upload, 404 on another folder, 403 `workspace_scope` on agents,
  tasks, secrets, MCP servers, members and the workspace file API; A2A, the
  MCP endpoint and OAuth connect refuse them; an API key of theirs reaches no
  more than their session does.
- The same with `editor`: upload and delete work in the folder only.
- A whole-workspace member sees nothing change: every folder listed, no graph
  call on project reads.
- Permissions: list shows direct, inherited-from-folder and workspace entries;
  grant, change, revoke write exactly the role's tuples; a non-manager gets
  403; an unknown email creates a pending invitation; revoking it works.
- Migration step: seeds existing projects, idempotent, skips a creator who
  left.
- Removal leaves no tuple of the user on the workspace's projects and leaves
  their tuples in another workspace alone.
- The route-table test of section 3.

## Webapp

Read `agentarea-webapp/AGENTS.md` and `agentarea-webapp/Design.md` first and
reuse the shared components they name. No toasts. No tests except a pure
`.ts` module.

1. **Invite dialog** (`src/app/w/[workspace]/(main)/members/components/InviteDialog.tsx`):
   "Access: whole workspace / selected folders"; for selected folders, rows
   of folder + role (view, edit).
2. **Members table**: an access column ("Whole workspace" / "N folders");
   invitations show the same.
3. **Selected-access shell**: from `access` in the workspace response, the
   navigation shows Folders only, `/w/{slug}` lands on the folders list, any
   other workspace page redirects there, and the shell skips calls those
   people cannot make. The decision is one pure function in `src/lib/` with a
   test.
4. **Folder Access tab** beside the folder's other tabs: the permissions list
   with role selects, inherited rows with their source, pending invitations,
   and an "Add people" field taking a member or an email.
5. Strings in `messages/en.json` and `messages/ru.json`. Those two files hold
   other people's uncommitted edits in the shared checkout: add your keys
   without touching theirs.

## Done when

`make -C agentarea-platform check`, `make check-db` with both test URLs set,
and `pnpm -C agentarea-webapp run check` pass, and the acceptance test above
passes.
