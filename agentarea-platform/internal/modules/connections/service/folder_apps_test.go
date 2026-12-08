package service

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/mcpserve"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/toolname"
)

type listedInstances struct {
	InstanceStore
	rows []domain.Instance
}

func (l listedInstances) List(context.Context, db.Session) ([]domain.Instance, error) {
	return l.rows, nil
}

func appInstance(name string, verified bool, tools ...map[string]any) domain.Instance {
	status := "failed"
	if verified {
		status = "succeeded"
	}
	raw := make([]any, len(tools))
	for i, t := range tools {
		raw[i] = t
	}
	return domain.Instance{ID: uuid.NewString(), Name: name, ServerSpecID: "spec", Transport: domain.TransportURL,
		Tools: raw, VerificationRaw: map[string]any{"status": status}}
}

func uiTool(name, uri string, readOnly bool, visibility ...string) map[string]any {
	ui := map[string]any{}
	if uri != "" {
		ui["resourceUri"] = uri
	}
	if visibility != nil {
		v := make([]any, len(visibility))
		for i, s := range visibility {
			v[i] = s
		}
		ui["visibility"] = v
	}
	return map[string]any{"name": name, "inputSchema": map[string]any{"type": "object"},
		"annotations": map[string]any{"readOnlyHint": readOnly}, "_meta": map[string]any{"ui": ui}}
}

func TestAFolderGuestGetsTheAppsSharedIntoItsFoldersAsToolsThatOpenTheirView(t *testing.T) {
	board := appInstance("Board", true,
		uiTool("show_board", "ui://board.html", true),
		uiTool("snapshot", "ui://board.html", true, "app"),
		uiTool("get_data", "", true),
		uiTool("update_board", "", false),
		uiTool("save_from_view", "", false, "app"))
	plain := appInstance("Plain", true, uiTool("search", "", true))
	unshared := appInstance("Unshared", true, uiTool("show", "ui://x.html", true))
	unverified := appInstance("Broken", false, uiTool("show", "ui://y.html", true))
	g := accessGraph{readOnly: map[string]bool{board.ID: true, plain.ID: true, unverified.ID: true}}
	svc := New(Deps{Stamps: NewStamps(), Verdicts: NewVerdicts(), DB: memDB{}, Graph: g,
		Instances: listedInstances{rows: []domain.Instance{board, plain, unshared, unverified}}})
	ws, _ := scope.NewWorkspace(clientWS, "acme")
	guest := authn.Caller{Principal: authn.Principal{UserID: "guest", FolderWorkspaces: []string{clientWS}}, Workspace: ws}
	ctx := context.Background()

	apps, err := svc.FolderApps(ctx, guest)
	if err != nil {
		t.Fatal(err)
	}
	tools, err := apps.Tools(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ns := toolname.AggregateNamespace(nil, board.ID, board.Name) + toolname.NSSep
	var names []string
	for _, tool := range tools {
		names = append(names, tool.Name)
	}
	if want := []string{ns + "show_board", ns + "snapshot", ns + "get_data"}; !slices.Equal(names, want) {
		t.Fatalf("tools %v, want %v", names, want)
	}
	if ui, _ := tools[0].Meta["ui"].(map[string]any); ui["resourceUri"] != "ui://"+strings.TrimSuffix(ns, toolname.NSSep)+"/board.html" {
		t.Errorf("show_board opens %v", tools[0].Meta)
	}

	for _, name := range []string{"update_board", ns + "update_board", "save_from_view"} {
		res, ok, err := apps.Call(ctx, name, json.RawMessage(`{}`))
		r, _ := res.(mcpserve.Result)
		if err != nil || !ok || !r.IsError || !strings.Contains(r.Content[0].Text, "read-only tools of Board") {
			t.Errorf("%s: %v %v %v", name, res, ok, err)
		}
	}
	if _, ok, err := apps.Call(ctx, "projects_list", json.RawMessage(`{}`)); ok || err != nil {
		t.Errorf("an app claimed a platform tool: %v %v", ok, err)
	}
}
