package handlers

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/service"
)

type pinRows struct {
	rows
	pins map[string][]domain.Pin
	all  []domain.Pin
}

func (p *pinRows) WorkspacePins(context.Context, db.Session) ([]domain.Pin, error) { return p.all, nil }

func (p *pinRows) ReplaceWorkspacePins(_ context.Context, _ db.Session, pins []domain.Pin, _ time.Time) error {
	p.all = pins
	return nil
}

func (p *pinRows) Pins(_ context.Context, _ db.Session, userID string) ([]domain.Pin, error) {
	return p.pins[userID], nil
}

func (p *pinRows) ReplacePins(_ context.Context, _ db.Session, userID string, pins []domain.Pin, _ time.Time) error {
	p.pins[userID] = pins
	return nil
}

func TestAPersonPinsAppsToTheirSidebar(t *testing.T) {
	st := &pinRows{pins: map[string][]domain.Pin{}}
	s := rest(t, authn.KindSession, false, service.Deps{Store: st})
	path := "/v1/workspaces/acme/me/pins"

	if code, body := do(t, s, http.MethodGet, path, "", nil); code != http.StatusOK || body != `{"pins":[]}` {
		t.Fatalf("no pins yet: %d %s", code, body)
	}
	app := "0b6d3c1e-2f4a-4c8e-9d7b-1a2b3c4d5e6f/show_board"
	code, body := do(t, s, http.MethodPut, path, "application/json", strings.NewReader(`{"pins":[{"kind":"app","ref":"`+app+`"}]}`))
	if code != http.StatusOK || body != `{"pins":[{"kind":"app","ref":"`+app+`","place":"sidebar"}]}` {
		t.Fatalf("pin: %d %s", code, body)
	}
	if got := st.pins["me"]; len(got) != 1 || got[0].Ref != app {
		t.Fatalf("stored for the caller: %v", st.pins)
	}
	page := `{"pins":[{"kind":"page","ref":"Пульт.html","place":"dashboard"}]}`
	if code, body := do(t, s, http.MethodPut, path, "application/json", strings.NewReader(page)); code != http.StatusOK || body != page {
		t.Fatalf("pin a page: %d %s", code, body)
	}
	if code, body := do(t, s, http.MethodPut, path, "application/json", strings.NewReader(`{"pins":[{"kind":"agent","ref":"x"}]}`)); code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown kind: %d %s", code, body)
	}
	if code, body := do(t, s, http.MethodPut, path, "application/json", strings.NewReader(`{"pins":"app"}`)); code != http.StatusUnprocessableEntity {
		t.Fatalf("not a list: %d %s", code, body)
	}
}

func TestAnAgentTurnHasNoSidebar(t *testing.T) {
	s := rest(t, authn.KindTurn, false, service.Deps{Store: &pinRows{pins: map[string][]domain.Pin{}}})
	if code, body := do(t, s, http.MethodGet, "/v1/workspaces/acme/me/pins", "", nil); code != http.StatusForbidden {
		t.Fatalf("turn: %d %s", code, body)
	}
}

func TestOnlyAnAdministratorPinsForEveryone(t *testing.T) {
	const path = "/v1/workspaces/acme/pins"
	pins := `{"pins":[{"kind":"page","ref":"Пульт.html","place":"overview"}]}`
	member := &pinRows{all: []domain.Pin{{Kind: domain.PinPage, Ref: "a.html", Place: domain.PlaceDashboard}}}
	s := rest(t, authn.KindSession, false, service.Deps{Store: member})
	if code, body := do(t, s, http.MethodPut, path, "application/json", strings.NewReader(pins)); code != http.StatusForbidden || len(member.all) != 1 {
		t.Fatalf("a member pinned for everyone: %d %s", code, body)
	}
	if code, body := do(t, s, http.MethodGet, path, "", nil); code != http.StatusOK || body != `{"pins":[{"kind":"page","ref":"a.html","place":"dashboard"}]}` {
		t.Fatalf("a member sees them: %d %s", code, body)
	}
	admin := &pinRows{}
	s = rest(t, authn.KindSession, true, service.Deps{Store: admin})
	if code, body := do(t, s, http.MethodPut, path, "application/json", strings.NewReader(pins)); code != http.StatusOK || body != pins || len(admin.all) != 1 {
		t.Fatalf("an administrator: %d %s", code, body)
	}
}
