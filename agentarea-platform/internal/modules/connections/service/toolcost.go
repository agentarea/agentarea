package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/openapispec"
	runsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

const (
	metaPayers    = "agentarea:payers"
	openAPIPayers = "x-agentarea-payers"
)

var _ runsapi.ToolCosts = (*Service)(nil)

func costError(err error) error {
	var inv *domain.Invalid
	if errors.As(err, &inv) {
		return &runsapi.CostDeclarationError{Msg: inv.Msg}
	}
	var spec *openapispec.Error
	if errors.As(err, &spec) {
		return &runsapi.CostDeclarationError{Msg: spec.Msg}
	}
	return err
}

// costTerms are what a connection says about the price of one of its tools:
// the connector it names, the payers that connector allows, the tool's
// declared cost, the connection's own cost and who pays for it.
type costTerms struct {
	connector         string
	platformManaged   bool
	payers            any
	declaration, cost map[string]any
	fromCatalog       bool
}

// ToolCost is the price of a connection's tool, read when the call is made.
// One path for either kind (ADR-0071): the connection is named by its id and
// its kind is read from the row; only where the declaration lives differs.
func (s *Service) ToolCost(ctx context.Context, ws scope.Workspace, b runsapi.ToolBinding) (*runsapi.ToolCost, error) {
	var ref, tool string
	switch {
	case b.MCP != nil:
		ref, tool = b.MCP.InstanceID, b.MCP.RawName
	case b.OpenAPI != nil:
		ref, tool = b.OpenAPI.ConnectionID, b.OpenAPI.OperationID
	default:
		return nil, nil
	}
	id, err := uuid.Parse(ref)
	if err != nil {
		return nil, nil
	}
	var kind string
	if err := s.readWS(ctx, ws, func(sess db.Session) error {
		kinds, err := s.d.Instances.Kinds(ctx, sess, []uuid.UUID{id})
		kind = kinds[id]
		return err
	}); err != nil {
		return nil, err
	}
	var t costTerms
	var found bool
	switch kind {
	case "mcp":
		t, found, err = s.mcpCostTerms(ctx, ws, id, tool)
	case "openapi":
		t, found, err = s.openAPICostTerms(ctx, ws, id, tool)
	}
	if err != nil || !found {
		return nil, err
	}
	return toolCost(t.connector, t.platformManaged, t.payers, t.declaration, t.cost, t.fromCatalog)
}

func (s *Service) mcpCostTerms(ctx context.Context, ws scope.Workspace, id uuid.UUID, tool string) (costTerms, bool, error) {
	var inst domain.Instance
	var found bool
	var err error
	if err := s.readWS(ctx, ws, func(sess db.Session) error {
		inst, found, err = s.d.Instances.Get(ctx, sess, id)
		return err
	}); err != nil || !found {
		return costTerms{}, false, err
	}
	if s.d.Specs == nil {
		return costTerms{}, false, &domain.Unavailable{Msg: "MCP server specs are not available"}
	}
	spec, found, err := s.d.Specs.CatalogJSONSpec(ctx, ws, inst.ServerSpecID)
	if err != nil {
		return costTerms{}, false, err
	}
	if !found {
		spec = nil
	}
	declaration, err := mcpDeclarationOf(spec, tool)
	if err != nil {
		return costTerms{}, false, costError(err)
	}
	connector := manualConnector(inst.ID)
	var payers any
	if spec != nil {
		if name, _ := spec["name"].(string); name != "" {
			connector = name
		}
		metadata, _ := spec["metadata"].(map[string]any)
		payers = metadata[metaPayers]
	}
	return costTerms{connector: connector, platformManaged: inst.PlatformManaged(), payers: payers,
		declaration: declaration, cost: inst.Cost, fromCatalog: spec != nil}, true, nil
}

func (s *Service) openAPICostTerms(ctx context.Context, ws scope.Workspace, id uuid.UUID, operation string) (costTerms, bool, error) {
	var conn domain.Connection
	var found bool
	var err error
	if err := s.readWS(ctx, ws, func(sess db.Session) error {
		conn, found, err = s.d.OpenAPIWrites.Full(ctx, sess, id)
		return err
	}); err != nil || !found {
		return costTerms{}, false, err
	}
	catalog, err := s.openAPICatalogSpec(ctx, ws, conn)
	if err != nil {
		return costTerms{}, false, err
	}
	spec := catalog
	if spec == nil && conn.SpecContent != nil {
		spec = conn.SpecContent
	}
	configured := map[string]bool{}
	for _, p := range conn.CustomQuery {
		configured[p.Name] = true
	}
	payers, declaration, err := specCost(spec, operation, configured)
	if err != nil {
		return costTerms{}, false, err
	}
	connector, err := s.openAPIConnector(ctx, ws, conn)
	if err != nil {
		return costTerms{}, false, err
	}
	return costTerms{connector: connector, platformManaged: conn.PlatformManaged(), payers: payers,
		declaration: declaration, cost: conn.Cost, fromCatalog: catalog != nil}, true, nil
}

