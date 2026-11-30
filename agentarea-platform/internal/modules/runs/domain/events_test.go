package domain

import "testing"

func TestWebhookEventTypesAreStoredAndKnown(t *testing.T) {
	types := WebhookEventTypes()
	for _, typ := range types {
		if !KnownEventType(typ) || LiveOnly(typ) || !WebhookEventType(typ) {
			t.Errorf("%s cannot be sent to a webhook", typ)
		}
	}
	for _, typ := range []string{EventTaskCompleted, EventTaskFailed, EventTaskCancelled, EventDelegationStarted, EventDelegationCompleted, EventDelegationFailed} {
		if !WebhookEventType(typ) {
			t.Errorf("%s is not a webhook event type", typ)
		}
	}
	for _, typ := range []string{EventLLMChunk, EventToolProgress, EventLLMCompleted, EventToolResult, "nope", ""} {
		if WebhookEventType(typ) {
			t.Errorf("%s is a webhook event type", typ)
		}
	}
}
