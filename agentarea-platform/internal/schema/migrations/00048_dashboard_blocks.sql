-- The dashboard's own blocks became tiles a person places like any other: once they have arranged
-- their dashboard it shows what they placed and nothing else. Whoever already pinned something there
-- was seeing the blocks below it, so they are placed for them.

-- +goose Up
SET LOCAL lock_timeout = '5s';
INSERT INTO public.sidebar_pins (workspace_id, user_id, place, kind, ref, "position", created_at)
SELECT p.workspace_id, p.user_id, 'dashboard', 'block', b.ref, p.last + b.n, now() AT TIME ZONE 'utc'
FROM (
    SELECT workspace_id, user_id, max("position") AS last FROM public.sidebar_pins
    GROUP BY workspace_id, user_id HAVING bool_or(place = 'dashboard')
) p
CROSS JOIN (VALUES (1, 'attention/medium'), (2, 'spend/medium'), (3, 'agents/medium'), (4, 'schedule/medium')) b (n, ref);

-- +goose Down
DELETE FROM public.sidebar_pins WHERE kind IN ('block', 'tile');
DELETE FROM public.workspace_pins WHERE kind IN ('block', 'tile');
