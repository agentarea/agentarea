package store

import (
	"context"
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/money"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
)

func TestADeclaredMediaSpecKeepsWhatAnImageOrASecondOfVideoCosts(t *testing.T) {
	ctx := context.Background()
	pool := openPool(t)
	s := session(t, pool)
	now := time.Now().Truncate(time.Microsecond)
	pid := insertProvider(t, pool, "P")
	image, video := money.MustParse("0.04"), money.MustParse("0.1")
	id, err := Platform{}.DeclareModelSpec(ctx, s, pid, "u", api.DeclaredModelSpec{ModelName: "img", DisplayName: "Img", Kind: "image",
		ContextWindow: 4096, OutputCostPerImage: &image}, now)
	if err != nil {
		t.Fatal(err)
	}
	vid, err := Platform{}.DeclareModelSpec(ctx, s, pid, "u", api.DeclaredModelSpec{ModelName: "vid", DisplayName: "Vid", Kind: "video",
		ContextWindow: 4096, OutputCostPerVideoPerSecond: &video}, now)
	if err != nil {
		t.Fatal(err)
	}
	st := Specs{}
	if m, _, err := st.OwnModelSpec(ctx, s, id); err != nil || m.Kind != "image" || m.OutputCostPerImage == nil || !m.OutputCostPerImage.Equal(image) {
		t.Fatalf("image spec = %+v %v", m, err)
	}
	if m, _, err := st.OwnModelSpec(ctx, s, vid); err != nil || m.OutputCostPerVideoPerSecond == nil || !m.OutputCostPerVideoPerSecond.Equal(video) {
		t.Fatalf("video spec = %+v %v", m, err)
	}
	dearer := money.MustParse("0.05")
	if _, err := (Platform{}).DeclareModelSpec(ctx, s, pid, "u", api.DeclaredModelSpec{ModelName: "img", DisplayName: "Img", Kind: "image",
		ContextWindow: 4096, OutputCostPerImage: &dearer}, now); err != nil {
		t.Fatal(err)
	}
	if m, _, _ := st.OwnModelSpec(ctx, s, id); !m.OutputCostPerImage.Equal(dearer) {
		t.Fatalf("redeclared price = %v", m.OutputCostPerImage)
	}
}
