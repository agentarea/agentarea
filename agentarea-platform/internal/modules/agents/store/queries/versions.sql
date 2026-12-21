-- name: AgentVersionInsert :exec
INSERT INTO agent_versions (id, workspace_id, agent_id, number, spec, changes, origin, restored_from, created_by, acting_agent_id, created_at)
VALUES (@id, @workspace_id, @agent_id, @number, @spec, @changes::text[], @origin, sqlc.narg(restored_from)::int, @created_by,
    sqlc.narg(acting_agent_id)::uuid, @created_at);

-- name: AgentVersionLatest :one
SELECT number, spec FROM agent_versions
WHERE workspace_id = @workspace_id AND agent_id = @agent_id
ORDER BY number DESC LIMIT 1;

-- name: AgentVersionGet :one
SELECT number, spec, changes, origin, restored_from, created_by, acting_agent_id, created_at FROM agent_versions
WHERE workspace_id = @workspace_id AND agent_id = @agent_id AND number = @number;

-- name: AgentVersionList :many
SELECT number, changes, origin, restored_from, created_by, acting_agent_id, created_at FROM agent_versions
WHERE workspace_id = @workspace_id AND agent_id = @agent_id
ORDER BY number DESC;

-- name: AgentVersionNumber :one
SELECT COALESCE(max(number), 0)::int FROM agent_versions
WHERE workspace_id = @workspace_id AND agent_id = @agent_id;

-- name: AgentsWithSkill :many
SELECT g.id FROM agent_skills l JOIN agents g ON g.id = l.agent_id
WHERE g.workspace_id = @workspace_id AND l.skill_id = @skill_id
ORDER BY g.id FOR NO KEY UPDATE OF g;

-- name: UnpinSkill :exec
UPDATE agent_skills l SET skill_version_id = NULL
FROM agents g
WHERE g.id = l.agent_id AND g.workspace_id = @workspace_id AND l.skill_id = @skill_id AND l.skill_version_id IS NOT NULL;

-- name: PinAgentSkill :exec
UPDATE agent_skills l SET skill_version_id = sqlc.narg(skill_version_id)::uuid
FROM agents g
WHERE g.id = l.agent_id AND g.workspace_id = @workspace_id AND l.agent_id = @agent_id AND l.skill_id = @skill_id;
