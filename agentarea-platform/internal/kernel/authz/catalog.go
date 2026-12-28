package authz

// Permission is a right the code checks by name (ADR-0066): the name the API
// speaks, the graph relation that answers it, and the type of object it is
// checked on. Roles grant permissions; the code asks only for permissions.
type Permission struct {
	Name       string
	Relation   string
	ObjectType string
}

// Catalog is every permission checked by name.
func Catalog() []Permission {
	return []Permission{
		{Name: "connections.get", Relation: ConnectionsGet, ObjectType: TypeResource},
		{Name: "connections.tools.callReadOnly", Relation: ConnectionsToolsCallReadOnly, ObjectType: TypeResource},
		{Name: "connections.tools.call", Relation: ConnectionsToolsCall, ObjectType: TypeResource},
		{Name: "dataplanes.manage", Relation: DataplanesManage, ObjectType: TypeWorkspace},
		{Name: "workspaces.archive", Relation: WorkspacesArchive, ObjectType: TypeWorkspace},
	}
}
