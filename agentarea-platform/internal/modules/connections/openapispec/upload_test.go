package openapispec

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
)

const uploadSpec = `{"openapi":"3.0.0","paths":{
"/videos":{"post":{"operationId":"insert","requestBody":{"required":true,"content":{"multipart/related":{"schema":{"type":"object","required":["metadata","file"],
 "properties":{"file":{"$ref":"#/components/schemas/Media"},"metadata":{"type":"object"}}}}}}}},
"/form":{"post":{"operationId":"form","requestBody":{"content":{"multipart/form-data":{"schema":{"type":"object",
 "properties":{"file":{"anyOf":[{"type":"string","contentMediaType":"image/png"},{"type":"null"}]},"more":{"type":"array","items":{"type":"string","format":"binary"}},"title":{"type":"string"},"tags":{"type":"array"},"opts":{"type":"object"}}}}}}}},
"/raw":{"put":{"operationId":"raw","requestBody":{"content":{"video/*":{"schema":{"type":"string","format":"binary"}}}}}},
"/typed":{"put":{"operationId":"typed","requestBody":{"content":{"image/png":{"schema":{"type":"string","format":"binary"}},"application/octet-stream":{},"image/jpeg":{"schema":{"type":"string","format":"binary"}}}}}},
"/nested":{"post":{"operationId":"nested","requestBody":{"content":{"multipart/form-data":{"schema":{"type":"object","properties":{"doc":{"type":"object","properties":{"file":{"type":"string","format":"binary"}}}}}}}}}},
"/zip":{"put":{"operationId":"zip","requestBody":{"content":{"application/zip":{"schema":{"type":"object"}}}}}}},
"components":{"schemas":{"Media":{"type":"string","format":"binary","description":"The video."}}}}`

type closeCounter struct {
	io.Reader
	closed *int
}

func (c closeCounter) Close() error { *c.closed++; return nil }

type countingReader struct {
	io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.Reader.Read(p)
	c.n += int64(n)
	return n, err
}

func opsByName(t *testing.T) map[string]Operation {
	t.Helper()
	ops, err := ParseOperations(doc(t, uploadSpec), nil)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]Operation{}
	for _, o := range ops {
		out[o.Name] = o
	}
	return out
}

