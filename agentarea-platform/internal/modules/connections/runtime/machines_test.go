package runtime

import (
	"errors"
	"testing"
)

func TestMemoryLimitReadsDockerAndKubernetesSizes(t *testing.T) {
	for raw, want := range map[string]int64{"": 0, "1g": 1 << 30, "2Gi": 2 << 30, "512Mi": 512 << 20, "300m": 300 << 20, "64k": 64 << 10, "1024b": 1024, "4096": 4096, "1.5Gi": 3 << 29, "0.5g": 1 << 29} {
		js := map[string]any{}
		if raw != "" {
			js["resources"] = map[string]any{"limits": map[string]any{"memory": raw}}
		}
		if got, err := memoryLimit(js); err != nil || got != want {
			t.Errorf("%q: %d, %v; want %d", raw, got, err, want)
		}
	}
	for _, raw := range []string{"i", "lots", "-1g", "99999999999999999g", "NaNg", "Infm", "0.1b"} {
		js := map[string]any{"resources": map[string]any{"limits": map[string]any{"memory": raw}}}
		var refused *SpecRefusedError
		if _, err := memoryLimit(js); !errors.As(err, &refused) {
			t.Errorf("%q: %v", raw, err)
		}
	}
}
