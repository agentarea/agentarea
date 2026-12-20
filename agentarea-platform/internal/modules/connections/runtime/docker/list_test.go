package docker

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"testing"
)

func TestInstancesListsTheContainersCarryingALabel(t *testing.T) {
	r := &fakeRunner{handle: func(args []string) reply {
		if args[0] == "ps" && slices.Contains(args, "label=agentarea.io/dataplane-id=m-1") {
			return reply{stdout: "i-1\ni-2\n\ni-1\n"}
		}
		return reply{err: exitErr()}
	}}
	b, err := NewWithRunner(testConfig(), r, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	got, err := b.Instances(context.Background(), "agentarea.io/dataplane-id", "m-1")
	if err != nil || !slices.Equal(got, []string{"i-1", "i-2"}) {
		t.Fatalf("%v %v (%s)", got, err, strings.TrimSpace(r.joined()))
	}
}
