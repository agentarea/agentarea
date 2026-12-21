-- Every save of an agent is a version: the whole of what a run acts on, never changed after.
-- The agents row stays what runs read and holds the newest version. Name, description, policies,
-- triggers and channels are not part of a version, so going back to one restores no right.
-- tasks.agent_version is the number of the version the task last started on.
-- agent_skills.skill_version_id holds an agent at an earlier version of a skill after it went back
-- to one; null follows the skill, and the skill's next version clears it.

-- +goose Up
SET LOCAL lock_timeout = '5s';

CREATE TABLE public.agent_versions (
    id uuid PRIMARY KEY,
    workspace_id character varying(255) NOT NULL,
    agent_id uuid NOT NULL REFERENCES public.agents(id) ON DELETE CASCADE,
    number integer NOT NULL,
    spec jsonb NOT NULL,
    changes text[] DEFAULT '{}'::text[] NOT NULL,
    origin character varying(16) NOT NULL,
    restored_from integer,
    created_by character varying(255) NOT NULL,
    acting_agent_id uuid,
    created_at timestamp with time zone NOT NULL,
    CONSTRAINT uq_agent_versions_agent_number UNIQUE (agent_id, number),
    CONSTRAINT ck_agent_versions_origin CHECK (origin = ANY (ARRAY['create'::character varying, 'edit'::character varying, 'skill'::character varying, 'restore'::character varying, 'migration'::character varying]))
);
CREATE INDEX ix_agent_versions_workspace_id ON public.agent_versions (workspace_id);

INSERT INTO public.agent_versions (id, workspace_id, agent_id, number, spec, origin, created_by, created_at)
SELECT gen_random_uuid(), a.workspace_id, a.id, 1,
    jsonb_build_object(
        'instruction', a.instruction, 'model_id', a.model_id, 'client_id', a.client_id, 'agent_type', a.agent_type,
        'planning', a.planning, 'a2ui_enabled', a.a2ui_enabled, 'reasoning_effort', a.reasoning_effort,
        'reasoning_max_tokens', a.reasoning_max_tokens, 'answer_check', a.answer_check::jsonb,
        'tools', CASE WHEN jsonb_typeof(a.tools::jsonb) = 'array' THEN a.tools::jsonb ELSE '[]'::jsonb END,
        'skills', COALESCE((
            SELECT jsonb_agg(jsonb_build_object('id', s.id, 'name', s.name, 'version_id', (
                SELECT v.id FROM public.skill_versions v WHERE v.skill_id = s.id ORDER BY v.created_at DESC, v.id DESC LIMIT 1
            )) ORDER BY s.id)
            FROM public.agent_skills l JOIN public.skills s ON s.id = l.skill_id
            WHERE l.agent_id = a.id AND s.workspace_id = a.workspace_id), '[]'::jsonb),
        'approvals', COALESCE((
            SELECT jsonb_agg(DISTINCT p.target) FROM public.policies p
            WHERE p.workspace_id = a.workspace_id AND p.subject_type = 'agent' AND p.subject_id = a.id::text
              AND p.effect = 'approval' AND p.enabled), '[]'::jsonb)),
    'migration', a.created_by, now()
FROM public.agents a;

-- Last, so tasks is locked for a moment and not for the whole backfill.
ALTER TABLE public.agent_skills ADD COLUMN skill_version_id uuid REFERENCES public.skill_versions(id) ON DELETE SET NULL;
ALTER TABLE public.tasks ADD COLUMN agent_version integer;

-- +goose Down
SET LOCAL lock_timeout = '5s';
ALTER TABLE public.tasks DROP COLUMN agent_version;
ALTER TABLE public.agent_skills DROP COLUMN skill_version_id;
DROP TABLE public.agent_versions;
