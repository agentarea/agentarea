package dataplane

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

type listingBackend struct {
	fakeBackend
	label, value string
}

func (l *listingBackend) Instances(_ context.Context, label, value string) ([]string, error) {
	l.label, l.value = label, value
	return []string{"i-1", "i-2"}, nil
}

func TestTheHostListsOnlyTheWorkloadsItOwns(t *testing.T) {
	b := &listingBackend{}
	h := newTestHost(t, b, nil)
	if rec := call(t, h, http.MethodGet, "/dataplane/v1/instances", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("listed without the token: %d", rec.Code)
	}
	rec := call(t, h, http.MethodGet, "/dataplane/v1/instances", testToken, nil)
	if rec.Code != http.StatusOK || b.label != OwnerLabel || b.value != "agent-1" {
		t.Fatalf("%d %s, asked %s=%s", rec.Code, rec.Body, b.label, b.value)
	}
	c := testClient(t, h)
	got, err := c.Instances(context.Background())
	if err != nil || !slices.Equal(got, []string{"i-1", "i-2"}) {
		t.Fatalf("%v %v", got, err)
	}
}

func TestAHostWhoseBackendCannotListSaysSo(t *testing.T) {
	rec := call(t, newTestHost(t, &fakeBackend{}, nil), http.MethodGet, "/dataplane/v1/instances", testToken, nil)
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("%d", rec.Code)
	}
}

func TestATransportThatAuthenticatesTakesNoToken(t *testing.T) {
	var seen string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"cpu":"1"}`))
	}))
	defer srv.Close()
	if _, err := NewClient(ClientConfig{BaseURL: srv.URL}, http.DefaultTransport); err == nil {
		t.Fatal("a client without a token was built without a transport that authenticates")
	}
	c, err := NewClient(ClientConfig{BaseURL: srv.URL, TransportAuthenticates: true}, http.DefaultTransport)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Reservation(context.Background()); err != nil {
		t.Fatal(err)
	}
	if seen != "" {
		t.Fatalf("the client sent %q", seen)
	}
	req := httptest.NewRequest(http.MethodPost, c.InstanceProxyURL("i-1"), nil)
	if !c.Authorize(req) || req.Header.Get("Authorization") != "" {
		t.Fatalf("authorize: %q", req.Header.Get("Authorization"))
	}
}
