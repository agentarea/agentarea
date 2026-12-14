package service

import (
	"fmt"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
)

// A bundle names MCP servers and API connections in one connections list; an
// entry's kind says which, and the rest of it is that kind's fields (ADR-0071).
const (
	connectionKindMCP     = "mcp"
	connectionKindOpenAPI = "openapi"
)

func connectionKinds() []string { return []string{connectionKindMCP, connectionKindOpenAPI} }

// connectionsOf reads the bundle's connections list into each kind's entries.
func connectionsOf(c *checker, f fields) ([]BundleMCP, []BundleOpenAPI) {
	mcps, apis := []BundleMCP{}, []BundleOpenAPI{}
	v, ok := f.get("connections")
	if !ok {
		return mcps, apis
	}
	l, ok := v.([]any)
	if !ok {
		c.add(fieldErr("list_type", "Input should be a valid list", f.at("connections")))
		return mcps, apis
	}
	for i, x := range l {
		loc := f.atList("connections", i)
		o, ok := c.model(x, "BundleConnection", loc)
		if !ok {
			continue
		}
		kind, ok := connectionKindOf(c, o, loc)
		if !ok {
			continue
		}
		rest := omit(o, "kind")
		if kind == connectionKindMCP {
			m, _ := bundleMCPFrom(c, rest, loc)
			mcps = append(mcps, m)
			continue
		}
		a, _ := bundleOpenAPIFrom(c, rest, loc)
		apis = append(apis, a)
	}
	return mcps, apis
}

// connectionKindOf is the connection's kind field, mcp or openapi.
func connectionKindOf(c *checker, o wirejson.Object, loc []any) (string, bool) {
	v, ok := o.Get("kind")
	if !ok {
		c.missing(join(loc, "kind"))
		return "", false
	}
	return c.literal(v, "literal_error", connectionKinds(), join(loc, "kind"))
}

// v1Fields refuses the v1 fields names of o, which v2 lists under connections,
// and adds them to known so they are not reported twice.
func (c *checker) v1Fields(o wirejson.Object, known *[]string, loc []any, who string, names ...string) {
	for _, n := range names {
		if _, ok := o.Get(n); !ok {
			continue
		}
		c.valueError(fmt.Sprintf("%s: '%s' is bundle v1; v2 names MCP servers and API connections under connections, "+
			"each connection with kind mcp or openapi; %s", who, n, convertHint), join(loc, n))
		*known = append(*known, n)
	}
}

// connectionsDump is the bundle's connections list: each with its kind first.
func (b *Bundle) connectionsDump() []any {
	out := make([]any, 0, len(b.MCPs)+len(b.OpenAPI))
	for _, m := range b.MCPs {
		out = append(out, append(wirejson.Object{{Key: "kind", Value: connectionKindMCP}}, m.dump()...))
	}
	for _, o := range b.OpenAPI {
		out = append(out, append(wirejson.Object{{Key: "kind", Value: connectionKindOpenAPI}}, o.dump()...))
	}
	return out
}

// connectionKind is the entity kind of the bundle's connection key.
func (b *Bundle) connectionKind(key string) (EntityKind, bool) {
	for _, m := range b.MCPs {
		if m.Key == key {
			return KindMCP, true
		}
	}
	for _, o := range b.OpenAPI {
		if o.Key == key {
			return KindOpenAPI, true
		}
	}
	return "", false
}

// connectionRefs are the keys of refs that name a connection of kind, in order.
func (b *Bundle) connectionRefs(refs []string, kind EntityKind) []string {
	out := []string{}
	for _, r := range refs {
		if k, ok := b.connectionKind(r); ok && k == kind {
			out = append(out, r)
		}
	}
	return out
}

// connectionDeps are refs as entity references, each with its connection's kind; a key the bundle does not declare is left out.
func (b *Bundle) connectionDeps(refs []string) []entityRef {
	var out []entityRef
	for _, r := range refs {
		if k, ok := b.connectionKind(r); ok {
			out = append(out, entityRef{k, r})
		}
	}
	return out
}
