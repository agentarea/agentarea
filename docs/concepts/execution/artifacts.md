---
title: Artifacts
type: concept
description: "How files an agent produces become durable — one verified object per artifact, keyed by path and digest."
prerequisites:
  - /concepts/execution/tasks
related:
  - /concepts/execution/events
  - /concepts/execution/durable-execution
  - /concepts/sandbox/the-file-model
last_updated: 2026-11-30
---

An artifact is a file the task produced that outlives the sandbox that produced
it. Artifacts live in S3-compatible object storage, one object per artifact,
identified by the path the agent wrote and the SHA-256 of the contents.

## The problem

An agent writes `report.pdf` in a container that will be destroyed. Three things
have to be true afterwards, and none of them is free.

The bytes must still exist and must be the bytes the agent wrote — not a
truncated copy, not a later overwrite by a second execution. The file must still
be reachable by the name a human recognizes, because nobody asks for
`a3f5b9...`. And the download must go through the platform's authorization, so
that "list this task's files" cannot become "list this bucket".

Getting any one of these wrong produces a specific failure: a deliverable the
user cannot reach, a deliverable that is silently the wrong version, or a
storage URL that leaks past workspace scoping.

## How AgentArea approaches it

Three stores exist, and they are not the same thing.

**`ArtifactService`** is a workspace-scoped object store keyed by path:
`workspaces/{workspace_id}/{path}`. Callers pass the plain path and the service
prepends the workspace prefix, so a cross-tenant read requires passing a
different `workspace_id`. Writes record a `sha256` in user metadata and set the
S3-native `ChecksumSHA256`. This backs project files and general workspace
storage.

**Task files** are the files a task works with: its inputs, attachments, long
tool outputs and anything the agent saved with the file tool. The
[file model](/concepts/sandbox/the-file-model) describes them.

**Published artifacts** are what the task delivers. They are separate from the
task files, and everything below describes them.

### One object per artifact

An artifact is stored at

```text
workspaces/{workspace_id}/tasks/{task_id}/artifacts/{artifact_id}/{name}
```

`artifact_id` is `art_` followed by 32 hex characters of the SHA-256 of the
source path and the content digest. The same file at the same path always gets
the same ID, so publishing it again is a no-op: the repository sees the
artifact already stored, checks its size and recorded digest, and returns it.
The same path with different content is a different artifact.

The body is written with a `sha256` in object metadata and the S3
`ChecksumSHA256`, so the object store refuses a body corrupted in transit. The
source path is kept in metadata as well, and every list and read re-derives
the ID from path and digest and refuses an object whose key disagrees.

An S3 object appears whole or not at all. A listed artifact is therefore a
complete one; there is no half-published state to filter out.

### How artifacts get produced

Two paths publish, and both go through the same repository:

- **From the live sandbox at completion.** Before a task completes, every path
  it declared as a deliverable is published, together with every file it
  delivers by placement: a non-hidden file at the top of the working directory
  (`report.pdf`) or any file under `outputs/`. Other folders — downloads, a
  cloned repository, `inputs/` — stay task files. The sandbox manager reads
  each file from the live sandbox, spools it to a temporary file while hashing
  it, and refuses a body whose length differs from the size it was told.
- **From a machine.** A file a harness turn produced on a workspace machine
  is uploaded with the machine's key as the task's artifact at a path, through
  the same publication call.

### What format an artifact is in

An artifact's `content_type` comes from its file extension unless the agent
says otherwise. When the extension does not tell the format — a `.json` file
written to a schema an application knows, say — the agent names the media type
in the `completion` call:

```json
{
  "result": "The estimate is ready.",
  "media_types": [
    {"path": "outputs/estimate.json", "media_type": "application/vnd.example.estimate+json"}
  ]
}
```

A path listed in `media_types` is delivered, as if it were also in
`artifacts`. The type must be a `type/subtype`, parameters allowed; anything
else refuses the completion and the agent calls it again. The artifact keeps
its ID: the type is a label on the stored object, not part of its identity, so
a file published earlier with the type its extension gave is relabelled with
the declared one. A file the sandbox no longer holds cannot be relabelled:
declaring a different type for it fails validation with
`media_type_not_applied`, and the agent drops the type or the path.

A declaration belongs to the path, for the rest of the task. A file published
later at that path without a type — changed by the same agent in a later turn,
by the parent of the subtask that declared it, or uploaded by a machine — is
published with the type last declared for the path, so a new version never
falls back to what the extension says while an older one keeps the declared
type. Only a declaration carries over: a type that came from the extension is
never inherited, and a new declaration replaces the old one from then on. A
subtask publishes into the task it works for, so the type it declares is the
type that task's artifact has. A machine's upload declares nothing; its file
takes the path's declared type, or the extension's.

