---
title: The file model
type: concept
description: "An agent sees three file surfaces — the organization's context store, its own task workspace."
prerequisites:
  - /concepts/sandbox/sessions
related:
  - /concepts/sandbox/why-a-sandbox
  - /concepts/execution/artifacts
  - /concepts/sandbox/isolation
  - /concepts/governance/authorization-basics
last_updated: 2026-12-31
---

An agent reads and writes files across three surfaces, and they are not
interchangeable. One holds the organization's durable knowledge and the agent
changes it only by saving a file on purpose. One is the agent's own deliverable surface, scoped to its task. One
is the disk inside the sandbox, which disappears when the sandbox does.

Keeping them distinct is what stops an agent from overwriting curated
organizational content as a side effect of doing its work, and what stops one
task from reading another's files.

## The problem

"The agent needs files" hides three different requirements that pull in opposite
directions.

The agent needs **context it did not produce** — documentation, policies,
reference material that belongs to the organization and outlives any task. That
content is curated. An agent that can write to it can corrupt it, and a bad edit
made by a model at 3am is discovered weeks later by someone reading the wrong
version of a policy.

The agent needs **somewhere to put results** that a user can retrieve after the
task ends. That has to be durable and it has to be attributable to the task that
produced it.

The agent needs **a working disk** — somewhere to check out a repository, install
dependencies, and write intermediate files. That is high-churn, large, and
worthless once the work is done.

Collapsing these into one store fails in a specific way. If the shell tool and
the file tool write to different places, code the agent saves is invisible to the
commands it runs, and the task stalls — the agent writes `script.py`, runs
`python script.py`, and gets "file not found". This is not hypothetical; it is
the failure the current design was built to fix.

## How AgentArea approaches it

Three surfaces, described in the code as tiers.

| Surface | Scope | Agent may | Survives the task |
|---|---|---|---|
| Organization context store | Workspace | Read; save a task file into it | Yes |
| Task workspace | Workspace + task | Read and write | Yes |
| Sandbox filesystem | The task's pod | Read and write | No |

**The organization context store changes only by an explicit save.** It holds
the workspace's files, projects included (`projects/<project_id>/…`). The
`agentarea/context` toolset lists and reads them, and `save_org_files` copies
files of the task into them, server-side and of any size. The shell and the file
tools never write there, so nothing reaches the store as a side effect of work.
A save creates a new path, and replaces an existing file only when the agent
passes the version it was given (`base_version`): a file that a person or another
task changed since is refused, not overwritten. Each save is recorded with the
agent, the task and the user the run acts for, and the tool's policy can allow
it, ask for approval or deny it.

### Which files an agent reaches

An agent with `agentarea/context` reaches every file of the workspace until
somebody lists the ones it needs: in the agent's settings under **Company
files**, or as [`files` in a bundle](/guides/agents/deploy-from-a-folder). Each
entry is a file or a folder, to read or to change. A listing shows the agent only
what it may read, and a file it may not read is refused in the same words as one
that does not exist.

The grants are relations in the authorization graph, asked at each list, read and
save, so a change in the settings holds from the agent's next call. A grant is
for a path: a folder's covers what is put there later, and a file moved elsewhere
leaves its grant behind. Nobody gives an agent more than they hold: a person has
to read the workspace, and an agent that creates agents passes on only its own
files. The audit trail records each grant and withdrawal as `agent.files`.

**The task workspace holds one object per file, scoped by both workspace and
task.** Every key starts with the workspace ID and task ID:

```text
workspaces/<workspace_id>/tasks/<task_id>/files/<path>
workspaces/<workspace_id>/tasks/<task_id>/skill-refs/<dir>.json
workspaces/<workspace_id>/tasks/<task_id>/objects/<sha256>
```

A file is written whole at `files/<path>`, with its SHA-256 in object metadata
and sent as the S3 checksum, so the object store rejects a body corrupted in
transit. Writing the same path again replaces the object. There is no manifest,
no pointer and no conditional request: nothing in the task workspace uses
`If-Match` or `If-None-Match`, so any S3-compatible store works.

Every read is verified. `read_file`, the download endpoints and the sandbox all
check the body's size and SHA-256 against the recorded digest, and a file with
no recorded digest is refused rather than served unverified.

Quotas are counted from the stored files at write time: 10,000 files, 256 MiB
per file and 2 GiB in total per task. A write that would cross one is refused.

**Activated skills are references, not copies.** Activating a skill writes
`skill-refs/<dir>.json`, which names the skill's immutable, content-addressed
package under `skills/` and lists each file's path, size and SHA-256, pinned to
the version that was activated. The task sees the package at
`inputs/skills/<dir>/`, and `read_file`, download URLs and sandbox hydration
resolve every path there through the reference to the package object. Nothing
is ever written under `inputs/skills`; a write there is refused. A reference
whose package lies outside `skills/` is rejected when it is read.

**Project files are mirrored, not appended.** Importing a project into
`inputs/project` copies the files that changed, removes the files deleted from
the project, and does not re-read a source object whose ETag the last import
already saw.

**Execution output stays content-addressed.** A command's stdout and stderr
are kept at `objects/<sha256>` under the task and referenced from the execution
result. A reference is checked against the one key the task is allowed to
touch, `objects/<that same hash>` under its own prefix, before it is read or a
transfer URL is signed. A reference that points elsewhere is rejected with
"workspace object is outside the authorized task prefix", so cross-task reads
fail at the control plane rather than at the storage layer.

Paths are normalized before use: absolute paths, backslashes, `..` traversal, and
paths that are not already in canonical form are all refused rather than cleaned
up. Rejecting rather than normalizing means a path that looks odd never silently
becomes a different, valid path.

