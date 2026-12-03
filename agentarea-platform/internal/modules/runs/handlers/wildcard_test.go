package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestAFilePathIsDecodedHoweverTheClientEncodedIt(t *testing.T) {
	for sent, want := range map[string]string{
		"/f/outputs/estimate%20(2).json":                 "outputs/estimate (2).json",
		"/f/outputs/estimate%20%282%29.json":             "outputs/estimate (2).json",
		"/f/outputs/estimate.json":                       "outputs/estimate.json",
		"/f/outputs/100%2525%20(1).txt":                  "outputs/100%25 (1).txt",
		"/f/outputs/%D1%81%D0%BC%D0%B5%D1%82%D0%B0.json": "outputs/смета.json",
	} {
		var got string
		r := chi.NewRouter()
		r.Get("/f/*", func(_ http.ResponseWriter, req *http.Request) {
			var err error
			if got, err = wildcardPath(req); err != nil {
				t.Errorf("%s: %v", sent, err)
			}
		})
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, sent, nil))
		if got != want {
			t.Errorf("%s: got %q, want %q", sent, got, want)
		}
	}
}
