package authz

import (
	"context"
	"slices"
	"testing"
)

func TestReadableOfAsksAboutEachObjectItselfNeverItsWorkspace(t *testing.T) {
	ctx := context.Background()
	g := newMem()
	member, guest := UserSubject("member"), UserSubject("guest")
	// Reading the root project decides nothing here: a row the graph does not
	// place under it (a drifted tuple) must not be shown on the root's word.
	g.tuples[Tuple{User: member, Relation: CanRead, Object: RootProject("ws")}] = true
	for _, id := range []string{"a", "c"} {
		g.tuples[Tuple{User: member, Relation: CanRead, Object: ObjectRef(TypeResource, id)}] = true
	}
	g.tuples[Tuple{User: guest, Relation: CanRead, Object: ObjectRef(TypeResource, "b")}] = true
	ids := []string{"a", "b", "c"}

	if got, err := ReadableOf(ctx, g, member, ids); err != nil || !slices.Equal(got, []string{"a", "c"}) {
		t.Fatalf("member reads %v %v, want [a c]", got, err)
	}
	if got, err := ReadableOf(ctx, g, guest, ids); err != nil || !slices.Equal(got, []string{"b"}) {
		t.Fatalf("guest reads %v %v, want [b]", got, err)
	}
	if got, err := ReadableOf(ctx, g, guest, nil); err != nil || len(got) != 0 {
		t.Fatalf("no ids read %v %v", got, err)
	}
}