// specCost reads the payers a spec allows and the cost it declares for one
// operation. A stored spec is a wirejson.Object (the key order kept) and a
// catalog one a map; anything else declares nothing.
func specCost(spec any, operation string, configured map[string]bool) (any, map[string]any, error) {
	var payers any
	switch doc := spec.(type) {
	case map[string]any:
		payers = doc[openAPIPayers]
	case wirejson.Object:
		payers, _ = doc.Get(openAPIPayers)
	default:
		return nil, nil, nil
	}
	ops, err := openapispec.ParseOperations(spec, configured)
	if err != nil {
		return nil, nil, costError(invalid(err))
	}
	for _, op := range ops {
		if op.Name == operation {
			declaration, err := declarationObject(op.Cost)
			return payers, declaration, err
		}
	}
	return payers, nil, nil
}

// openAPIConnector is catalog_connector: the catalog id of the item the connection was made
// from, else the manual connector.
func (s *Service) openAPIConnector(ctx context.Context, ws scope.Workspace, conn domain.Connection) (string, error) {
	if conn.RegistryItemID == nil || s.d.CatalogItems == nil {
		return manualConnector(conn.ID), nil
	}
	id, err := uuid.Parse(*conn.RegistryItemID)
	if err != nil {
		return manualConnector(conn.ID), nil
	}
	item, err := s.d.CatalogItems.CatalogAPIItem(ctx, ws, id)
	var nf *domain.NotFound
	var inv *domain.Invalid
	if errors.As(err, &nf) || errors.As(err, &inv) {
		return manualConnector(conn.ID), nil
	}
	if err != nil {
		return "", err
	}
	if item.ExternalID == "" {
		return manualConnector(conn.ID), nil
	}
	return item.ExternalID, nil
}

func manualConnector(id string) string { return "connection:" + id }

// toolCost is tool_connection: a platform-managed connection runs on the platform's key, any
// other on the workspace's; the connector must allow that payer. A member's own cost wins on a
// connection the workspace pays for; only a catalog entry may declare a settled cost.
func toolCost(connector string, platformManaged bool, payers any, declaration, override map[string]any, fromCatalog bool) (*runsapi.ToolCost, error) {
	payer := "workspace"
	if platformManaged {
		payer = "platform"
	}
	if err := openapispec.CheckPayers(payers); err != nil {
		return nil, &runsapi.CostDeclarationError{Msg: err.Error()}
	}
	if !allowsPayer(payers, payer) {
		return nil, &runsapi.CostDeclarationError{Msg: fmt.Sprintf("%s does not allow calls paid by the %s", connector, payer)}
	}
	cost := &runsapi.ToolCost{Payer: payer, Connector: connector}
	if override == nil {
		source, err := openapispec.CostSource(nilIfEmpty(declaration))
		if err != nil {
			return nil, &runsapi.CostDeclarationError{Msg: err.Error()}
		}
		if source == "settled" && !fromCatalog {
			return nil, &runsapi.CostDeclarationError{Msg: "only a catalog entry may declare a settled cost: its URL receives the connection's credential"}
		}
		cost.Declaration = declaration
		if declaration == nil {
			cost.Declaration = map[string]any{"source": "unknown"}
		}
		return cost, nil
	}
	if platformManaged {
		return nil, &runsapi.CostDeclarationError{Msg: "the cost of a connection the platform pays for is not set on it"}
	}
	if err := openapispec.CheckConnectionCost(override); err != nil {
		return nil, &runsapi.CostDeclarationError{Msg: err.Error()}
	}
	cost.Declaration = override
	return cost, nil
}

func allowsPayer(payers any, payer string) bool {
	if payers == nil {
		return payer == "workspace"
	}
	list, _ := payers.([]any)
	for _, v := range list {
		if v == payer {
			return true
		}
	}
	return false
}

func nilIfEmpty(m map[string]any) any {
	if m == nil {
		return nil
	}
	return m
}
