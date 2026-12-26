package service

import (
	"context"
	"errors"
	"strconv"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/openapispec"
)

// ErrCatalogMisconfigured is a catalog item whose key template does not
// parse ("This catalog connection is misconfigured", a 500).
var ErrCatalogMisconfigured = errors.New("catalog connection is misconfigured")

// CatalogForm is CatalogConnectFormResponse: Template nil connects by signing in.
type CatalogForm struct {
	Item     CatalogAPIItem
	Template *openapispec.KeyTemplate
}

func (s *Service) catalogKeyItem(ctx context.Context, c authn.Caller, id uuid.UUID) (CatalogForm, error) {
	if s.d.CatalogItems == nil {
		return CatalogForm{}, &domain.Unavailable{Msg: "Catalog API connections are not available"}
	}
	item, err := s.d.CatalogItems.CatalogAPIItem(ctx, c.Workspace, id)
	if err != nil {
		return CatalogForm{}, err
	}
	t, err := openapispec.CatalogKeyTemplate(item.Spec)
	if err != nil {
		s.d.Log.ErrorContext(ctx, "Catalog item has a malformed key template", "catalog_item_id", id, "error", err)
		return CatalogForm{}, ErrCatalogMisconfigured
	}
	return CatalogForm{Item: item, Template: t}, nil
}

// CatalogConnectForm is get_catalog_connect_form.
func (s *Service) CatalogConnectForm(ctx context.Context, c authn.Caller, id uuid.UUID) (CatalogForm, error) {
	return s.catalogKeyItem(ctx, c, id)
}

// ConnectCatalogAPI is connect_catalog_api: a new connection from the
// catalog item, its keys stored as secret headers and query parameters.
// credentials are (name, value) in body order.
func (s *Service) ConnectCatalogAPI(ctx context.Context, c authn.Caller, id uuid.UUID, credentials [][2]string) (ConnectionView, error) {
	form, err := s.catalogKeyItem(ctx, c, id)
	if err != nil {
		return ConnectionView{}, err
	}
	if form.Template == nil {
		return ConnectionView{}, &domain.Invalid{Msg: "This catalog API connects by signing in"}
	}
	values := map[string]string{}
	for _, kv := range credentials {
		values[kv[0]] = kv[1]
	}
	if len(values) != len(credentials) {
		return ConnectionView{}, &domain.Invalid{Msg: "A field was given twice"}
	}
	headers, query, err := form.Template.Credentials(values)
	if err != nil {
		return ConnectionView{}, invalid(err)
	}
	spec := form.Item.Spec
	in := ConnectionCreate{Name: s.catalogConnectionName(ctx, c, form.Item.ID, form.Item.Name), Description: form.Item.Description}
	if openapispec.Truthy(spec["base_url"]) {
		in.BaseURL = oaPyStr(spec["base_url"])
	}
	if u, ok := spec["spec_url"].(string); ok {
		in.SpecURL = &u
	}
	if content, ok := spec["spec_content"].(map[string]any); ok {
		in.SpecContent = content
	}
	for _, h := range headers {
		in.Headers = append(in.Headers, HeaderIn{Name: h.Name, Value: h.Value})
	}
	for _, q := range query {
		in.Query = append(in.Query, QueryIn{Name: q.Name, Secret: true, Value: q.Value})
	}
	itemID := form.Item.ID
	return s.CreateConnection(ctx, c, in, &itemID)
}

// ConnectCatalogForCustomers is a new connection from a catalog API that signs
// in, which works through the accounts of an app's customers from the start:
// nobody signs in to it here. They sign in with app when it is given, else with
// the platform's OAuth app.
func (s *Service) ConnectCatalogForCustomers(ctx context.Context, c authn.Caller, id uuid.UUID, app CustomOAuthApp) (ConnectionView, error) {
	form, err := s.catalogKeyItem(ctx, c, id)
	if err != nil {
		return ConnectionView{}, err
	}
	if form.Template != nil {
		return ConnectionView{}, &domain.Invalid{Msg: "This catalog API connects with a key, so customers cannot sign in to it"}
	}
	if s.d.OAuthStore == nil {
		return ConnectionView{}, &domain.Unavailable{Msg: "OAuth connect is not available"}
	}
	t, err := s.catalogTarget(ctx, c, id)
	if err != nil {
		return ConnectionView{}, err
	}
	p, err := t.profile(ctx)
	if err != nil {
		return ConnectionView{}, err
	}
	scopes, err := p.requestedScopes(nil, false)
	if err != nil {
		return ConnectionView{}, &domain.Invalid{Msg: err.Error()}
	}
	mode := "auto"
	if app != (CustomOAuthApp{}) {
		mode = "custom"
	}
	m, err := s.mintSignIn(ctx, c, t, p, mode, app, scopes)
	if err == nil {
		err = s.openToCustomers(ctx, c, m)
	}
	if err != nil {
		if m.connID != uuid.Nil {
			if undo := s.DeleteConnection(context.WithoutCancel(ctx), c, m.connID); undo != nil {
				s.d.Log.ErrorContext(ctx, "Could not remove a half-made connection", "connection_id", m.connID, "error", undo)
			}
		}
		return ConnectionView{}, err
	}
	return s.GetConnection(ctx, c, m.connID)
}

func (s *Service) openToCustomers(ctx context.Context, c authn.Caller, m mintedSignIn) error {
	return s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, sess db.Session) error {
		attached, err := s.d.OAuthStore.AttachConnectionAuth(ctx, sess, m.connID, uuid.MustParse(m.auth.ID), s.d.Now())
		if err != nil {
			return err
		}
		if attached == "" {
			return domain.ErrConnectionNotFound()
		}
		ok, err := s.d.Accounts.SetMode(ctx, sess, m.connID, domain.AccountsEndUser, s.d.Now())
		if err == nil && !ok {
			err = domain.ErrConnectionNotFound()
		}
		return err
	})
}

// catalogConnectionName names a new connection from a catalog item: the
// item's name for the first, "<name> N" once the caller already reads some,
// so a second account is never mistaken for the first. The name is a
// convenience: when the connections cannot be read, the connect goes on
// under the item's name.
func (s *Service) catalogConnectionName(ctx context.Context, c authn.Caller, itemID uuid.UUID, base string) string {
	existing, err := s.CatalogConnections(ctx, c, []string{itemID.String()})
	if err != nil {
		s.d.Log.WarnContext(ctx, "Could not read the catalog item's connections to name a new one; using the item's name",
			"catalog_item_id", itemID, "error", err)
		return base
	}
	names := make([]string, 0, len(existing[itemID.String()]))
	for _, e := range existing[itemID.String()] {
		names = append(names, e.Name)
	}
	return nextConnectionName(base, names)
}

// nextConnectionName is base when nothing is made from the item yet, else
// "base N" from N = one past the count, skipping a name already taken.
func nextConnectionName(base string, existing []string) string {
	if len(existing) == 0 {
		return base
	}
	taken := make(map[string]bool, len(existing))
	for _, n := range existing {
		taken[n] = true
	}
	for n := len(existing) + 1; ; n++ {
		if name := base + " " + strconv.Itoa(n); !taken[name] {
			return name
		}
	}
}
