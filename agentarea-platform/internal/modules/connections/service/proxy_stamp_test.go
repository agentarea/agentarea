package service

import (
	"errors"
	"net/http"
	"testing"
)

func TestProxiedCallOutcome(t *testing.T) {
	call := []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_project_snapshot"}}`)
	list := []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	for _, tc := range []struct {
		name    string
		body    []byte
		status  int
		sendErr error
		called  bool
		failure string
	}{
		{"a tool call that answered", call, http.StatusOK, nil, true, ""},
		{"a tool call the server refused", call, http.StatusInternalServerError, nil, true, "HTTP 500"},
		{"a tool call that never reached the server", call, 0, errors.New("dial tcp: refused"), true, "dial tcp: refused"},
		{"a request that calls no tool", list, http.StatusOK, nil, false, ""},
		{"a body that is not JSON", []byte("x"), http.StatusOK, nil, false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called, failure := ProxiedCallOutcome(tc.body, tc.status, tc.sendErr)
			if called != tc.called || failure != tc.failure {
				t.Fatalf("got (%v, %q), want (%v, %q)", called, failure, tc.called, tc.failure)
			}
		})
	}
}
