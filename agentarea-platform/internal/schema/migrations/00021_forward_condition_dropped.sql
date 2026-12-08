-- A forward copies without a model again (ADR-0037): an LLM gate on a stream's events is a
-- trigger's conditions, which a bundle automation now carries.

-- +goose Up
ALTER TABLE public.stream_subscriptions DROP CONSTRAINT ck_stream_subscriptions_condition;
ALTER TABLE public.stream_subscriptions DROP COLUMN condition;

-- +goose Down
ALTER TABLE public.stream_subscriptions ADD COLUMN condition json;
ALTER TABLE public.stream_subscriptions ADD CONSTRAINT ck_stream_subscriptions_condition
    CHECK (condition IS NULL OR kind = 'forward');
