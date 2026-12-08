package sandboxauth

import (
	"strings"
	"testing"
	"time"
)

func TestTokenBindsScopeWorkspaceTaskAndBody(t *testing.T) {
	secret := []byte(strings.Repeat("s", 48))
	now := time.Unix(1_900_000_000, 0).UTC()
	identity := Identity{WorkspaceID: "workspace-1", TaskID: "task-1"}
	digest := BodySHA256(nil)
	token, err := Sign(secret, ScopeExec, identity, digest, now, time.Minute, "0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(token, secret, ScopeExec, identity, digest, now); err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	for name, changed := range map[string]Identity{
		"workspace": {WorkspaceID: "workspace-2", TaskID: identity.TaskID},
		"task":      {WorkspaceID: identity.WorkspaceID, TaskID: "task-2"},
	} {
		t.Run(name, func(t *testing.T) {
			if err := Verify(token, secret, ScopeExec, changed, digest, now); err == nil {
				t.Fatal("changed identity was accepted")
			}
		})
	}
	if err := Verify(token, secret, ScopeFilesRead, identity, digest, now); err == nil {
		t.Fatal("changed scope was accepted")
	}
	if err := Verify(token, secret, ScopeExec, identity, BodySHA256([]byte("changed")), now); err == nil {
		t.Fatal("changed body was accepted")
	}
}

func TestTokenFailsClosedForMissingSecretAndExpiration(t *testing.T) {
	now := time.Unix(1_900_000_000, 0).UTC()
	identity := Identity{WorkspaceID: "workspace-1", TaskID: "task-1"}
	digest := BodySHA256([]byte("{}"))
	secret := []byte(strings.Repeat("s", 48))
	token, err := Sign(secret, ScopeExec, identity, digest, now, time.Second, "0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(token, nil, ScopeExec, identity, digest, now); err == nil {
		t.Fatal("missing secret was accepted")
	}
	if err := Verify(token, secret, ScopeExec, identity, digest, now.Add(2*time.Second)); err == nil {
		t.Fatal("expired token was accepted")
	}
}
