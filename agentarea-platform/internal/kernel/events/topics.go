package events

import (
	"hash/crc32"
	"strconv"
	"time"

	"github.com/google/uuid"
)

// Logical topic and channel names (broker/topics.py); the broker adapter puts
// the namespace in front. They are a contract with the Python backend and
// the event service.
const (
	StreamEvents   = "streams.events"
	StreamsIngest  = "streams.ingest"
	TaskEvents     = "tasks.events"
	TaskLive       = "tasks.live"
	StreamsLive    = "streams.live"
	DomainEvents   = "domain.events"
	ExternalEvents = "streams.external"

	RouterGroup         = "router"
	EventsViewGroup     = "events-view"
	DeliveryGroup       = "delivery"
	PlatformGroup       = "platform"
	TriggerOutcomeGroup = "trigger-outcomes"
	MonitorsGroup       = "monitors"
	// FailureMailGroup mails whoever set up a trigger that fails or a source at its limit.
	FailureMailGroup = "failure-mail"
	IngestGroup      = "ingest"
	// SandboxesGroup is the sandbox manager reading when a task no longer needs its sandbox.
	SandboxesGroup = "sandboxes"
)

// Domain events of a trigger's run of failures: its first failure after a success, and its
// switching off at the threshold.
const (
	TriggerFailing      = "trigger.failing"
	TriggerAutoDisabled = "trigger.auto_disabled"
)

// Domain events of a stream source's daily event limit: nearly used, and used up.
const (
	SourceQuotaNear    = "stream_source.quota_near"
	SourceQuotaReached = "stream_source.quota_reached"
)

// BusRetention is how long a topic keeps an entry some group has yet to acknowledge;
// HandledRetention how long it keeps one every group is done with, for readers without a group
// (Tail); DeadLetterRetention how long dead letters wait for an operator.
const (
	BusRetention        = 72 * time.Hour
	HandledRetention    = time.Hour
	DeadLetterRetention = 14 * 24 * time.Hour
)

// Dead-letter fields: why a message failed, and the topic it came from.
const (
	DeadLetterReasonField = "fatal_reason"
	DeadLetterSourceField = "source_topic"
	// DeadLetterGroupField names the group a message dead-lettered from; a replay targets that group only
	// through TargetGroupField, which every other group acknowledges without processing.
	DeadLetterGroupField = "source_group"
	TargetGroupField     = "target_group"
)

// StreamEventsPartition carries every event of one stream, so its order holds.
func StreamEventsPartition(streamID uuid.UUID, partitions int) string {
	return StreamEvents + "." + strconv.FormatUint(uint64(crc32.ChecksumIEEE(streamID[:]))%uint64(partitions), 10)
}

// StreamEventsPartitions is every partition of the stream-events topic.
func StreamEventsPartitions(partitions int) []string {
	out := make([]string, partitions)
	for n := range partitions {
		out[n] = StreamEvents + "." + strconv.Itoa(n)
	}
	return out
}

// DeadLetterTopic is where group's failures on topic go.
func DeadLetterTopic(topic, group string) string { return topic + "." + group + ".dlq" }

// TaskLiveChannel is the pub/sub channel of a task's live-only signals.
func TaskLiveChannel(taskID string) string { return TaskLive + "." + taskID }

// StreamsLiveChannel is the pub/sub channel of a workspace's events-page notices.
func StreamsLiveChannel(workspaceID string) string { return StreamsLive + "." + workspaceID }

// DomainEventsTopic is where the outbox relay publishes an event type.
func DomainEventsTopic(eventType string) string { return DomainEvents + "." + eventType }

// ExternalRetryTopic is where a webhook delivery waits for its attempt-th retry.
func ExternalRetryTopic(attempt int) string {
	return ExternalEvents + ".retry." + strconv.Itoa(attempt)
}
