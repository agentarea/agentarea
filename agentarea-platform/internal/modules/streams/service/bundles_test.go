package service_test

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	ksecrets "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/secrets"
	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/service"
)

const processCode = "def process(event):\n    return [event]\n"

func enderSource(values, secrets map[string]string) catalogapi.BundleStreamSource {
	return catalogapi.BundleStreamSource{Type: "ender", Kind: "webhook", Config: map[string]string{}, Values: values, Secrets: secrets}
}

func TestBundleStreamCreateAndUpdateKeepWhatMatches(t *testing.T) {
	f := newSources(t, 100)
	b := service.BundleStreams{S: f.svc}
	secretID := uuid.NewString()
	f.secrets.Named[secretID] = ksecrets.Secret{ID: secretID, Name: "ender_token"} // pragma: allowlist secret
	f.secrets.Values["ender_token"] = "tok"
	archive, _, err := b.CreateStream(f.ctx, catalogapi.BundleStreamSpec{Name: "archive-" + uuid.NewString()[:6]})
	if err != nil {
		t.Fatal(err)
	}
	code := processCode
	spec := catalogapi.BundleStreamSpec{Name: "leads-" + uuid.NewString()[:6], Description: "Inbound",
		Sources: []catalogapi.BundleStreamSource{enderSource(nil, map[string]string{"token": "ender_token"})},
		Writers: []catalogapi.BundleStreamWriter{{Code: &code, Outputs: []string{archive}}, {Outputs: []string{archive}, Filter: map[string]any{"kinds": []any{"lead"}}}}}
	if problem, err := b.StreamProblem(f.ctx, spec); problem != "" || err != nil {
		t.Fatalf("problem = %q, %v", problem, err)
	}
	id, parts, err := b.CreateStream(f.ctx, spec)
	if err != nil {
		t.Fatal(err)
	}
	if name, ok, err := b.StreamName(f.ctx, id); !ok || err != nil || name != spec.Name {
		t.Fatalf("name = %q %v %v", name, ok, err)
	}
	if got, ok, err := b.StreamNamed(f.ctx, spec.Name); !ok || err != nil || got != id {
		t.Fatalf("named = %q %v %v", got, ok, err)
	}
	sources, err := f.svc.ListSources(f.ctx, id)
	if err != nil || len(sources) != 1 {
		t.Fatalf("sources = %+v, %v", sources, err)
	}
	if refs := f.secrets.Refs[service.SecretConsumer+":"+sources[0].ID]; len(refs) != 1 || refs[0].SecretID != secretID {
		t.Fatalf("refs = %+v", refs)
	}
	subs, err := f.svc.ListSubscriptions(f.ctx, id)
	if err != nil || len(subs) != 2 {
		t.Fatalf("subscriptions = %+v, %v", subs, err)
	}
	processor := subs[0].ID
	if subs[0].Kind != domain.SubProcessor {
		processor = subs[1].ID
	}

	if len(parts) != 3 {
		t.Fatalf("parts = %v, want the source and both writers", parts)
	}
	// The same type and settings as the bundle's own: only its id tells them apart.
	token := "by-hand"
	byHand, _, err := f.svc.AddSource(f.ctx, id, service.NewSource{SourceType: "ender", Kind: "webhook",
		Credentials: map[string]service.Credential{"token": {Value: &token}}, Config: map[string]string{}})
	if err != nil {
		t.Fatal(err)
	}
	forward, err := f.svc.CreateForward(f.ctx, id, []string{f.stream}, domain.EventFilter{})
	if err != nil {
		t.Fatal(err)
	}
	spec.Description = "Inbound, qualified"
	spec.Sources[0] = enderSource(map[string]string{"token": "plain"}, nil)
	spec.Writers = spec.Writers[:1]
	if parts, err = b.UpdateStream(f.ctx, id, catalogapi.BundleStreamBefore{Parts: parts}, spec); err != nil {
		t.Fatal(err)
	}
	st, err := f.svc.GetStream(f.ctx, id)
	if err != nil || st.Description != "Inbound, qualified" {
		t.Fatalf("stream = %+v, %v", st, err)
	}
	after, err := f.svc.ListSources(f.ctx, id)
	after = slices.DeleteFunc(after, func(s domain.Source) bool { return s.ID == byHand.ID })
	if err != nil || len(after) != 1 || after[0].ID != sources[0].ID {
		t.Fatalf("sources after = %+v, %v (the matching source stays)", after, err)
	}
	var stored map[string]any
	if err := json.Unmarshal([]byte(f.secrets.Values[service.CredentialSecretName("ender", *after[0].CredentialKey)]), &stored); err != nil || stored["token"] != "plain" {
		t.Fatalf("credentials = %v, %v", stored, err)
	}
	if refs := f.secrets.Refs[service.SecretConsumer+":"+after[0].ID]; len(refs) != 0 {
		t.Fatalf("refs after = %+v", refs)
	}
	subs, err = f.svc.ListSubscriptions(f.ctx, id)
	subs = slices.DeleteFunc(subs, func(s domain.Subscription) bool { return s.ID == forward.ID })
	if err != nil || len(subs) != 1 || subs[0].ID != processor {
		t.Fatalf("subscriptions after = %+v, %v (the processor stays, the forward goes)", subs, err)
	}

	changed := processCode + "# v2\n"
	spec.Sources, spec.Writers = nil, []catalogapi.BundleStreamWriter{{Code: &changed, Outputs: []string{archive}}}
	if _, err = b.UpdateStream(f.ctx, id, catalogapi.BundleStreamBefore{Parts: parts}, spec); err != nil {
		t.Fatal(err)
	}
	subs, err = f.svc.ListSubscriptions(f.ctx, id)
	subs = slices.DeleteFunc(subs, func(s domain.Subscription) bool { return s.ID == forward.ID })
	if err != nil || len(subs) != 1 || subs[0].ID == processor || *subs[0].Code != changed {
		t.Fatalf("subscriptions after a code change = %+v, %v", subs, err)
	}
	left, err := f.svc.ListSources(f.ctx, id)
	if err != nil || len(left) != 1 || left[0].ID != byHand.ID {
		t.Fatalf("sources = %+v, %v (the bundle's own goes, the one added by hand stays)", left, err)
	}
	all, err := f.svc.ListSubscriptions(f.ctx, id)
	if err != nil || !slices.ContainsFunc(all, func(s domain.Subscription) bool { return s.ID == forward.ID }) {
		t.Fatalf("subscriptions = %+v, %v (a forward added by hand stays)", all, err)
	}
}

