-- A task limit (a cap rule on the tasks target) counts the tasks an agent
-- started for one value of a task metadata key. Each start is a row, written
-- with the task it counts; the delegation's execution id keeps a retried start
-- from counting twice.

-- +goose Up
CREATE TABLE public.task_quota_uses (
    workspace_id character varying(255) NOT NULL,
    rule_id uuid NOT NULL,
    owner character varying(255) NOT NULL,
    execution_id character varying(255) NOT NULL,
    task_id uuid NOT NULL,
    created_at timestamp with time zone NOT NULL,
    CONSTRAINT pk_task_quota_uses PRIMARY KEY (rule_id, execution_id)
);
CREATE INDEX ix_task_quota_uses_owner ON public.task_quota_uses (workspace_id, rule_id, owner, created_at);

-- +goose Down
DROP TABLE public.task_quota_uses;
