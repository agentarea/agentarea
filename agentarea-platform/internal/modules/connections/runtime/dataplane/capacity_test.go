package dataplane

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
	dataplanesapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
)

const meminfo = `MemTotal:       16303428 kB
MemFree:          812344 kB
MemAvailable:    9876544 kB
Buffers:          123456 kB
`

func TestMemInfoReadsTotalAndAvailableMemory(t *testing.T) {
	total, available, err := MemInfo(strings.NewReader(meminfo))
	if err != nil || total != 16303428*1024 || available != 9876544*1024 {
		t.Fatalf("total %d, available %d, %v", total, available, err)
	}
	if _, _, err := MemInfo(strings.NewReader("MemTotal: 1 kB\n")); err == nil {
		t.Fatal("a meminfo without MemAvailable was read")
	}
}

func TestTheHostReportsItsCapacityBehindItsToken(t *testing.T) {
	b := &fakeBackend{reserve: workload.Reservation{MemoryBytes: 512 << 20}}
	h, err := NewHost(HostConfig{ID: "dp-1", Token: testToken, Capacity: func(ctx context.Context) (dataplanesapi.Capacity, error) {
		return HostCapacity(ctx, strings.NewReader(meminfo), 4, b)
	}}, b, quiet(), nil)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, dataplanesapi.CapacityPath, nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("without the token: %d", rec.Code)
	}
	req := httptest.NewRequest(http.MethodGet, dataplanesapi.CapacityPath, nil)
	req.Header.Set("Authorization", "Bearer "+testToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var c dataplanesapi.Capacity
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &c) != nil {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	want := dataplanesapi.Capacity{MemoryTotalBytes: 16303428 * 1024, MemoryAvailableBytes: 9876544 * 1024, DefaultMemoryBytes: 512 << 20, CPUs: 4}
	if c != want {
		t.Fatalf("capacity %+v, want %+v", c, want)
	}
}

func TestAHostWithoutACapacityAnswersNotFound(t *testing.T) {
	h := newTestHost(t, &fakeBackend{}, nil)
	req := httptest.NewRequest(http.MethodGet, dataplanesapi.CapacityPath, nil)
	req.Header.Set("Authorization", "Bearer "+testToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("%d", rec.Code)
	}
}
