package handlers

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/domain"
)

func TestADeploymentWithoutDataPlanesSaysSo(t *testing.T) {
	e, ok := MapError(fmt.Errorf("create join token: %w", domain.ErrOff))
	if !ok || e.Status != http.StatusConflict || !strings.Contains(e.Detail, "data planes are not enabled on this deployment") {
		t.Fatalf("%v %+v", ok, e)
	}
}
