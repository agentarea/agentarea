# Resource access: acceptance criteria

Date: 2026-12-02. Status: proposed. The design
(`2026-12-01-folder-access-and-guests-design.md`) is redone against these
criteria; a criterion here wins over the design.

Each criterion is checked by an automated test against real Postgres and
OpenFGA, except the `UX` ones, which are checked by hand on a staging
workspace.

## Terms

- **Person**: a user account. **Agent**: a principal of the workspace that
  runs on its own grants.
- **Object**: a folder, task, file, agent, MCP server or API connection, skill,
  secret.
- **Container**: the folder an object lives in, or the workspace root.
- **Role**: a named set of permissions. A workspace role (Admin, Member, Guest)
  is a preset: what the person sees by default and which workspace actions
  they may take. An object role (Viewer, Editor, ...) applies to one object.

## A. Workspace roles

- **A1.** An admin adds a person by email and picks a workspace role: Admin,
  Member or Guest.
- **A2.** Member and Guest differ only in what their role grants; there is no
  other kind of person. Defaults:

  | Role | Sees by default | Workspace actions |
  |---|---|---|
  | Admin | everything | everything |
  | Member | everything open to the workspace | create objects, run agents they may run, connect integrations, mint own API keys |
  | Guest | nothing | none |

- **A3.** Workspace actions are permissions, each grantable on its own: create
  folders, create agents, create skills, connect integrations, run agents
  (spend), invite people, mint API keys, manage settings, policies,
  providers, billing.
- **A4.** An admin changes a person's role at any time. The change applies to
  that person's next request, on every channel (E1), with no re-login.
- **A5.** The owner is always an admin and cannot be demoted or removed
  without transferring ownership.
- **A6.** The model takes custom roles (another preset) without a schema or
  API change; building them is out of scope.

## B. Granting access to an object

- **B1.** Every object kind has an Access panel listing who has access:
  direct entries, entries inherited from a container (naming it), "everyone
  in the workspace", admins, and pending invitations.
- **B2.** Whoever manages an object, and any admin, grants a person, an agent
  or everyone in the workspace a role on it, changes that role, and revokes
  it. Roles per kind:

  | Kind | Roles |
  |---|---|
  | Folder | Viewer, Editor, Manager |
  | Task | Viewer |
  | File | Viewer |
  | Agent | Viewer, Can run, Editor, Manager |
  | MCP server / API connection | Can use, Editor, Manager |
  | Skill | Viewer, Editor, Manager |
  | Secret | Can use, Manager |

- **B3.** Sharing with an email that is not in the workspace invites that
  person as a Guest holding exactly that grant. On acceptance they reach that
  object and nothing else.
- **B4.** Access to a folder covers everything inside it: subfolders, files,
  and tasks run in it. A subfolder cannot take away what its parent grants.
- **B5.** A folder is either open to the workspace (everyone: view, or view
  and edit) or restricted (only the people and agents listed, plus admins).
  Switching is one control in its Access panel.
- **B6.** A secret's value is never readable through any role. "Can use"
  lets an agent use it in a run.
- **B7.** A grant applies to the grantee's next request. A revocation does
  too; an open live stream stops delivering within 60 seconds.
- **B8.** Admins can always manage every object. A change that would leave an
  object with no manager other than admins is allowed only to an admin.

## C. What a person sees

- **C1.** A person sees only objects they can read, everywhere the product
  shows objects: lists, search, counts, totals, costs, dashboard, inbox,
  audit, insights, notifications and emails.
- **C2.** An object the person cannot read answers "not found", the same as
  one that does not exist.
- **C3.** "Shared with me" lists every object shared directly with the person,
  with who shared it and when.
- **C4.** A Guest's navigation shows only what they can use. No screen they
  open shows an object they cannot read.

## D. Agents and runs

- **D1.** An agent reaches only what it is granted, or what is open to the
  workspace. It gets no more than a person with the same grants.
- **D2.** Starting a run needs "Can run" on the agent and the "run agents"
  workspace action.
- **D3.** A run never widens access. Starting a run in a folder needs both
  the starter and the agent to read it.
- **D4.** A restricted folder's content does not flow into a place people
  without access can read. A run outside the folder cannot read the folder's
  files, even when its agent holds a grant on the folder.
- **D5.** A run's transcript, events, outputs and artifacts are readable by
  whoever reads the run: its container or a direct share.
- **D6.** Granting an agent access to a restricted folder shows a warning:
  whoever can run the agent reaches what it reaches.

## E. Every door, deny by default

- **E1.** The same rules hold on every channel: web UI, REST API, API keys,
  CLI, the platform MCP endpoint, A2A, OAuth-connected clients, agent file
  tools and input staging, task webhooks, stream subscriptions, triggers,
  messenger and email notifications.
- **E2.** Access is enforced where data is read (rows, files, event fan-out),
  not in each endpoint. New code that reads a governed table or path without
  the caller's access returns nothing, and a test fails.
- **E3.** When access cannot be computed (the graph is down), the request
  fails or returns nothing; it never returns everything.
- **E4.** Workspace isolation is enforced by the database, not by each query
  passing a workspace id.

## F. Lifecycle

- **F1.** Removing a person removes all their access in the workspace: role,
  direct grants, API keys, pending invitations. Invited back, they start with
  nothing.
- **F2.** Deleting an object removes its grants. Moving a folder applies the
  new parent's access. Moving a file between folders needs write on both.
- **F3.** Changing Member to Guest removes the default access and the
  workspace actions. Direct grants that a Guest may hold stay; the rest go.

## G. Oversight

- **G1.** An admin sees, for any object, who has access and through what.
- **G2.** Every grant, role change and revocation is in the audit log: who,
  to whom, on what, when.

## H. Rollout

- **H1.** After rollout nothing changes for existing workspaces: every member
  sees what they saw, every folder is open to the workspace.
- **H2.** Rollout needs no downtime, and a partly applied migration never
  opens anything.

## UX

- **UX1.** An admin invites a Guest to one folder in under a minute without
  documentation: one dialog with email, role and folders.
- **UX2.** Every object kind uses the same Access panel.
- **UX3.** A person sees why someone has access: "via folder X", "everyone in
  the workspace", "admin".

## Out of scope now

The model must take these without redesign: public and personal links
(ADR-0054), custom roles, groups, expiring grants, a Guest running an agent,
an admin page of all external shares.

## Open for the owner

1. Who may share with an outside email: any manager of the object (Notion's
   default, an admin can turn it off) or admins only.
2. Which people a Guest sees: only those on the objects shared with them, or
   the whole member list.
3. Whether a shared task shows tool steps, or only the result and artifacts.
4. Whether Guests count as paid seats.
