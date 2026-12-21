package dataplane

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
	dataplanesapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
)

// MemInfoPath is where Linux reports the host's memory.
const MemInfoPath = "/proc/meminfo"

// MemInfo reads the total and available memory, in bytes, from the text of
// /proc/meminfo.
func MemInfo(r io.Reader) (total, available int64, err error) {
	sc := bufio.NewScanner(r)
	found := 0
	for sc.Scan() {
		key, rest, ok := strings.Cut(sc.Text(), ":")
		if !ok || (key != "MemTotal" && key != "MemAvailable") {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) != 2 || fields[1] != "kB" {
			return 0, 0, fmt.Errorf("meminfo %s is not a kB count: %q", key, rest)
		}
		kb, err := strconv.ParseInt(fields[0], 10, 64)
		if err != nil || kb < 0 || kb > (1<<53) {
			return 0, 0, fmt.Errorf("meminfo %s is not a kB count: %q", key, rest)
		}
		if key == "MemTotal" {
			total = kb * 1024
		} else {
			available = kb * 1024
		}
		found++
	}
	if err := sc.Err(); err != nil {
		return 0, 0, fmt.Errorf("read meminfo: %w", err)
	}
	if found != 2 || total == 0 {
		return 0, 0, fmt.Errorf("meminfo names no MemTotal and MemAvailable")
	}
	return total, available, nil
}

// HostCapacity is a machine's capacity: its memory as meminfo says, its
// CPUs, and the memory limit backend gives a workload that sets none.
func HostCapacity(ctx context.Context, meminfo io.Reader, cpus int, backend workload.Backend) (dataplanesapi.Capacity, error) {
	total, available, err := MemInfo(meminfo)
	if err != nil {
		return dataplanesapi.Capacity{}, err
	}
	res, err := backend.Reservation(ctx)
	if err != nil {
		return dataplanesapi.Capacity{}, fmt.Errorf("the default workload size: %w", err)
	}
	return dataplanesapi.Capacity{MemoryTotalBytes: total, MemoryAvailableBytes: available, DefaultMemoryBytes: res.MemoryBytes, CPUs: cpus}, nil
}

func (h *host) capacity(w http.ResponseWriter, r *http.Request) {
	c, err := h.cfg.Capacity(r.Context())
	if err != nil {
		h.log.Error("data plane failed to report its capacity", "error", err)
		writeError(w, http.StatusInternalServerError, "the machine could not read its capacity")
		return
	}
	writeJSON(w, http.StatusOK, c)
}
