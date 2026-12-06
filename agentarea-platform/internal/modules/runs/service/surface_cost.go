package service

import (
	"context"
	"fmt"
	"sort"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/money"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/store"
)

// TaskCost is get_task_cost: what the task and its subtasks cost, from the
// ledger, by model or tool and by who paid.
func (s *Surface) TaskCost(ctx context.Context, agentID, taskID string) (wirejson.Object, error) {
	c, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	t, ok, err := s.loadTask(ctx, c.Workspace, taskID)
	if err != nil {
		return nil, err
	}
	if !ok || t.AgentID != agentID {
		return nil, notFound("Task not found")
	}
	currency := s.d.Currency()
	sess, release, err := s.d.DB.Read(ctx, c.Workspace)
	if err != nil {
		return nil, err
	}
	defer release()
	lines, err := store.Runs{}.TaskCost(ctx, sess, t.ID, currency)
	if err != nil {
		return nil, err
	}
	calls, err := store.Runs{}.TaskToolCalls(ctx, sess, t.ID)
	if err != nil {
		return nil, err
	}
	children, err := store.Runs{}.TaskChildren(ctx, sess, t.ID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(children))
	for i, ch := range children {
		ids[i] = ch.AgentID
	}
	names, err := s.names(ctx, c.Workspace, ids)
	if err != nil {
		return nil, err
	}
	return taskCostJSON(t.ID, currency, lines, calls, children, names)
}

type costTotals struct{ total, charged, ownKeys money.Decimal }

func (c *costTotals) add(payer string, amount money.Decimal) {
	c.total = c.total.Add(amount)
	switch payer {
	case domain.PayerPlatform:
		c.charged = c.charged.Add(amount)
	case domain.PayerWorkspace:
		c.ownKeys = c.ownKeys.Add(amount)
	}
}

func (c costTotals) fields() wirejson.Object {
	return wirejson.Object{
		{Key: "total", Value: wirejson.Float(decimalFloat(c.total))},
		{Key: "charged", Value: wirejson.Float(decimalFloat(c.charged))},
		{Key: "own_keys", Value: wirejson.Float(decimalFloat(c.ownKeys))},
	}
}

// costBranch is what one branch (the task, or a direct subtask with everything
// under it) spent: its totals, its models, and its tools with every call.
type costBranch struct {
	totals costTotals
	models []any
	tools  []*costTool
}

type costTool struct {
	name, server, connectionID string
	calls, failed              int64
	amount                     money.Decimal
}

func (b *costBranch) tool(name string) *costTool {
	for _, t := range b.tools {
		if t.name == name {
			return t
		}
	}
	t := &costTool{name: name}
	b.tools = append(b.tools, t)
	return t
}

// toolsJSON lists paid tools costliest first, then free ones by calls.
func (b *costBranch) toolsJSON() []any {
	tools := append([]*costTool(nil), b.tools...)
	sort.SliceStable(tools, func(i, j int) bool {
		if c := tools[i].amount.Cmp(tools[j].amount); c != 0 {
			return c > 0
		}
		return tools[i].calls > tools[j].calls
	})
	out := make([]any, len(tools))
	for i, t := range tools {
		out[i] = wirejson.Object{
			{Key: "name", Value: t.name}, {Key: "server", Value: emptyNil(t.server)},
			{Key: "connection_id", Value: emptyNil(t.connectionID)},
			{Key: "calls", Value: t.calls}, {Key: "failed", Value: t.failed},
			{Key: "amount", Value: wirejson.Float(decimalFloat(t.amount))},
		}
	}
	return out
}

func (b *costBranch) modelsJSON() []any {
	if b.models == nil {
		return []any{}
	}
	return b.models
}

func (b *costBranch) fields() wirejson.Object {
	return append(b.totals.fields(),
		wirejson.Member{Key: "models", Value: b.modelsJSON()}, wirejson.Member{Key: "tools", Value: b.toolsJSON()})
}

func emptyNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func taskCostJSON(taskID, currency string, lines []store.CostLine, calls []store.ToolCalls, children []store.TaskChild, names map[string]string) (wirejson.Object, error) {
	branches := map[string]*costBranch{}
	branch := func(id string) *costBranch {
		if branches[id] == nil {
			branches[id] = &costBranch{}
		}
		return branches[id]
	}
	for _, l := range lines {
		amount, err := money.Parse(l.Amount)
		if err != nil {
			return nil, fmt.Errorf("cost line %s/%s: %w", l.Kind, l.Name, err)
		}
		b := branch(l.Branch)
		b.totals.add(l.Payer, amount)
		if l.Kind == "model" {
			b.models = append(b.models, wirejson.Object{
				{Key: "name", Value: l.Name}, {Key: "model_instance_id", Value: emptyNil(l.SubjectID)},
				{Key: "payer", Value: l.Payer}, {Key: "calls", Value: l.Calls}, {Key: "tokens", Value: l.Tokens},
				{Key: "amount", Value: wirejson.Float(decimalFloat(amount))},
			})
			continue
		}
		t := b.tool(l.Name)
		t.amount = t.amount.Add(amount)
		if t.connectionID == "" {
			t.connectionID = l.SubjectID
		}
		t.calls += l.Calls
	}
	for _, c := range calls {
		t := branch(c.Branch).tool(c.Tool)
		if t.server == "" {
			t.server = c.Server
		}
		if c.ConnectionID != "" {
			t.connectionID = c.ConnectionID
		}
		// Events count every call; the ledger only the paid ones, so they win.
		t.calls = max(t.calls, c.Calls)
		t.failed += c.Failed
	}
	own := branch(taskID)
	all := own.totals
	subtasks := make([]any, 0, len(children))
	for _, ch := range children {
		b := branch(ch.ID)
		all.total, all.charged, all.ownKeys = all.total.Add(b.totals.total), all.charged.Add(b.totals.charged), all.ownKeys.Add(b.totals.ownKeys)
		subtasks = append(subtasks, append(wirejson.Object{
			{Key: "task_id", Value: ch.ID}, {Key: "agent_id", Value: ch.AgentID},
			{Key: "agent_name", Value: nameOf(names, ch.AgentID)}, {Key: "status", Value: ch.Status},
		}, b.fields()...))
	}
	out := append(wirejson.Object{{Key: "task_id", Value: taskID}, {Key: "currency", Value: currency}}, all.fields()...)
	return append(out,
		wirejson.Member{Key: "models", Value: own.modelsJSON()}, wirejson.Member{Key: "tools", Value: own.toolsJSON()},
		wirejson.Member{Key: "subtasks", Value: subtasks}), nil
}