**The sandbox filesystem is what the shell sees.** The file tool writes through
the control plane's `/sandbox/files` endpoint to the pod's `/workspace`, which is
the same filesystem bash runs against. That is what keeps the file tool and the
shell tool coherent.

### Writes go to two places

A file the agent saves is written to the sandbox disk and then written through to
the durable task workspace. Reads come from the sandbox disk, because that is the
live state the shell is also changing.

The write-through leg fails loudly. If the durable write fails, the tool raises
rather than reporting success, on the reasoning that a deliverable the user
cannot reach is a silent loss.

Reads fall back to the durable workspace when the sandbox returns 404. That
covers task inputs which are materialized onto the sandbox disk lazily: the agent
can read an input file whether or not a shell command has run yet.

### How a sandbox gets its inputs

A sandbox's `inputs/` is the task files under `inputs/` plus every file of each
activated skill's package. Its revision is the SHA-256 of two listings — the
task files under `files/inputs/` and the skill references — by path, size and
ETag, so it changes exactly when an input or a skill reference does, and
computing it reads no file.

A new sandbox gets every input. A live sandbox at an older revision gets only
what was added or changed since, diffed against the inputs recorded for its
revision at `input-views/<revision>.json`, which is written after a hydration
succeeds. Each file is downloaded with a short-lived presigned GET, and the
sandbox checks the size and SHA-256 of every body before it lands on disk.
Signed URLs are generated at hydration time and never stored.

### Concurrent writes: the last one per path wins

Each write replaces one object at its own key, so no write needs a lock or a
lease. Two writers of different paths never interfere. Two writers of the same
path both succeed, and the later write is the file. This is deliberate: within
a task, one agent works on its files, and a lock around every write would cost
more than the race it prevents.

## Why not one shared filesystem for everything

A single mounted volume that all tasks and the org store share is the smallest
possible design. No object store, no write-through, and the shell and file
tools are trivially coherent because there is only one disk.

It gives up the two properties that matter most here. Task isolation disappears —
any task can read and overwrite any other task's files, and the "outside the
authorized task prefix" check has nothing to enforce, because there are no
prefixes. And the org store becomes writable by anything that can write a file,
so an agent can corrupt curated content by accident.

It also does not survive the sandbox being ephemeral. The whole point of
reclaiming pods is that their disks go away, and a design whose durability story
is "the volume is still there" cannot reclaim anything.

## Why not make the org store writable by agents

Agents accumulate useful knowledge, and letting them write it back is how a
system gets better over time. The argument for it is real.

The platform's position is that writing to shared organizational memory is a
different act from doing a task, and should be a different, explicit capability
rather than an ambient side effect of having file tools. An agent with ambient
write access to org context can be steered into corrupting it by the same prompt
injection that would otherwise only have cost one task. Because the org store is
what every future task reads, a bad write there is persistent and affects work
that has nothing to do with the compromised task.

So the write is one tool, `save_org_files`, that a policy can gate, that refuses
to overwrite a file changed since the agent saw it, and that records who saved
what. The shell and the file tools still cannot reach the store.

A save does not wait for a person. What makes it safe is that it can be undone:
the version a save replaces is kept, the file's history shows who changed it,
when and the reason they gave, and any member who may edit the file can bring
the earlier version back. Bringing one back is itself a change in the history,
so it can be undone too. A person's own edits within ten minutes count as one
change.

## Limits

**There is no per-user file surface.** Scoping is by workspace and by task. Two
users working in the same workspace read the same organization context, and there
is no `{user_id}` prefix in the workspace repository's key layout. A per-user
memory surface is not part of the current model.

**File grants bound the `agentarea/context` toolset, not every way in.** A task
started in a project gets a copy of that project's files, whatever its agent was
granted. A Codex or Claude Code agent whose client carries the
`workspace_files` toolset reads the workspace's files through it. To keep a file
from an agent, keep the agent out of the file's project and that toolset off its
client.

**When the sandbox file API is unavailable, writes become durable-only and the
shell cannot see them.** If the control plane returns 503 — for example on a
backend with no per-task file routing — the file tool writes only to the durable
task workspace and reports success. The file is retrievable by the user but is
not on the disk bash runs against, which reproduces exactly the invisibility
problem the write-through design exists to prevent. The agent gets no signal that
this happened.

**Nothing written only by a shell command is durable.** Write-through applies to
the file tool. A file created by `bash` and never collected as an artifact lives
on the sandbox disk and is deleted with the pod. See
[sessions](/concepts/sandbox/sessions) for when that happens.

**Concurrent writes to one path are not detected.** The later write replaces
the earlier one without an error. The file quotas are counted from a listing
taken before the write, so concurrent writes can also take a task past its
file-count or total-size limit.

**Within a task, there is no separation between surfaces on disk.** The sandbox
filesystem is one namespace. Task inputs, agent-authored files, and intermediate
build output share it, and the prefix guarantees described above apply to the
durable store, not to paths inside the pod.

**The path checks are not shared between the two tools.** The org context toolset
applies its own simpler check for absolute paths, backslashes, and `..`
components, separate from the workspace repository's normalization. They agree
today on what they reject, but they are separate implementations rather than one
enforcement point.

## Related

<Columns cols={2}>
  <Card title="Sessions" icon="box" href="/concepts/sandbox/sessions">
    When the sandbox disk disappears
  </Card>
  <Card title="Artifacts" icon="diagram-project" href="/concepts/execution/artifacts">
    How task output is collected and served
  </Card>
  <Card title="Isolation" icon="box" href="/concepts/sandbox/isolation">
    The boundary around the filesystem
  </Card>
  <Card title="Authorization basics" icon="scale-balanced" href="/concepts/governance/authorization-basics">
    How workspace scoping is enforced elsewhere
  </Card>
</Columns>
