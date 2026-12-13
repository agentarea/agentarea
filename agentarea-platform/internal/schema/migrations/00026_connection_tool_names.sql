-- A connection's tool has one policy name whatever the connection's kind:
-- tool:conn:<connection>:<tool> replaces tool:mcp:… and tool:openapi:…
-- (ADR-0071: one target for one entity). Stored rules and live approvals are
-- renamed; no old name is kept.

-- +goose Up
SET LOCAL lock_timeout = '5s';

UPDATE public.policies
SET target = regexp_replace(target, '^tool:(mcp|openapi):', 'tool:conn:')
WHERE target ~ '^tool:(mcp|openapi):[^:]+:';

UPDATE public.tool_call_approvals
SET policy_name = regexp_replace(policy_name, '^(tool:)?(mcp|openapi):', '\1conn:')
WHERE status IN ('pending', 'approved') AND policy_name ~ '^(tool:)?(mcp|openapi):[^:]+:';

-- +goose Down
SET LOCAL lock_timeout = '5s';

-- A target names its connection by id or, for an MCP server, by name: an id
-- takes its connection's kind back, a name is an MCP server's.
UPDATE public.policies p
SET target = 'tool:' || coalesce((SELECT c.kind FROM public.connections c
        WHERE c.id::text = split_part(substr(p.target, length('tool:conn:') + 1), ':', 1)), 'mcp')
    || ':' || substr(p.target, length('tool:conn:') + 1)
WHERE p.target LIKE 'tool:conn:%:%';

UPDATE public.tool_call_approvals a
SET policy_name = regexp_replace(a.policy_name, '^(tool:)?conn:', '\1' || coalesce((SELECT c.kind FROM public.connections c
        WHERE c.id::text = split_part(regexp_replace(a.policy_name, '^(tool:)?conn:', ''), ':', 1)), 'mcp') || ':')
WHERE a.status IN ('pending', 'approved') AND a.policy_name ~ '^(tool:)?conn:[^:]+:';