func TestAFileIsAskedForByPath(t *testing.T) {
	ops := opsByName(t)
	raw, _ := json.Marshal(ops["insert"].InputSchema)
	var in struct {
		Properties struct {
			Body struct {
				Properties map[string]map[string]any `json:"properties"`
			} `json:"body"`
		} `json:"properties"`
		Required []string `json:"required"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		t.Fatal(err)
	}
	file := in.Properties.Body.Properties["file"]
	text, _ := file["description"].(string)
	if file["format"] != nil || file["type"] != "string" || !strings.HasPrefix(text, "The video. The file to send, by its path") || len(in.Required) != 1 {
		t.Fatalf("schema %s", raw)
	}
	for name, want := range map[string]bool{"insert": true, "form": true, "raw": true, "typed": true, "nested": false, "zip": false} {
		if got := ops[name].SendsFile(); got != want {
			t.Fatalf("%s sends a file = %v", name, got)
		}
	}
}

func TestUploadBodies(t *testing.T) {
	type part struct{ disposition, contentType, body string }
	var parts []part
	var contentType, whole string
	var length, read int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts, whole, length, contentType = nil, "", r.ContentLength, r.Header.Get("Content-Type")
		counted := &countingReader{Reader: r.Body}
		r.Body = io.NopCloser(counted)
		defer func() { _, _ = io.Copy(io.Discard, r.Body); read = counted.n }()
		mt, params, err := mime.ParseMediaType(contentType)
		if err != nil || !strings.HasPrefix(mt, "multipart/") {
			b, _ := io.ReadAll(r.Body)
			whole = string(b)
			return
		}
		mr := multipart.NewReader(r.Body, params["boundary"])
		for {
			p, err := mr.NextRawPart()
			if err != nil {
				break
			}
			b, _ := io.ReadAll(p)
			parts = append(parts, part{p.Header.Get("Content-Disposition"), p.Header.Get("Content-Type"), string(b)})
		}
	}))
	defer srv.Close()
	ops := opsByName(t)
	closed := 0
	size := int64(5)
	opened := 0
	open := func(_ context.Context, path string) (api.CallFile, error) {
		opened++
		return api.CallFile{Name: "v.mp4", ContentType: "video/mp4", Size: size, Body: closeCounter{strings.NewReader("BYTES"), &closed}}, nil
	}
	send := func(op string, body any) {
		t.Helper()
		closed, opened = 0, 0
		req, _, err := Build(context.Background(), Request{Op: ops[op], BaseURL: srv.URL, Args: map[string]any{"body": body}, OpenFile: open})
		if err != nil {
			t.Fatal(err)
		}
		if res := Do(srv.Client(), req, ops[op]); !res.Success {
			t.Fatalf("%s: %s", op, res.Error)
		}
		if closed != opened {
			t.Fatalf("%s opened %d files and closed %d", op, opened, closed)
		}
		if length >= 0 && length != read {
			t.Fatalf("%s declared %d bytes and sent %d", op, length, read)
		}
	}

	// The metadata goes first though the arguments name the file first.
	send("insert", wirejson.Object{{Key: "file", Value: "outputs/v.mp4"}, {Key: "metadata", Value: map[string]any{"title": "T"}}})
	if !strings.HasPrefix(contentType, "multipart/related; boundary=") || length <= 0 || len(parts) != 2 ||
		parts[0] != (part{"", "application/json; charset=UTF-8", `{"title":"T"}`}) || parts[1] != (part{"", "video/mp4", "BYTES"}) {
		t.Fatalf("related: %s, %d bytes, %q", contentType, length, parts)
	}
	size = -1
	send("insert", map[string]any{"file": "outputs/v.mp4"})
	if length != -1 || len(parts) != 1 || parts[0].body != "BYTES" {
		t.Fatalf("unknown size: %d bytes, %q", length, parts)
	}
	size = 5
	send("form", wirejson.Object{{Key: "tags", Value: []any{"a", "b"}}, {Key: "title", Value: nil}, {Key: "opts", Value: map[string]any{"n": 1}},
		{Key: "file", Value: nil}, {Key: "more", Value: []any{"outputs/v.mp4", "outputs/v.mp4"}}})
	want := []part{
		{`form-data; name="tags"`, "", "a"}, {`form-data; name="tags"`, "", "b"},
		{`form-data; name="opts"`, "application/json; charset=UTF-8", `{"n":1}`},
		{`form-data; name="more"; filename="v.mp4"`, "video/mp4", "BYTES"}, {`form-data; name="more"; filename="v.mp4"`, "video/mp4", "BYTES"},
	}
	if !slices.Equal(parts, want) || opened != 3 {
		t.Fatalf("form: %q, %d opened", parts, opened)
	}
	send("raw", "outputs/v.mp4")
	if contentType != "video/mp4" || whole != "BYTES" || length != 5 {
		t.Fatalf("raw: %s %q %d", contentType, whole, length)
	}
}

func TestUploadRefusals(t *testing.T) {
	ops := opsByName(t)
	closed := 0
	open := func(_ context.Context, path string) (api.CallFile, error) {
		if path == "clip" {
			return api.CallFile{Name: path, ContentType: "video/mp4", Size: 1, Body: closeCounter{strings.NewReader("x"), new(int)}}, nil
		}
		if path == "none" {
			return api.CallFile{}, errors.New("File none does not exist")
		}
		return api.CallFile{Name: path, Size: 1, Body: closeCounter{strings.NewReader("x"), &closed}}, nil
	}
	for _, c := range []struct {
		op   string
		args map[string]any
		open api.OpenCallFile
		want string
	}{
		{"insert", map[string]any{}, open, "body is required"},
		{"nested", map[string]any{"body": map[string]any{}}, open, "Unsupported request body content type: multipart/form-data"},
		{"form", map[string]any{"body": map[string]any{"tags": []any{[]any{"a"}}}}, open, "Invalid request body: tags holds a list of lists"},
		{"insert", map[string]any{"body": "x"}, open, "Invalid request body: it must be an object"},
		{"insert", map[string]any{"body": map[string]any{"file": 3}}, open, "body.file must be the path of a file"},
		{"raw", map[string]any{"body": "none"}, open, "File none does not exist"},
		{"raw", map[string]any{"body": "a"}, nil, "This call cannot send files"},
		{"zip", map[string]any{"body": "a"}, open, "Unsupported request body content type: application/zip"},
	} {
		if _, _, err := Build(context.Background(), Request{Op: ops[c.op], BaseURL: "https://x.test", Args: c.args, OpenFile: c.open}); err == nil || err.Error() != c.want {
			t.Errorf("%s %v: %v, want %q", c.op, c.args, err, c.want)
		}
	}
	two := ops["form"]
	two.RequestBody = &RequestBody{ContentType: multipartForm, Upload: true, Files: []string{"a", "none"}}
	if _, _, err := Build(context.Background(), Request{Op: two, BaseURL: "https://x.test", OpenFile: open,
		Args: map[string]any{"body": map[string]any{"a": "a", "none": "none"}}}); err == nil || closed != 1 {
		t.Fatalf("a refused call left its opened file open: %v, %d closed", err, closed)
	}
}

func TestAFilesTypeIsOneTheAPITakes(t *testing.T) {
	images := []string{"application/octet-stream", "image/jpeg", "image/png"}
	for _, c := range []struct {
		types     []string
		own, want string
	}{
		{images, "image/jpeg", "image/jpeg"},
		{images, "image/webp", "application/octet-stream"},
		{[]string{"video/*"}, "video/mp4", "video/mp4"},
		{[]string{"*/*"}, "text/plain; charset=utf-8", "text/plain; charset=utf-8"},
		{[]string{"application/zip"}, "application/octet-stream", "application/zip"},
		{[]string{"application/zip"}, "image/png", ""},
		{[]string{"video/*"}, "application/octet-stream", ""},
		{[]string{"audio/wav"}, "audio/vnd.wave", "audio/wav"},
	} {
		if got := offeredType(c.types, c.own); got != c.want {
			t.Errorf("%s to %v goes as %q, want %q", c.own, c.types, got, c.want)
		}
	}
}

func TestAnOptionalUploadBodyMayBeLeftOut(t *testing.T) {
	op := opsByName(t)["form"]
	req, _, err := Build(context.Background(), Request{Op: op, BaseURL: "https://x.test", Args: map[string]any{}})
	if err != nil || req.Body != nil {
		t.Fatalf("body %v, %v", req, err)
	}
	if raw, _ := json.Marshal(get(op.InputSchema, "required", nil)); string(raw) != "[]" {
		t.Fatalf("required %s", raw)
	}
}

func TestAFileBehindAReferenceIsFoundOrRefused(t *testing.T) {
	schemas := `"components":{"schemas":{"F":{"type":"string","format":"binary"},"Tree":{"type":"object","properties":{"kids":{"type":"array","items":{"$ref":"#/components/schemas/Tree"}}}},
"Loop":{"anyOf":[{"$ref":"#/components/schemas/Loop"}]}}}`
	open := func(context.Context, string) (api.CallFile, error) {
		return api.CallFile{Name: "a", Size: 1, Body: io.NopCloser(strings.NewReader("x"))}, nil
	}
	for _, c := range []struct {
		schema  string
		value   any
		sends   bool
		refused bool
	}{
		{`{"type":"array","items":{"$ref":"#/components/schemas/F"}}`, []any{"a"}, true, false},
		{`{"anyOf":[{"$ref":"#/components/schemas/F"},{"type":"null"}]}`, "a", true, false},
		{`{"allOf":[{"$ref":"#/components/schemas/F"}]}`, "a", true, false},
		{`{"type":"object","properties":{"f":{"$ref":"#/components/schemas/F"}}}`, map[string]any{"f": "a"}, false, true},
		{`{"$ref":"#/components/schemas/Tree"}`, map[string]any{}, false, false},
		{`{"$ref":"#/components/schemas/Loop"}`, "a", false, false},
	} {
		ops, err := ParseOperations(doc(t, `{"openapi":"3.1.0","paths":{"/x":{"post":{"requestBody":{"content":{"multipart/form-data":{"schema":{"type":"object","properties":{"v":`+
			c.schema+`}}}}}}}},`+schemas+`}`), nil)
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = Build(context.Background(), Request{Op: ops[0], BaseURL: "https://x.test", Args: map[string]any{"body": map[string]any{"v": c.value}}, OpenFile: open})
		if ops[0].SendsFile() != c.sends || (err != nil) != c.refused {
			t.Errorf("%s: sends a file %v, %v", c.schema, ops[0].SendsFile(), err)
		}
	}
}

func TestAMalformedAlternativeTypeLeavesTheOthers(t *testing.T) {
	ops, err := ParseOperations(doc(t, `{"openapi":"3.0.0","paths":{"/x":{"post":{"requestBody":{"content":{"application/xml":null,"video/mp4":{"schema":{"type":"string","format":"binary"}}}}}}}}`), nil)
	if err != nil || len(ops) != 1 || !ops[0].SendsFile() {
		t.Fatalf("%+v %v", ops, err)
	}
}

func TestAFailedSendKeepsCredentialsAndCausesFromTheAgent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { _, _ = io.Copy(io.Discard, r.Body) }))
	defer srv.Close()
	op := opsByName(t)["raw"]
	broken := io.MultiReader(strings.NewReader("x"), iotest.ErrReader(errors.New("s3 bucket/key reset")))
	req, _, err := Build(context.Background(), Request{Op: op, BaseURL: srv.URL + "/TOKEN", Query: map[string]string{"key": "SECRET"}, Args: map[string]any{"body": "a"},
		OpenFile: func(context.Context, string) (api.CallFile, error) {
			return api.CallFile{Name: "a", ContentType: "video/mp4", Size: 9, Body: io.NopCloser(broken)}, nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	res := Do(srv.Client(), req, op)
	if res.Error != "HTTP request error: the file could not be read to its end" || res.Cause == nil || !strings.Contains(res.Cause.Error(), "s3 bucket/key reset") {
		t.Fatalf("answered %q for %v", res.Error, res.Cause)
	}
	srv.Close()
	req, _, _ = Build(context.Background(), Request{Op: opsByName(t)["form"], BaseURL: srv.URL + "/TOKEN", Query: map[string]string{"key": "SECRET"}, Args: map[string]any{}})
	if res := Do(srv.Client(), req, op); res.Success || strings.Contains(res.Error, "SECRET") || strings.Contains(res.Error, "TOKEN") {
		t.Fatalf("answered %q", res.Error)
	}
}