func TestBundleStreamRefusesWhatTheRoutesRefuse(t *testing.T) {
	f := newSources(t, 100)
	b := service.BundleStreams{S: f.svc}
	empty := "  "
	for _, c := range []struct {
		name string
		spec catalogapi.BundleStreamSpec
		want string
	}{
		{"unknown type", catalogapi.BundleStreamSpec{Name: "x", Sources: []catalogapi.BundleStreamSource{{Type: "nope", Kind: "webhook"}}},
			"source type 'nope' is not in the catalog"},
		{"missing credential", catalogapi.BundleStreamSpec{Name: "x", Sources: []catalogapi.BundleStreamSource{enderSource(nil, nil)}}, "Ender needs token"},
		{"empty code", catalogapi.BundleStreamSpec{Name: "x", Writers: []catalogapi.BundleStreamWriter{{Code: &empty, Outputs: []string{f.stream}}}},
			"The processor's code is empty"},
		{"bad filter", catalogapi.BundleStreamSpec{Name: "x", Writers: []catalogapi.BundleStreamWriter{{Outputs: []string{f.stream}, Filter: map[string]any{"kind": "x"}}}},
			"event_filter.kind: Extra inputs are not permitted"},
	} {
		t.Run(c.name, func(t *testing.T) {
			problem, err := b.StreamProblem(f.ctx, c.spec)
			if err != nil || problem != c.want {
				t.Fatalf("problem = %q, %v", problem, err)
			}
		})
	}
	before, err := f.svc.ListStreams(f.ctx, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = b.CreateStream(f.ctx, catalogapi.BundleStreamSpec{Name: "half-" + uuid.NewString()[:6],
		Sources: []catalogapi.BundleStreamSource{enderSource(nil, map[string]string{"token": "no_such_secret"})}})
	var refusal *catalogapi.BundleRefusal
	if !errors.As(err, &refusal) || refusal.Msg != "workspace secret 'no_such_secret' does not exist" {
		t.Fatalf("err = %v", err)
	}
	all, err := f.svc.ListStreams(f.ctx, 100, 0)
	if err != nil || len(all) != len(before) {
		t.Fatalf("streams left = %+v, %v (a refused create leaves nothing)", all, err)
	}
}

func TestBundleScheduleOnAStreamBindsTheTrigger(t *testing.T) {
	ctx, svc, _, agent, _ := newFixture(t, nil)
	st, err := svc.CreateStream(ctx, "leads", "")
	if err != nil {
		t.Fatal(err)
	}
	b := service.BundleTriggers{S: svc}
	n := catalogapi.BundleSchedule{Name: "ops:on-lead", Description: "Runs on stream leads", AgentID: agent, Text: "Qualify",
		StreamID: &st.ID, Filter: map[string]any{"kinds": []any{"lead.created"}}, Enabled: true}
	if problem, err := b.ScheduleProblem(ctx, n); err != nil ||
		problem != `a stream trigger states how it fires: mode "each" runs once per event, mode "digest" once per batch window (set batch)` {
		t.Fatalf("no mode: problem = %q, %v", problem, err)
	}
	if _, err := b.CreateSchedule(ctx, n); err == nil {
		t.Fatal("a stream trigger with no mode was created")
	}
	n.Mode = catalogapi.TriggerModeEach
	if problem, err := b.ScheduleProblem(ctx, n); problem != "" || err != nil {
		t.Fatalf("problem = %q, %v", problem, err)
	}
	id, err := b.CreateSchedule(ctx, n)
	if err != nil {
		t.Fatal(err)
	}
	got, ok, err := b.Trigger(ctx, id)
	if err != nil || !ok || got.StreamID == nil || *got.StreamID != st.ID {
		t.Fatalf("trigger = %+v %v %v", got, ok, err)
	}
	if err := b.UpdateTrigger(ctx, id, catalogapi.BundleTriggerUpdate{Description: "d", AgentID: agent, Text: "Qualify",
		Filter: map[string]any{"kinds": []any{"lead.updated"}}}); err != nil {
		t.Fatal(err)
	}
	tr, err := svc.Get(ctx, id)
	if err != nil || tr.Binding == nil || !sameKinds(tr.Binding.Filter, "lead.updated") || tr.Mode() != domain.ModeEach {
		t.Fatalf("trigger after = %+v, %v", tr.Binding, err)
	}
	day := "1d"
	digest := catalogapi.BundleTriggerUpdate{Description: "d", AgentID: agent, Text: "Sum up", Mode: catalogapi.TriggerModeDigest,
		Batch: &catalogapi.BundleBatch{Window: &day}}
	if err := b.UpdateTrigger(ctx, id, digest); err != nil {
		t.Fatal(err)
	}
	if tr, err = svc.Get(ctx, id); err != nil || tr.Mode() != domain.ModeDigest || *tr.Batch.Window != "1d" {
		t.Fatalf("digest = %+v, %v", tr.Batch, err)
	}
	if err := b.UpdateTrigger(ctx, id, catalogapi.BundleTriggerUpdate{Description: "d", AgentID: agent, Text: "Sum up"}); err != nil {
		t.Fatal(err)
	}
	if tr, err = svc.Get(ctx, id); err != nil || tr.Mode() != domain.ModeDigest {
		t.Fatalf("no mode stated = %+v, %v", tr.Batch, err)
	}
	digest.Batch = nil
	var invalid *domain.ValidationError
	if err := b.UpdateTrigger(ctx, id, digest); !errors.As(err, &invalid) {
		t.Fatalf("digest without batch = %v", err)
	}
}

func sameKinds(filter map[string]any, kind string) bool {
	kinds, _ := filter["kinds"].([]any)
	return len(kinds) == 1 && kinds[0] == kind
}

func TestBundleScheduleRunsASavedTaskAndSwitchesToAPrompt(t *testing.T) {
	ctx, svc, _, agent, _ := newFixture(t, nil)
	b := service.BundleTriggers{S: svc}
	task := uuid.NewString()
	id, err := b.CreateSchedule(ctx, catalogapi.BundleSchedule{Name: "ops:monday", Description: "Runs 0 9 * * 1 (UTC)", AgentID: agent,
		Cron: "0 9 * * 1", Timezone: "UTC", TaskDefinitionID: &task, Parameters: map[string]any{"week": "last"}, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	tr, err := svc.Get(ctx, id)
	if err != nil || tr.TaskDefinitionID == nil || *tr.TaskDefinitionID != task || tr.TaskParameters["week"] != "last" {
		t.Fatalf("trigger = %+v, %v", tr, err)
	}
	cron, tz := "0 9 * * 1", "UTC"
	if err := b.UpdateTrigger(ctx, id, catalogapi.BundleTriggerUpdate{Description: "d", AgentID: agent, Text: "Write it yourself",
		Cron: &cron, Timezone: &tz, TaskDefinitionSet: true}); err != nil {
		t.Fatal(err)
	}
	if tr, err = svc.Get(ctx, id); err != nil || tr.TaskDefinitionID != nil || tr.TaskParameters["text"] != "Write it yourself" {
		t.Fatalf("trigger after = %+v, %v", tr, err)
	}
}

func TestBundleFindsThePlatformStreamOfAWorkspaceWithNoTasksYet(t *testing.T) {
	f := newSources(t, 100)
	b := service.BundleStreams{S: f.svc}
	first, ok, err := b.StreamNamed(f.ctx, domain.PlatformStreamName)
	if err != nil || !ok || first == "" {
		t.Fatalf("platform stream = %q %v %v", first, ok, err)
	}
	again, ok, err := b.StreamNamed(f.ctx, domain.PlatformStreamName)
	if err != nil || !ok || again != first {
		t.Fatalf("second lookup = %q %v %v, want %q", again, ok, err, first)
	}
}

func TestBundleStreamUpdateFromARecordWithoutParts(t *testing.T) {
	f := newSources(t, 100)
	b := service.BundleStreams{S: f.svc}
	code := processCode
	spec := catalogapi.BundleStreamSpec{Name: "old-" + uuid.NewString()[:6],
		Sources: []catalogapi.BundleStreamSource{enderSource(map[string]string{"token": "a"}, nil)},
		Writers: []catalogapi.BundleStreamWriter{{Code: &code, Outputs: []string{f.stream}}}}
	id, _, err := b.CreateStream(f.ctx, spec)
	if err != nil {
		t.Fatal(err)
	}
	forward, err := f.svc.CreateForward(f.ctx, id, []string{f.stream}, domain.EventFilter{})
	if err != nil {
		t.Fatal(err)
	}
	parts, err := b.UpdateStream(f.ctx, id, catalogapi.BundleStreamBefore{Spec: spec}, catalogapi.BundleStreamSpec{Name: spec.Name})
	if err != nil || parts == nil || len(parts) != 0 {
		t.Fatalf("parts = %v, %v", parts, err)
	}
	sources, err := f.svc.ListSources(f.ctx, id)
	if err != nil || len(sources) != 0 {
		t.Fatalf("sources = %+v, %v", sources, err)
	}
	subs, err := f.svc.ListSubscriptions(f.ctx, id)
	if err != nil || len(subs) != 1 || subs[0].ID != forward.ID {
		t.Fatalf("subscriptions = %+v, %v (only the forward added by hand stays)", subs, err)
	}
}

func TestAFailedBundleStreamUpdateLeavesNothingItAdded(t *testing.T) {
	f := newSources(t, 100)
	b := service.BundleStreams{S: f.svc}
	id, parts, err := b.CreateStream(f.ctx, catalogapi.BundleStreamSpec{Name: "s-" + uuid.NewString()[:6]})
	if err != nil {
		t.Fatal(err)
	}
	_, err = b.UpdateStream(f.ctx, id, catalogapi.BundleStreamBefore{Parts: parts}, catalogapi.BundleStreamSpec{
		Sources: []catalogapi.BundleStreamSource{enderSource(map[string]string{"token": "a"}, nil)},
		Writers: []catalogapi.BundleStreamWriter{{Outputs: []string{f.stream}}, {Outputs: []string{uuid.NewString()}}}})
	if err == nil {
		t.Fatal("a forward into a stream nobody has was accepted")
	}
	sources, err := f.svc.ListSources(f.ctx, id)
	if err != nil || len(sources) != 0 {
		t.Fatalf("sources left = %+v, %v", sources, err)
	}
	subs, err := f.svc.ListSubscriptions(f.ctx, id)
	if err != nil || len(subs) != 0 {
		t.Fatalf("subscriptions left = %+v, %v", subs, err)
	}
}
