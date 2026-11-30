-- A workspace MCP spec could store a default for an env_schema entry marked
-- isSecret and served it back in clear text. The defaults are dropped; a value
-- that stood there may need rotating.

-- +goose Up
UPDATE public.mcp_servers s
SET env_schema = (
        SELECT json_agg(CASE WHEN json_typeof(e.elem) = 'object' AND e.elem ->> 'isSecret' = 'true' -- pragma: allowlist secret
                             THEN (e.elem::jsonb - 'default')::json ELSE e.elem END ORDER BY e.n)
        FROM json_array_elements(s.env_schema) WITH ORDINALITY AS e(elem, n)
    )
WHERE json_typeof(s.env_schema) = 'array'
  AND EXISTS (
        SELECT 1 FROM json_array_elements(s.env_schema) AS e(elem)
        WHERE json_typeof(e.elem) = 'object' AND e.elem ->> 'isSecret' = 'true' AND e.elem::jsonb ? 'default' -- pragma: allowlist secret
    );

-- +goose Down
SELECT 1;
