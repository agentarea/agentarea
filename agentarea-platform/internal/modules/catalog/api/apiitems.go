package api

import (
	"context"
	"errors"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
)

// APIItem is a one-click API catalog item (CatalogApiItem).
type APIItem struct {
	ID string
	// ExternalID is the catalog id billing and caps know a connection made from it by.
	ExternalID  string
	Name        string
	Description *string
	// Spec is the item's spec, numbers kept as written (json.Number).
	Spec map[string]any
}

// Errors of APIItems.APIItem; their texts are Python's.
var (
	ErrAPIItemNotFound = errors.New("Catalog connection not found")                   //nolint:staticcheck // Python's detail
	ErrNotAPIItem      = errors.New("Catalog item is not a one-click API connection") //nolint:staticcheck // Python's detail
	// ErrAPIItemRetired: an API item whose registry was switched off. A
	// connection made from it keeps working, but nothing can be signed in to
	// or made from it again.
	ErrAPIItemRetired = errors.New("The catalog entry this connection was made from has been retired. Create the connection again from the catalog.") //nolint:staticcheck // a sentence shown to the person
)

// APIItems is what connections reads of one-click API catalog items.
type APIItems interface {
	// APIItem is load_catalog_api_item: ErrAPIItemNotFound when no item has
	// the id, ErrAPIItemRetired when it is an openapi item of a switched-off
	// mcp_servers registry, ErrNotAPIItem unless it is an openapi item of an
	// active one.
	APIItem(ctx context.Context, ws scope.Workspace, id string) (APIItem, error)
	// ItemIcons is the logo URL of each item of ids that has one, by item id.
	ItemIcons(ctx context.Context, ws scope.Workspace, ids []string) (map[string]string, error)
}
