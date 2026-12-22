package handlers

import (
	"errors"
	"io"
	"net/http"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/service"
)

const tarType = "application/x-tar"

// pullFiles answers the tar of the files an MCP server keeps between runs;
// 204 when it has none yet.
func pullFiles(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	files, err := svc.PullFiles(r.Context(), c, pathID(r, "connection_id"))
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	if files == nil {
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	w.Header().Set("Content-Type", tarType)
	w.Header().Set("Content-Disposition", `attachment; filename="files.tar"`)
	w.WriteHeader(http.StatusOK)
	_, err = w.Write(files)
	return err
}

// keepTaskFiles keeps the files of the server a task runs now.
func keepTaskFiles(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	err = svc.KeepTaskFiles(r.Context(), c, pathID(r, "connection_id"), pathID(r, "task_id").String())
	if refusal := (*service.ProxyRefusal)(nil); errors.As(err, &refusal) {
		return httpx.HTTPError(refusal.Status, refusal.Detail)
	}
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// pushFiles replaces those files with the tar in the body, within the edge's body limit.
func pushFiles(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	archive, err := io.ReadAll(r.Body)
	if tooLarge := (*http.MaxBytesError)(nil); errors.As(err, &tooLarge) {
		return httpx.HTTPError(http.StatusRequestEntityTooLarge, "the archive is too large")
	}
	if err != nil {
		return err
	}
	if err := svc.PushFiles(r.Context(), c, pathID(r, "connection_id"), archive); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
