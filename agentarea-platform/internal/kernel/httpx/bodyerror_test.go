package httpx

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

type bodyBatch struct {
	MaxEvents *int `json:"max_events"`
}

type bodyUpdate struct {
	Name      *string    `json:"name"`
	Threshold *int       `json:"failure_threshold"`
	Ratio     *float64   `json:"ratio"`
	Enabled   *bool      `json:"enabled"`
	Tags      []string   `json:"tags"`
	Batch     *bodyBatch `json:"batch"`
	AgentID   *uuid.UUID `json:"agent_id"`
}

// decodeLikeGenerated is the strict handler's body read: the codec's error wrapped as it wraps it.
func decodeLikeGenerated(body string) error {
	r, err := nonEmptyBody(body)
	if err != nil {
		return fmt.Errorf("can't decode JSON body: %w", err)
	}
	var v bodyUpdate
	if err := json.NewDecoder(r).Decode(&v); err != nil {
		return fmt.Errorf("can't decode JSON body: %w", err)
	}
	return nil
}

func nonEmptyBody(body string) (io.Reader, error) {
	if strings.TrimSpace(body) == "" {
		return nil, io.EOF
	}
	return strings.NewReader(body), nil
}

func TestABodyTheStrictHandlerCannotDecodeIs422(t *testing.T) {
	x := NewErrors("http://api", slog.New(slog.NewTextHandler(io.Discard, nil)))
	for _, c := range []struct {
		name, body string
		want       []string
	}{
		{"int overflow", `{"batch":{"max_events":7432386788217132083663871888233262155}}`,
			[]string{`"loc":["body","batch","max_events"]`, `"type":"int_out_of_range"`}},
		{"negative overflow", `{"failure_threshold":-99999999999999999999}`,
			[]string{`"loc":["body","failure_threshold"]`, `"type":"int_out_of_range"`}},
		{"fraction", `{"failure_threshold":1.5}`, []string{`"loc":["body","failure_threshold"]`, `"type":"int_from_float"`}},
		{"string for int", `{"failure_threshold":"x"}`, []string{`"loc":["body","failure_threshold"]`, `"type":"int_type"`}},
		{"number for string", `{"name":5}`, []string{`"loc":["body","name"]`, `"type":"string_type"`}},
		{"string for float", `{"ratio":"x"}`, []string{`"type":"float_type"`}},
		{"string for bool", `{"enabled":"x"}`, []string{`"type":"bool_type"`}},
		{"object for list", `{"tags":{}}`, []string{`"loc":["body","tags"]`, `"type":"list_type"`}},
		{"list for object", `{"batch":[]}`, []string{`"loc":["body","batch"]`, `"type":"model_attributes_type"`}},
		{"not an object", `[1]`, []string{`"loc":["body"]`, `"type":"model_attributes_type"`}},
		{"bad uuid", `{"agent_id":"not-a-uuid"}`, []string{`"loc":["body"]`, `"type":"value_error"`, "invalid UUID length"}},
		{"truncated", `{"name":`, []string{`"type":"json_invalid"`}},
		{"syntax", `{"name" 1}`, []string{`"type":"json_invalid"`, `"loc":["body",8]`}},
		{"empty", ``, []string{`"type":"missing"`, `"loc":["body"]`}},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := decodeLikeGenerated(c.body)
			if err == nil {
				t.Fatal("the body decoded")
			}
			rec := httptest.NewRecorder()
			x.WriteRequest(rec, httptest.NewRequest(http.MethodPut, "/v1/x", nil), err)
			body := rec.Body.String()
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status %d %s", rec.Code, body)
			}
			for _, w := range c.want {
				if !strings.Contains(body, w) {
					t.Fatalf("body lacks %s: %s", w, body)
				}
			}
		})
	}
}

// A request error the edge already knows keeps its own answer.
func TestARequestErrorWithItsOwnAnswerKeepsIt(t *testing.T) {
	x := NewErrors("http://api", slog.New(slog.NewTextHandler(io.Discard, nil)))
	rec := httptest.NewRecorder()
	x.WriteRequest(rec, httptest.NewRequest(http.MethodPost, "/v1/x", nil), fmt.Errorf("can't decode JSON body: %w", ErrBodyTooLarge))
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
}

type pgErr struct{ state, msg string }

func (e pgErr) Error() string    { return e.msg }
func (e pgErr) SQLState() string { return e.state }

// Text the database cannot store is the caller's input, not a server fault.
func TestTextTheDatabaseRefusesIs422(t *testing.T) {
	x := NewErrors("http://api", slog.New(slog.NewTextHandler(io.Discard, nil)))
	for _, c := range []struct{ state, want string }{
		{"22021", "NUL"},
		{"22P05", "NUL"},
		{"22001", "too long"},
	} {
		rec := httptest.NewRecorder()
		x.Write(rec, httptest.NewRequest(http.MethodPut, "/v1/x", nil), fmt.Errorf("update: %w", pgErr{c.state, "pg says no"}))
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), c.want) {
			t.Fatalf("%s: %d %s", c.state, rec.Code, rec.Body.String())
		}
	}
	rec := httptest.NewRecorder()
	x.Write(rec, httptest.NewRequest(http.MethodPut, "/v1/x", nil), pgErr{"22012", "division by zero"})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("22012: %d", rec.Code)
	}
}
