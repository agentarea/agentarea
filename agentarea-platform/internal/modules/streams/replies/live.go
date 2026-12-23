package replies

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
)

const (
	liveStateTTL = time.Hour
	liveLockTTL  = 30 * time.Second
	liveLockWait = 20 * time.Second
)

// errLiveGone is a chat's answer to an edit of a message that is no more: deleted, or past its
// edit window.
var errLiveGone = errors.New("the live message is gone")

// liveChat is how one chat shows a live message: post it once, then edit it. The live message
// decides what the message says; the chat only carries it.
type liveChat interface {
	// post sends text as a new message and answers its id.
	post(ctx context.Context, text string) (string, error)
	// edit replaces the text of message id; errLiveGone when that message is no more.
	edit(ctx context.Context, id, text string) error
	// fit cuts text to what one message of the chat holds.
	fit(text string) string
	// footer is what stands under a message that sends the reader to the task: a failure, or a
	// question that waits for a person. "" for nothing.
	footer(ctx context.Context) (string, error)
	// finished runs once the answer of a turn is shown.
	finished(ctx context.Context) error
}

// lasting is whether an event's line stays in the message until the turn ends. A concise chat
// keeps what waits for a person, and shows one line of progress that the next one replaces.
func lasting(s Send) bool {
	if s.Target.Presentation != Concise {
		return true
	}
	switch CanonicalType(s.Event.Type) {
	case "approval.requested", "approval.decided", "input.request", "input.response":
		return true
	}
	return false
}

// alreadySaid is whether the agent put in words what this call does: the turn that made it said so.
func alreadySaid(s Send, turn string) bool {
	switch CanonicalType(s.Event.Type) {
	case "tool.call", "delegation.started":
		return turn != "" && turn == turnOf(s)
	}
	return false
}

// askingAfter is whether the message holds a question to a person after the event, as Redis keeps it.
func askingAfter(s Send, before string) string {
	switch CanonicalType(s.Event.Type) {
	case "approval.requested", "input.request":
		return "1"
	case "approval.decided", "input.response", "task.completed", "task.failed", "task.cancelled":
		return ""
	}
	return before
}

// saidIn is the turn whose calls the event's line already describes, "" for a line of its own.
func saidIn(s Send) string {
	if CanonicalType(s.Event.Type) == "llm.call.completed" {
		return turnOf(s)
	}
	return ""
}

// late is whether the message already shows a later event than this one: a retry of old progress.
func late(s Send, shown string) bool {
	last, err := strconv.ParseInt(shown, 10, 64)
	return err == nil && s.Event.Seq != nil && *s.Event.Seq < last
}

func seqText(s Send) string {
	if s.Event.Seq == nil {
		return ""
	}
	return strconv.FormatInt(*s.Event.Seq, 10)
}

func turnOf(s Send) string {
	turn, _ := domain.Scalar(s.Event.Data["iteration"])
	return turn
}

// LiveMessage streams a task's progress into one message: the first event posts it, every later
// one edits it, and the end of a turn replaces the feed with the answer. The message id and the
// feed live in Redis under <Prefix><task>, so they survive redeliveries and restarts; a lock
// serializes one task's sends across replicas.
type LiveMessage struct {
	Redis  *redis.Client
	Prefix string
	// LockTTL is how long the per-task lock lives between renewals; zero is 30s.
	LockTTL time.Duration
	// renewals, when set, drives the lock's renewals instead of a ticker; renewed hears each one done.
	renewals <-chan time.Time
	renewed  chan<- struct{}
}

func terminal(eventType string) bool {
	switch CanonicalType(eventType) {
	case "task.completed", "task.failed", "task.cancelled":
		return true
	}
	return false
}

