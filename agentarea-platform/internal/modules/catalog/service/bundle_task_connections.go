package service

import (
	"fmt"
	"slices"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	runsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

// BundleTaskConnection is a connection of the bundle, of either kind, that a task or a step may use:
// whole, or only the tools or operations listed.
type BundleTaskConnection struct {
	Key   string
	Tools []string
}

// taskConnections reads the connections of a task or a step: each a key, or a mapping of one key to
// the tools it may call. They become the task's parameter of that name, so params may not set it too.
func (c *checker) taskConnections(f fields, params wirejson.Object) []BundleTaskConnection {
	v, ok := f.get("connections")
	if !ok || v == nil {
		return nil
	}
	loc := f.at("connections")
	for _, k := range runsapi.ConnectionParams() {
		if _, set := params.Get(k); set {
			c.valueError(fmt.Sprintf("set connections or parameters.%s, not both", k), loc)
			return nil
		}
	}
	list, ok := v.([]any)
	if !ok {
		c.valueError("connections must be a list", loc)
		return nil
	}
	var out []BundleTaskConnection
	for i, item := range list {
		at := append(append([]any{}, loc...), i)
		var one BundleTaskConnection
		switch x := item.(type) {
		case string:
			one.Key = x
		case wirejson.Object:
			if len(x) != 1 {
				c.valueError("a connection is its key, or a mapping of that key to the tools it may call", at)
				continue
			}
			one.Key = x[0].Key
			tools, ok := c.strList(x[0].Value, append(at, one.Key))
			if !ok {
				continue
			}
			if len(tools) == 0 || slices.Contains(tools, "") {
				c.valueError("list at least one tool or operation by name, or write only the key to allow all of them", append(at, one.Key))
				continue
			}
			one.Tools = tools
		default:
			c.valueError("a connection is its key, or a mapping of that key to the tools it may call", at)
			continue
		}
		if slices.ContainsFunc(out, func(o BundleTaskConnection) bool { return o.Key == one.Key }) {
			c.valueError(fmt.Sprintf("connection '%s' is listed twice", one.Key), at)
			continue
		}
		out = append(out, one)
	}
	return out
}

func dumpTaskConnections(l []BundleTaskConnection) []any {
	out := make([]any, len(l))
	for i, one := range l {
		if out[i] = one.Key; len(one.Tools) > 0 {
			out[i] = wirejson.Object{{Key: one.Key, Value: strList(one.Tools)}}
		}
	}
	return out
}

// allConnections are the keys of the connections t and its steps list.
func (t BundleTask) allConnections() []string {
	var keys []string
	add := func(l []BundleTaskConnection) {
		for _, one := range l {
			keys = append(keys, one.Key)
		}
	}
	add(t.Connections)
	for _, s := range t.Steps {
		add(s.Connections)
	}
	return keys
}

// taskParameters are the parameters a task is saved with: params and the connections by id.
func (in *bundleInstaller) taskParameters(params wirejson.Object, connections []BundleTaskConnection) map[string]any {
	out := plainObject(params)
	if len(connections) == 0 {
		return out
	}
	list := make([]any, len(connections))
	for i, one := range connections {
		item := map[string]any{"id": in.connectionID(one.Key)}
		if len(one.Tools) > 0 {
			tools := make([]any, len(one.Tools))
			for j, t := range one.Tools {
				tools[j] = t
			}
			item["allowed_tools"] = tools
		}
		list[i] = item
	}
	if out == nil {
		out = map[string]any{}
	}
	out[runsapi.ParamConnections] = list
	return out
}

// connectionID is the id of the bundle's connection key of either kind, "" when this deploy has none.
func (in *bundleInstaller) connectionID(key string) string {
	if id := in.mcpIDs[key]; id != "" {
		return id
	}
	return in.openapiIDs[key]
}
