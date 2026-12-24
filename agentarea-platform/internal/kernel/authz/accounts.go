package authz

import (
	"context"

	"github.com/google/uuid"
)

// EndUserSubject is "EndUser:<id>" of the person an app of workspaceID knows as
// externalID. The id is derived from both: an app's own id may hold characters
// the graph refuses, and two workspaces may give theirs the same one.
func EndUserSubject(workspaceID, externalID string) string {
	return ObjectRef(TypeEndUser, uuid.NewSHA1(uuid.NameSpaceOID, []byte("end-user\x00"+workspaceID+"\x00"+externalID)).String())
}

// AccountTuples give an end user their account behind a connection.
func AccountTuples(accountID, connectionID, endUser string) []Tuple {
	object := ObjectRef(TypeConnectionAccount, accountID)
	return []Tuple{
		{User: ObjectRef(TypeResource, connectionID), Relation: RelConnection, Object: object},
		{User: endUser, Relation: RelOwner, Object: object},
	}
}

// GrantAccount writes AccountTuples.
func GrantAccount(ctx context.Context, w Writer, accountID, connectionID, endUser string) error {
	for _, t := range AccountTuples(accountID, connectionID, endUser) {
		if _, err := WriteIdempotent(ctx, w, t); err != nil {
			return err
		}
	}
	return nil
}

// RevokeAccount deletes AccountTuples.
func RevokeAccount(ctx context.Context, w Writer, accountID, connectionID, endUser string) error {
	for _, t := range AccountTuples(accountID, connectionID, endUser) {
		if _, err := DeleteIdempotent(ctx, w, t); err != nil {
			return err
		}
	}
	return nil
}
