package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
)

func TestNewTriggerValidate(t *testing.T) {
	expr, tz, sid := "0 9 * * *", "UTC", "s1"
	cases := []struct {
		name string
		n    domain.NewTrigger
		want string
	}{
		{"blank name", domain.NewTrigger{Name: "  ", Type: domain.TypeCron}, "Trigger name is required"},
		{"cron without expression", domain.NewTrigger{Name: "a", Type: domain.TypeCron, Timezone: &tz, TaskParameters: map[string]any{"text": "x"}}, "Cron expression is required for CRON triggers"},
		{"cron without timezone", domain.NewTrigger{Name: "a", Type: domain.TypeCron, CronExpression: &expr, TaskParameters: map[string]any{"text": "x"}}, "Timezone is required for CRON triggers"},
		{"cron without text", domain.NewTrigger{Name: "a", Type: domain.TypeCron, CronExpression: &expr, Timezone: &tz}, "Task text is required for CRON triggers"},
		{"stream without stream", domain.NewTrigger{Name: "a", Type: domain.TypeStream}, "stream_id is required for STREAM triggers"},
		{"bad type", domain.NewTrigger{Name: "a", Type: "webhook"}, "trigger_type must be cron or stream"},
		{"long name", domain.NewTrigger{Name: strings.Repeat("я", 256), Type: domain.TypeCron}, "name: String should have at most 255 characters"},
		{"long description", domain.NewTrigger{Name: "a", Description: strings.Repeat("x", 1001), Type: domain.TypeCron}, "description: String should have at most 1000 characters"},
		{"filter unknown key", domain.NewTrigger{Name: "a", Type: domain.TypeStream, StreamID: &sid, Mode: domain.ModeEach, EventFilter: map[string]any{"nope": 1}}, "event_filter.nope: Extra inputs are not permitted"},
	}
	for _, c := range cases {
		err := c.n.Validate()
		var v *domain.ValidationError
		if !errors.As(err, &v) || v.Msg != c.want {
			t.Errorf("%s: got %v, want %q", c.name, err, c.want)
		}
	}
	ok := domain.NewTrigger{Name: strings.Repeat("я", 255), Description: strings.Repeat("x", 1000), Type: domain.TypeCron, CronExpression: &expr, Timezone: &tz, TaskParameters: map[string]any{"text": "x"}}
	if err := ok.Validate(); err != nil {
		t.Fatalf("valid cron refused: %v", err)
	}
	withConds := ok
	withConds.Conditions = map[string]any{"x": 1}
	var inv *domain.ValidationError
	if err := withConds.Validate(); !errors.As(err, &inv) ||
		err.Error() != "LLM condition must have a 'description'; LLM condition must name its 'model_id'" {
		t.Fatalf("conditions: %v", err)
	}
}

func TestStreamTriggerMode(t *testing.T) {
	sid, w, expr, tz := "s1", "1d", "0 9 * * *", "UTC"
	stream := func(mode string, b *domain.Batch) domain.NewTrigger {
		return domain.NewTrigger{Name: "a", Type: domain.TypeStream, StreamID: &sid, Mode: mode, Batch: b}
	}
	required := `a stream trigger states how it fires: mode "each" runs once per event, mode "digest" once per batch window (set batch)`
	cases := []struct {
		name string
		n    domain.NewTrigger
		want string
	}{
		{"missing", stream("", nil), required},
		{"missing with batch", stream("", &domain.Batch{Window: &w}), required},
		{"unknown", stream("daily", nil), `mode must be "each" or "digest"`},
		{"each with batch", stream(domain.ModeEach, &domain.Batch{Window: &w}), `mode "each" runs once per event and takes no batch; a batch window is mode "digest"`},
		{"digest without batch", stream(domain.ModeDigest, nil), `mode "digest" runs once per batch window: set batch with a window or max_events`},
		{"cron with mode", domain.NewTrigger{Name: "a", Type: domain.TypeCron, CronExpression: &expr, Timezone: &tz, TaskParameters: map[string]any{"text": "x"}, Mode: domain.ModeEach}, "only a stream trigger takes a mode"},
	}
	for _, c := range cases {
		err := c.n.Validate()
		var v *domain.ValidationError
		if !errors.As(err, &v) || v.Msg != c.want {
			t.Errorf("%s: got %v, want %q", c.name, err, c.want)
		}
	}
	for _, ok := range []domain.NewTrigger{stream(domain.ModeEach, nil), stream(domain.ModeDigest, &domain.Batch{Window: &w})} {
		if err := ok.Validate(); err != nil {
			t.Errorf("mode %s refused: %v", ok.Mode, err)
		}
	}
}

