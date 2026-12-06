-- The baseline agent-loop ceilings rise from 100 model turns, 10 tool calls a
-- turn and 1000 in all to 300, 50 and 3000. A run that fetches a chat's files
-- asked for 61 calls in one turn, was refused every one, and spent ten turns
-- asking in tens. Rows still holding the untouched default take the new
-- values, the platform's included; a cap someone changed stays as it is.

-- +goose Up
UPDATE public.policies
SET params = '{"max_model_turns": 300, "max_tool_calls_total": 3000, "max_tool_calls_per_turn": 50}'::jsonb, updated_at = now()
WHERE subject_type = 'workspace' AND target = 'execution' AND effect = 'cap'
  AND params = '{"max_model_turns": 100, "max_tool_calls_total": 1000, "max_tool_calls_per_turn": 10}'::jsonb;

-- +goose Down
UPDATE public.policies
SET params = '{"max_model_turns": 100, "max_tool_calls_total": 1000, "max_tool_calls_per_turn": 10}'::jsonb, updated_at = now()
WHERE subject_type = 'workspace' AND target = 'execution' AND effect = 'cap'
  AND params = '{"max_model_turns": 300, "max_tool_calls_total": 3000, "max_tool_calls_per_turn": 50}'::jsonb;