An application that shows a task's results reads `content_type` from the
artifact list and picks its view by it, rather than by the folder a file sits in
or by opening the file to guess. The download always goes out as an attachment
with `nosniff`, so a declared type changes how an application presents the
file, never how a browser runs it.

### Quota is counted from what is stored

Before a new artifact is written, the repository lists the task's artifacts
and adds their sizes. A publication that would exceed the count or the total
bytes is refused with `artifact_quota_exceeded`. There is no separate counter
to update, so there is nothing that can drift from the bucket.

### How artifacts get retrieved

```http
GET /v1/workspaces/{workspace}/agents/{agent_id}/tasks/{task_id}/artifacts
GET /v1/workspaces/{workspace}/agents/{agent_id}/tasks/{task_id}/artifacts/files/{artifact_id}
```

The list endpoint returns each artifact's `id`, `path`, `name`, `size`,
`content_type`, `sha256`, `created_at` and an AgentArea `download_url`, newest
first — not an object-store URL. Every published version of a path is listed;
the current one is the first item with that `path`. The download endpoint verifies the task
belongs to the agent and the caller's workspace, then streams the object
through the API.

The stream is verified as it is read. Identity and metadata are checked before
the first byte; size and SHA-256 are checked when the reader reaches the end,
and a mismatch fails the read there.

### The completion gate

The artifact validator that gates task completion is deliberately narrow. It
returns identity-only evidence — path, validator, `sha256`, `size` — and issues
with stable codes. It answers "was this file published and is this its digest",
not "is this a valid PDF". Deciding whether the content is *right* belongs to
the task's own success criteria, not to the storage layer.

## Why not address artifacts only by digest

A pure content-addressed store has no names. `9f86d0...` is not something a
user can find in a list. Deriving the ID from path and digest keeps both: the
artifact carries the name the agent gave it, and a given ID can only ever hold
one body.

## Why not one mutable object per path

Writing `artifacts/report.md` and letting the newest write win would make a
download of "the report" return whichever publication finished last, with no
error. Keying by path and digest turns two different reports into two
artifacts, each verifiable on its own, and makes a retried publication of the
same bytes idempotent rather than a second write.

## Why not hand out presigned download URLs

A presigned URL is a bearer token for an object-store key. It leaks the bucket
layout, bypasses AgentArea's workspace check and audit trail, and cannot be
revoked before expiry. Streaming through the API costs bandwidth through the
platform and buys authorization, audit, and a stable URL that survives a storage
migration. Presigned URLs are still used inside the platform — a sandbox
downloads its inputs with presigned GETs and verifies each body against its
recorded digest.

## Limits

- **The quota is not atomic.** It is counted from a listing taken before the
  write. Two publications for the same task that run at once can both pass the
  count limit, and the task ends with one more artifact than the limit allows.
- **Caps are hard, and there are three.** Per artifact, count per task, and
  total bytes per task, from `AGENTAREA_SANDBOX_MAX_FILE_SIZE`,
  `AGENTAREA_SANDBOX_MAX_FILES` and `AGENTAREA_SANDBOX_MAX_TOTAL_SIZE` (chart
  defaults: 1 GiB, 10,000, 2 GiB). An over-quota publication is refused, not
  truncated.
- **Publication needs the live sandbox.** A deliverable is read from the
  sandbox at completion. If the sandbox has already been reclaimed, only a file
  published earlier counts; anything else fails the gate as `artifact_missing`.
- **A republished path keeps both versions.** Changed content at the same path
  is a new artifact; the earlier one stays listed and counts toward the quota.
  The list has no "current version" flag: a reader takes the first item per
  `path`. A file changed back to content it had before is the earlier artifact
  again and keeps that artifact's `created_at`, so it is not listed first.
- **Verification of a download finishes at the last byte.** A corrupted body
  fails at the end of the stream, after the client has received the bytes
  before it. A client must treat a stream that ends in an error as failed.
- **Provenance is best-effort.** A task-file write records an artifact event; if
  that event write fails it is logged and the file operation still succeeds, so
  the audit trail can be incomplete where storage succeeded.

## Related

<Columns cols={2}>
  <Card title="Tasks" icon="diagram-project" href="/concepts/execution/tasks">
    The completion gate that validates these
  </Card>
  <Card title="Events" icon="diagram-project" href="/concepts/execution/events">
    `artifact.created` and `artifact.updated` parts
  </Card>
</Columns>
