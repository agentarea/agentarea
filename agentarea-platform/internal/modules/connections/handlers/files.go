package handlers

import (
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/service"
)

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

// pushFiles replaces those files with the tar in the body.
func pushFiles(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	return uploadFiles(w, r, svc.PushFiles)
}

// addFiles adds the files of the tar in the body to them.
func addFiles(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	return uploadFiles(w, r, svc.AddFiles)
}

// uploadFiles reads an archive within the edge's body limit.
func uploadFiles(w http.ResponseWriter, r *http.Request, store func(context.Context, authn.Caller, uuid.UUID, []byte) error) error {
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
	if err := store(r.Context(), c, pathID(r, "connection_id"), archive); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func clearFiles(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	if err := svc.ClearFiles(r.Context(), c, pathID(r, "connection_id")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
