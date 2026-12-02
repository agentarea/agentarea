-- The baseline per-call output cap drops from 100000 to 32000 tokens. A
-- provider that reserves credit against max_tokens (OpenRouter) refused calls
-- on a key with money left. Workspace rows still holding the untouched default
-- take the new value; a cap someone changed stays as it is.

-- +goose Up
UPDATE public.policies
SET params = jsonb_set(params, '{max_tokens_per_call}', '32000'::jsonb), updated_at = now()
WHERE subject_type = 'workspace' AND target = 'tokens' AND effect = 'cap'
  AND params -> 'max_tokens_per_call' = '100000'::jsonb
  AND params -> 'max_tokens' = '20000000'::jsonb;

-- +goose Down
UPDATE public.policies
SET params = jsonb_set(params, '{max_tokens_per_call}', '100000'::jsonb), updated_at = now()
WHERE subject_type = 'workspace' AND target = 'tokens' AND effect = 'cap'
  AND params -> 'max_tokens_per_call' = '32000'::jsonb
  AND params -> 'max_tokens' = '20000000'::jsonb;
