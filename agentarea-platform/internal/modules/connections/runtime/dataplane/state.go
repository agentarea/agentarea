package dataplane

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
)

const (
	// maxState bounds an archive on the wire: the largest state and tar's own blocks.
	maxState     = workload.MaxStateBytes + 32<<20
	stateTimeout = time.Minute
)

var _ workload.Stateful = (*Client)(nil)

func (h *host) stateful(w http.ResponseWriter, r *http.Request) (workload.Stateful, bool) {
	if _, ok := h.owned(w, r); !ok {
		return nil, false
	}
	s, ok := h.backend.(workload.Stateful)
	if !ok {
		writeError(w, http.StatusNotImplemented, workload.ErrStateUnsupported.Error())
	}
	return s, ok
}

// restore puts the request's archive into a created workload and starts it.
func (h *host) restore(w http.ResponseWriter, r *http.Request) {
	s, ok := h.stateful(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	state, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxState))
	if err != nil {
		writeError(w, http.StatusBadRequest, "reading the workload's files: "+err.Error())
		return
	}
	if err := s.Restore(r.Context(), id, state); err != nil {
		h.log.Error("data plane failed to restore an instance's files", "instance_id", id, "error", err)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// save stops the workload and answers with the files it keeps.
func (h *host) save(w http.ResponseWriter, r *http.Request) {
	h.sendState(w, r, workload.Stateful.Save)
}

// peek answers with them and leaves the workload running.
func (h *host) peek(w http.ResponseWriter, r *http.Request) {
	h.sendState(w, r, workload.Stateful.Peek)
}

func (h *host) sendState(w http.ResponseWriter, r *http.Request, read func(workload.Stateful, context.Context, string) ([]byte, error)) {
	s, ok := h.stateful(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	state, err := read(s, r.Context(), id)
	if err != nil {
		h.log.Error("data plane failed to save an instance's files", "instance_id", id, "error", err)
		if refused := (*workload.StateError)(nil); errors.As(err, &refused) {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error(), "reason": refused.Reason})
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if state == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "application/x-tar")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(state); err != nil {
		h.log.Warn("sending an instance's files failed", "instance_id", id, "error", err)
	}
}

// Restore reaches a data plane that keeps files; an older one has no such
// route, and its workload is not started without them.
func (c *Client) Restore(ctx context.Context, instanceID string, state []byte) error {
	_, err := c.state(ctx, http.MethodPut, instancePath(instanceID)+"/state", state)
	return err
}

// Save reports a missing instance as workload.ErrNotFound.
func (c *Client) Save(ctx context.Context, instanceID string) ([]byte, error) {
	return c.readState(ctx, http.MethodPost, instanceID, "/state/save")
}

// Peek reports a missing instance as workload.ErrNotFound.
func (c *Client) Peek(ctx context.Context, instanceID string) ([]byte, error) {
	return c.readState(ctx, http.MethodGet, instanceID, "/state")
}

func (c *Client) readState(ctx context.Context, method, instanceID, route string) ([]byte, error) {
	out, err := c.state(ctx, method, instancePath(instanceID)+route, nil)
	if statusOf(err) != http.StatusNotFound {
		return out, err
	}
	// 404 is a missing workload or a missing route: only the status tells.
	if _, serr := c.Status(ctx, instanceID); serr != nil {
		return nil, serr
	}
	return nil, err
}

func (c *Client) state(ctx context.Context, method, path string, body []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, stateTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, c.base.String()+path, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("building data-plane request: %w", err)
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	req.Header.Set("Content-Type", "application/x-tar")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("calling data plane %s %s: %w", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	out, err := io.ReadAll(io.LimitReader(resp.Body, maxState+1))
	if err != nil {
		return nil, fmt.Errorf("reading data-plane response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		re := &ResponseError{Status: resp.StatusCode, Method: method, Path: path, Body: strings.TrimSpace(string(out[:min(len(out), maxReason)]))}
		if resp.StatusCode == http.StatusUnprocessableEntity {
			var refused struct {
				Reason string `json:"reason"`
			}
			if json.Unmarshal(out, &refused) == nil && refused.Reason != "" {
				return nil, &workload.StateError{Reason: refused.Reason[:min(len(refused.Reason), maxReason)]}
			}
		}
		// An older agent has PUT on this path and no GET: 405.
		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusNotImplemented || resp.StatusCode == http.StatusMethodNotAllowed {
			re.Reason = "this machine's agent cannot keep an MCP server's files; update it"
			return nil, errors.Join(workload.ErrStateUnsupported, re)
		}
		return nil, re
	}
	if resp.StatusCode == http.StatusNoContent {
		return nil, nil
	}
	if len(out) > maxState {
		return nil, &workload.StateError{Reason: fmt.Sprintf("larger than %d MiB", workload.MaxStateBytes>>20)}
	}
	return out, nil
}
