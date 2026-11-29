package service

import (
	"context"
	"reflect"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/domain"
)

func TestRemovalNeedsAChoiceForTheMembersWork(t *testing.T) {
	ws := uuid.NewString()
	for _, work := range []string{"", "pause", "Keep"} {
		svc, st, g := setup("")
		st.workspaces[ws] = domain.Workspace{ID: ws, OwnerUserID: "owner"}
		members(g, ws, "owner", "a")
		svc.d.Directory = directory{"a": {UserID: "a"}}
		if _, err := svc.RemoveMember(context.Background(), caller(t, "owner", ws), "a", work); refusalOf(err) != domain.ErrRemovalWork {
			t.Errorf("work %q: %v, want the refusal naming work", work, err)
		}
		if len(st.ended) != 0 || len(g.deletes) != 0 || len(svc.d.Work.(*workLog).chosen) != 0 {
			t.Errorf("work %q: a refused removal changed state", work)
		}
	}
}

func TestRemovalRecordsTheChoiceWithTheMembershipsEnd(t *testing.T) {
	ws := uuid.NewString()
	for _, work := range []string{api.WorkKeep, api.WorkStop} {
		svc, st, g := setup("")
		st.workspaces[ws] = domain.Workspace{ID: ws, OwnerUserID: "owner"}
		members(g, ws, "owner", "a")
		svc.d.Directory = directory{"a": {UserID: "a"}}
		out := &outbox{}
		svc.d.Outbox = out.publish
		a := &audits{}
		svc.d.Audit = a
		if _, err := svc.RemoveMember(context.Background(), caller(t, "owner", ws), "a", work); err != nil {
			t.Fatal(err)
		}
		if got := svc.d.Work.(*workLog).chosen; !reflect.DeepEqual(got, []string{"a " + work + " by owner"}) {
			t.Errorf("%s: chosen %v", work, got)
		}
		if len(out.queued) != 1 {
			t.Fatalf("%s: outbox %+v", work, out.queued)
		}
		ended, err := api.MembershipEndedOf(out.queued[0])
		if err != nil || ended != (api.MembershipEnded{WorkspaceID: ws, UserID: "a", Work: work, RemovedBy: "owner", OccurredAt: out.queued[0].Timestamp.UTC()}) ||
			ended.OccurredAt.IsZero() {
			t.Errorf("%s: event %+v %v", work, ended, err)
		}
		if len(a.recs) != 1 || a.recs[0].Action != "member.remove" || a.recs[0].Metadata["work"] != work {
			t.Errorf("%s: audit %+v", work, a.recs)
		}
	}
}

func TestAnEventQueuedBeforeTheChoiceMeansKeep(t *testing.T) {
	e := events.NewEnvelope(api.MembershipEndedEvent, map[string]any{"workspace_id": "w", "user_id": "a", "aggregate_id": "a"})
	ended, err := api.MembershipEndedOf(e)
	if err != nil || ended.Work != api.WorkKeep || ended.RemovedBy != "" {
		t.Fatalf("%+v %v", ended, err)
	}
	e.Data["work"] = "pause"
	if _, err := api.MembershipEndedOf(e); err == nil {
		t.Fatal("an unknown choice was read")
	}
}

func TestWhoMayRemoveAMemberMaySeeTheirWork(t *testing.T) {
	ws := uuid.NewString()
	svc, st, g := setup("")
	st.workspaces[ws] = domain.Workspace{ID: ws, OwnerUserID: "owner"}
	members(g, ws, "owner", "a", "b")
	w := svc.d.Work.(*workLog)
	w.owns = api.MemberWork{Triggers: 2, StreamSources: 1, LentConnections: 3, Runs: 4}
	for _, actor := range []string{"owner", "a"} {
		got, err := svc.MemberWork(context.Background(), caller(t, actor, ws), "a")
		if err != nil || got != w.owns {
			t.Errorf("%s: %+v %v", actor, got, err)
		}
	}
	if _, err := svc.MemberWork(context.Background(), caller(t, "b", ws), "a"); refusalOf(err) != domain.ErrRemovalOwner {
		t.Errorf("another member saw a's work: %v", err)
	}
	if _, err := svc.MemberWork(context.Background(), caller(t, "owner", ws), "ghost"); refusalOf(err) != domain.ErrMemberGone {
		t.Errorf("a stranger's work: %v", err)
	}
	if len(w.counted) != 2 {
		t.Errorf("counted %v", w.counted)
	}
}
