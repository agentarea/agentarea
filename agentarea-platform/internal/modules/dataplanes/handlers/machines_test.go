package handlers

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type limiter struct {
	refuse map[string]bool
	err    error
	taken  []string
}

func (l *limiter) Take(_ context.Context, scope, _ string, _ int) (bool, int, error) {
	l.taken = append(l.taken, scope)
	if l.err != nil {
		return false, 0, l.err
	}
	if l.refuse[scope] {
		return false, 7, nil
	}
	return true, 0, nil
}

func joinWith(l *limiter) *httptest.ResponseRecorder {
	m := Machines{Limiter: l, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	w := httptest.NewRecorder()
	m.join(w, httptest.NewRequest(http.MethodPost, "/v1/dataplanes/join", strings.NewReader(`{"token":"aadpj_x","name":"box-1"}`)))
	return w
}

func TestJoinIsThrottledPerAddressAndPerToken(t *testing.T) {
	for _, scope := range []string{joinAddressScope, joinTokenScope} {
		w := joinWith(&limiter{refuse: map[string]bool{scope: true}})
		if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "7" {
			t.Fatalf("%s: %d %q", scope, w.Code, w.Header().Get("Retry-After"))
		}
	}
}

func TestJoinIsRefusedWhenItCannotBeThrottled(t *testing.T) {
	if w := joinWith(&limiter{err: errors.New("redis down")}); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("an unreachable limiter let a join through: %d", w.Code)
	}
}
