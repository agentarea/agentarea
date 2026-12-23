-- tools_call is two tools: tools_call_read runs a connector's read-only tools, tools_call the rest.
-- A client that had call turned off could call neither, so it keeps both off.

-- +goose Up
UPDATE public.client_platform_toolsets
SET disabled_methods = (disabled_methods::jsonb || '["call_read"]')::json
WHERE toolset IN ('agentarea/tools', 'tools')
  AND json_typeof(disabled_methods) = 'array'
  AND disabled_methods::jsonb @> '["call"]'
  AND NOT disabled_methods::jsonb @> '["call_read"]';

-- +goose Down
UPDATE public.client_platform_toolsets
SET disabled_methods = (disabled_methods::jsonb - 'call_read')::json
WHERE toolset IN ('agentarea/tools', 'tools')
  AND json_typeof(disabled_methods) = 'array'
  AND disabled_methods::jsonb @> '["call_read"]';
