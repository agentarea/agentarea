-- The workspace's own assistant carries every platform toolset it was created with; it gets the new
-- agentarea/apps too, as a new version. Its id is a UUIDv5, which SQL cannot compute here, so it is
-- found by the description it was created with; one whose connections toolset was removed is left as it is.

-- +goose Up
SET LOCAL lock_timeout = '5s';

CREATE TEMP TABLE assistants_44 ON COMMIT DROP AS
SELECT a.id, (a.tools::jsonb || '[{"name": "agentarea/apps", "type": "code"}]'::jsonb) AS tools
FROM public.agents a
WHERE a.name = 'AgentArea'
  AND a.description = 'The workspace''s own assistant: it works with agents, tasks, connections, skills, triggers and files on this platform.'
  AND json_typeof(a.tools) = 'array'
  AND a.tools::jsonb @> '[{"name": "agentarea/connections"}]'
  AND NOT a.tools::jsonb @> '[{"name": "agentarea/apps"}]';

UPDATE public.agents a SET tools = t.tools::json FROM assistants_44 t WHERE t.id = a.id;

INSERT INTO public.agent_versions (id, workspace_id, agent_id, number, spec, changes, origin, created_by, created_at)
SELECT gen_random_uuid(), v.workspace_id, v.agent_id, v.number + 1, jsonb_set(v.spec, '{tools}', t.tools), '{tools}', 'migration', v.created_by, now()
FROM assistants_44 t
JOIN LATERAL (SELECT * FROM public.agent_versions v WHERE v.agent_id = t.id ORDER BY v.number DESC LIMIT 1) v ON true;

-- +goose Down
SELECT 1;
