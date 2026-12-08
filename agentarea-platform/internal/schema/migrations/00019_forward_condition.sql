-- A forward may carry a condition, LLM or rule, that an event must meet before it is copied
-- into the forward's outputs: a decision model sorts a stream into another.

-- +goose Up
ALTER TABLE public.stream_subscriptions ADD COLUMN condition json;
ALTER TABLE public.stream_subscriptions ADD CONSTRAINT ck_stream_subscriptions_condition
    CHECK (condition IS NULL OR kind = 'forward');

-- +goose Down
ALTER TABLE public.stream_subscriptions DROP CONSTRAINT ck_stream_subscriptions_condition;
ALTER TABLE public.stream_subscriptions DROP COLUMN condition;