func TestTriggerMode(t *testing.T) {
	w := "1h"
	if m := (domain.Trigger{Type: domain.TypeStream}).Mode(); m != domain.ModeEach {
		t.Fatalf("no batch: %q", m)
	}
	if m := (domain.Trigger{Type: domain.TypeStream, Batch: &domain.Batch{Window: &w}}).Mode(); m != domain.ModeDigest {
		t.Fatalf("batch: %q", m)
	}
	if m := (domain.Trigger{Type: domain.TypeCron}).Mode(); m != "" {
		t.Fatalf("cron: %q", m)
	}
}

func TestStatus(t *testing.T) {
	if (domain.Trigger{IsActive: true}).Status() != domain.StatusActive {
		t.Fatal("active")
	}
	if (domain.Trigger{}).Status() != domain.StatusInactive {
		t.Fatal("inactive")
	}
}

func TestDropReserved(t *testing.T) {
	out := domain.DropReserved(map[string]any{"text": "x", "session": 1, "trigger_event": 2})
	if len(out) != 1 || out["text"] != "x" {
		t.Fatalf("got %v", out)
	}
	if err := domain.RefuseReserved(map[string]any{"delivery_address": 1}); err == nil {
		t.Fatal("reserved key accepted")
	}
}

func intp(i int) *int { return &i }

func TestValidateBatch(t *testing.T) {
	w, bad := "1h", "0h"
	text := map[string]any{"text": "sum up"}
	td := "d1"
	cases := []struct {
		name string
		b    *domain.Batch
		p    map[string]any
		td   *string
		want string
	}{
		{"too big", &domain.Batch{MaxEvents: intp(500)}, text, nil, "batch max_events is 500; a batch holds at most 100 events"},
		{"one event", &domain.Batch{MaxEvents: intp(1)}, text, nil, "batch.max_events: Input should be greater than or equal to 2"},
		{"empty", &domain.Batch{}, text, nil, "batch: a batch needs a window or max_events"},
		{"zero window", &domain.Batch{Window: &bad}, text, nil, "batch.window: String should match pattern '^[1-9][0-9]*[smhd]$'"},
		{"no text", &domain.Batch{Window: &w}, nil, nil, "a batched trigger needs task text: what to do with the events of each batch"},
		{"saved task", &domain.Batch{Window: &w}, nil, &td, ""},
		{"ok", &domain.Batch{Window: &w, MaxEvents: intp(100)}, text, nil, ""},
	}
	for _, c := range cases {
		err := domain.ValidateBatch(c.b, 100, c.p, c.td)
		if c.want == "" {
			if err != nil {
				t.Errorf("%s: %v", c.name, err)
			}
			continue
		}
		var v *domain.ValidationError
		if !errors.As(err, &v) || v.Msg != c.want {
			t.Errorf("%s: got %v, want %q", c.name, err, c.want)
		}
	}
}

func TestCheckNameAndDescription(t *testing.T) {
	long := strings.Repeat("x", 256)
	if err := domain.CheckNameAndDescription(&long, nil); err == nil || err.Error() != "name: String should have at most 255 characters" {
		t.Fatalf("long name: %v", err)
	}
	if err := domain.CheckNameAndDescription(nil, nil); err != nil {
		t.Fatalf("nothing sent: %v", err)
	}
}