// show is the one way a live message moves: the event's line joins the feed, and the chat posts
// or edits the message that shows it.
func (l LiveMessage) show(ctx context.Context, s Send, message string, chat liveChat) error {
	if l.Redis == nil {
		return fatalf("live messages need Redis, which is not wired")
	}
	release, err := l.lock(ctx, s.Event.TaskID)
	if err != nil {
		return err
	}
	defer release()
	key, done := l.Prefix+s.Event.TaskID, l.Prefix+"done:"+s.Event.TaskID
	end := terminal(s.Event.Type)
	// A finished turn records when it ended. An event from before that is a late retry of the
	// turn and is dropped; one from after it is the next turn of a session the task continues,
	// which gets a message of its own.
	if endedAt, err := l.Redis.Get(ctx, done).Result(); err == nil {
		if !after(s.Event.Timestamp, endedAt) {
			return nil
		}
		if err := l.Redis.Del(ctx, done, key).Err(); err != nil {
			return fmt.Errorf("live message state: %w", err)
		}
	} else if !errors.Is(err, redis.Nil) {
		return fmt.Errorf("live message state: %w", err)
	}
	state, err := l.Redis.HGetAll(ctx, key).Result()
	if err != nil {
		return fmt.Errorf("live message state: %w", err)
	}
	var feed []string
	if raw := state["feed"]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &feed); err != nil {
			return fmt.Errorf("live message feed of task %s: %w", s.Event.TaskID, err)
		}
	}
	line := strings.TrimSpace(message)
	progress, said := state["progress"], state["said"]
	switch {
	case end && line != "":
		feed = []string{line}
	case end:
		feed = []string{"Done"}
	case line == "" || (!lasting(s) && (alreadySaid(s, said) || late(s, state["seq"]))):
		return nil
	case !lasting(s) && line == progress:
		// The message already says this; only the turn that says it moves on.
		return l.Redis.HSet(ctx, key, "said", saidIn(s), "seq", seqText(s)).Err()
	case !lasting(s):
		progress, said = line, saidIn(s)
	case len(feed) == 0 || feed[len(feed)-1] != line:
		feed, progress, said = append(feed, line), "", ""
	case state["message_id"] != "":
		// The message already says this; editing it to the same text is a call for nothing.
		return nil
	}
	shown := feed
	if progress != "" && !end {
		shown = append(slices.Clone(feed), progress)
	}
	text := strings.Join(shown, "\n")
	if text == "" {
		return nil
	}
	asking := askingAfter(s, state["asking"])
	if asking != "" || CanonicalType(s.Event.Type) == "task.failed" {
		foot, err := chat.footer(ctx)
		if err != nil {
			return err
		}
		if foot != "" {
			text += "\n\n" + foot
		}
	}
	text = chat.fit(text)
	feedJSON, err := json.Marshal(feed)
	if err != nil {
		return err
	}
	outer := ctx
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	posted := false
	if id := state["message_id"]; id != "" {
		err := chat.edit(ctx, id, text)
		switch {
		case errors.Is(err, errLiveGone):
		case err != nil:
			return err
		default:
			posted = true
			if err := l.Redis.HSet(ctx, key, "feed", string(feedJSON), "progress", progress, "said", said, "seq", seqText(s), "asking", asking).Err(); err != nil {
				return err
			}
		}
	}
	if !posted {
		id, err := chat.post(ctx, text)
		if err != nil {
			return err
		}
		if id != "" {
			if err := l.Redis.HSet(ctx, key, "message_id", id, "feed", string(feedJSON), "progress", progress, "said", said, "seq", seqText(s), "asking", asking).Err(); err != nil {
				return err
			}
			if err := l.Redis.Expire(ctx, key, liveStateTTL).Err(); err != nil {
				return err
			}
		}
	}
	if !end {
		return nil
	}
	if CanonicalType(s.Event.Type) == "task.completed" {
		if err := chat.finished(outer); err != nil {
			return err
		}
	}
	mark, stop := context.WithTimeout(outer, 10*time.Second)
	defer stop()
	if err := l.Redis.Set(mark, done, endMark(s.Event.Timestamp), liveStateTTL).Err(); err != nil {
		return err
	}
	return l.Redis.Del(mark, key).Err()
}

const renewScript = `if redis.call("get", KEYS[1]) == ARGV[1] then return redis.call("pexpire", KEYS[1], ARGV[2]) end return 0`

const unlockScript = `if redis.call("get", KEYS[1]) == ARGV[1] then return redis.call("del", KEYS[1]) end return 0`

// lock serializes the sends of one task across replicas, so a retried progress update cannot
// interleave with the end. It is renewed while held, however long the files of a turn take to
// upload; the returned func frees it.
func (l LiveMessage) lock(ctx context.Context, taskID string) (func(), error) {
	key, token := l.Prefix+"lock:"+taskID, uuid.NewString()
	ttl := l.LockTTL
	if ttl <= 0 {
		ttl = liveLockTTL
	}
	wait, cancel := context.WithTimeout(ctx, liveLockWait)
	defer cancel()
	for {
		ok, err := l.Redis.SetNX(wait, key, token, ttl).Result()
		if err != nil {
			return nil, fmt.Errorf("live message lock of task %s: %w", taskID, err)
		}
		if ok {
			stop, stopped := make(chan struct{}), make(chan struct{})
			go func() {
				defer close(stopped)
				ticks := l.renewals
				if ticks == nil {
					tick := time.NewTicker(ttl / 3)
					defer tick.Stop()
					ticks = tick.C
				}
				for {
					select {
					case <-stop:
						return
					case <-ticks:
						renew, done := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
						_ = redis.NewScript(renewScript).Run(renew, l.Redis, []string{key}, token, ttl.Milliseconds()).Err()
						done()
						if l.renewed != nil {
							l.renewed <- struct{}{}
						}
					}
				}
			}()
			return func() {
				close(stop)
				<-stopped
				free, done := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
				defer done()
				_ = redis.NewScript(unlockScript).Run(free, l.Redis, []string{key}, token).Err()
			}, nil
		}
		select {
		case <-wait.Done():
			return nil, fmt.Errorf("live message of task %s is busy: %w", taskID, wait.Err())
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// endMark is what the end of a turn records: its time, or "1" when the event has none, which no
// later event is after.
func endMark(ts string) string {
	if _, err := time.Parse(time.RFC3339Nano, ts); err != nil {
		return "1"
	}
	return ts
}

// after is whether ts is a time strictly later than the recorded end; an unknown time is not.
func after(ts, endedAt string) bool {
	at, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return false
	}
	end, err := time.Parse(time.RFC3339Nano, endedAt)
	if err != nil {
		return false
	}
	return at.After(end)
}
