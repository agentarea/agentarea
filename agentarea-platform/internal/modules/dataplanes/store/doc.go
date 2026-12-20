// Package store of dataplanes: join tokens, machines and the workspace's
// execution setting. Workspace rows go through a db.Session; the two reads a
// machine makes before it has a workspace (a join token, a key) go through
// db.Global. Queries in queries/*.sql name only tables this module owns.
package store
