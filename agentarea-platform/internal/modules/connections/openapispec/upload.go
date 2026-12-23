package openapispec

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/textproto"
	"slices"
	"strings"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
)

const (
	multipartRelated = "multipart/related"
	multipartForm    = "multipart/form-data"
	octetStream      = "application/octet-stream"
)

// fileArgument says what an agent gives where the API takes a file's bytes.
const fileArgument = "The file to send, by its path: in a task, one of the task's files as its shell sees it " +
	"(outputs/video.mp4); from an MCP client, the file tools_upload_url returned, or a workspace file as workspace_files_list names it."

// isFile reports a schema of raw bytes: OpenAPI 3.0's format binary, 3.1's
// contentMediaType, or either made nullable.
func isFile(schema any) bool {
	o, ok := asObject(schema)
	if !ok {
		return false
	}
	for _, key := range []string{"anyOf", "oneOf"} {
		options, _ := get(o, key, nil).([]any)
		options = slices.DeleteFunc(slices.Clone(options), func(v any) bool {
			alt, _ := asObject(v)
			return get(alt, "type", nil) == "null"
		})
		if len(options) > 0 {
			return !slices.ContainsFunc(options, func(v any) bool { return !isFile(v) })
		}
	}
	switch t := get(o, "type", "string").(type) {
	case string:
		if t != "string" {
			return false
		}
	case []any:
		if !slices.Contains(t, any("string")) {
			return false
		}
	}
	if get(o, "format", nil) == "binary" {
		return true
	}
	media, _ := get(o, "contentMediaType", "").(string)
	return media != "" && media != "application/json" && !strings.HasPrefix(media, "text/") && !has(o, "contentEncoding")
}

// isFileList reports an array of files.
func isFileList(schema any) bool {
	o, _ := asObject(schema)
	return get(o, "type", nil) == "array" && isFile(get(o, "items", nil))
}

// holdsFile reports a file anywhere inside schema.
func holdsFile(schema any) bool {
	if list, ok := schema.([]any); ok {
		return slices.ContainsFunc(list, holdsFile)
	}
	o, ok := asObject(schema)
	if !ok {
		return false
	}
	return isFile(schema) || slices.ContainsFunc(o, func(m wirejson.Member) bool { return holdsFile(m.Value) })
}

// pathSchema is a file's schema as the agent fills it: a path.
func pathSchema(schema any) wirejson.Object {
	text := fileArgument
	if o, ok := asObject(schema); ok {
		if d, _ := get(o, "description", "").(string); d != "" {
			text = d + " " + fileArgument
		}
	}
	return wirejson.Object{{Key: "type", Value: "string"}, {Key: "description", Value: text}}
}

// uploadBody is a body that carries files or form fields, its Schema the one
// the agent fills; nil for a body of any other kind, or with a file where none
// can be put, which stays refused as an unsupported content type.
func uploadBody(body, content, spec wirejson.Object, where string) (*RequestBody, error) {
	if body == nil || has(content, "application/json") {
		return nil, nil
	}
	rb := &RequestBody{Required: get(body, "required", false), Upload: true}
	for _, ct := range []string{multipartRelated, multipartForm} {
		if !has(content, ct) {
			continue
		}
		schema, err := mediaSchema(content, ct, spec, where)
		if err != nil {
			return nil, err
		}
		rb.ContentType = ct
		if !rb.setParts(schema, spec) {
			return nil, nil
		}
		return rb, nil
	}
	for _, m := range content {
		schema, err := mediaSchema(content, m.Key, spec, where)
		if err != nil {
			return nil, err
		}
		if isFile(schema) || !truthy(schema) && m.Key == octetStream {
			rb.FileTypes = append(rb.FileTypes, m.Key)
			rb.Schema = pathSchema(schema)
		}
	}
	if len(rb.FileTypes) == 0 {
		return nil, nil
	}
	slices.Sort(rb.FileTypes)
	rb.ContentType = rb.FileTypes[0]
	return rb, nil
}

// setParts sets the schema and the files of a multipart body, false when it
// declares no parts or a file inside one.
func (rb *RequestBody) setParts(schema any, spec wirejson.Object) bool {
	o, _ := asObject(schema)
	props, _ := asObject(get(o, "properties", nil))
	filled := make(wirejson.Object, len(props))
	for i, p := range props {
		v := resolveRef(p.Value, spec, nil)
		switch {
		case isFile(v):
			rb.Files = append(rb.Files, p.Key)
			v = pathSchema(v)
		case isFileList(v):
			rb.Files = append(rb.Files, p.Key)
			v = wirejson.Object{{Key: "type", Value: "array"}, {Key: "items", Value: pathSchema(v)}}
		case holdsFile(v):
			return false
		}
		filled[i] = wirejson.Member{Key: p.Key, Value: v}
	}
	shown := slices.Clone(o)
	shown.Set("properties", filled)
	rb.Schema = shown
	return len(props) > 0
}

// SendsFile reports an operation whose call may send a file.
func (o Operation) SendsFile() bool {
	rb := o.RequestBody
	return rb != nil && len(rb.Files)+len(rb.FileTypes) > 0
}

// payload is a request body to stream, Size -1 when unknown.
type payload struct {
	io.Reader
	files       []io.Closer
	contentType string
	size        int64
}

func (p *payload) Close() error {
	var first error
	for _, f := range p.files {
		if err := f.Close(); err != nil && first == nil {
			first = err
		}
	}
	return first
}

func openFile(ctx context.Context, open api.OpenCallFile, name string, v any) (api.CallFile, error) {
	path, _ := v.(string)
	if path == "" {
		return api.CallFile{}, errorf("%s must be the path of a file", name)
	}
	if open == nil {
		return api.CallFile{}, errorf("This call cannot send files")
	}
	f, err := open(ctx, path)
	if err == nil && f.ContentType == "" {
		f.ContentType = octetStream
	}
	return f, err
}

// laterFile is a file opened when the body reaches it: a store may drop a
// stream nobody reads while the files before it are sent.
type laterFile struct {
	open func() (api.CallFile, error)
	size int64
	body io.ReadCloser
}

func (l *laterFile) Read(p []byte) (int, error) {
	if l.body == nil {
		f, err := l.open()
		if err != nil {
			return 0, err
		}
		l.body = f.Body
		if f.Size != l.size {
			return 0, fmt.Errorf("%s changed while the files before it were sent", f.Name)
		}
	}
	return l.body.Read(p)
}

func (l *laterFile) Close() error {
	if l.body == nil {
		return nil
	}
	return l.body.Close()
}

// upload is the payload of an upload body filled with raw.
func upload(ctx context.Context, rb *RequestBody, raw any, open api.OpenCallFile) (*payload, error) {
	if len(rb.FileTypes) == 0 {
		return multipartPayload(ctx, rb, raw, open)
	}
	f, err := openFile(ctx, open, "body", raw)
	if err != nil {
		return nil, err
	}
	ct := offeredType(rb.FileTypes, f.ContentType)
	if ct == "" {
		_ = f.Body.Close()
		return nil, errorf("This API takes %s, and %s is %s", strings.Join(rb.FileTypes, ", "), f.Name, f.ContentType)
	}
	return &payload{Reader: f.Body, files: []io.Closer{f.Body}, contentType: ct, size: f.Size}, nil
}

// offeredType is the type a file of type own is sent as to an API that takes
// types, "" when it takes no such file.
func offeredType(types []string, own string) string {
	base, _, _ := strings.Cut(own, ";")
	base = strings.TrimSpace(base)
	for _, t := range types {
		if family, any := strings.CutSuffix(t, "*"); t == base || t == "*/*" || any && strings.HasPrefix(base, family) {
			return own
		}
	}
	if slices.Contains(types, octetStream) {
		return octetStream
	}
	if base == octetStream && len(types) == 1 && !strings.Contains(types[0], "*") {
		return types[0]
	}
	return ""
}

// multipartPayload writes the fields first and the files after them: an API
// that reads its metadata from the first part (Google's) must not find a file there,
// and a stored spec has lost its own order. A null part is left out.
func multipartPayload(ctx context.Context, rb *RequestBody, raw any, open api.OpenCallFile) (_ *payload, err error) {
	fields, ok := asObject(raw)
	if !ok {
		return nil, errorf("Invalid request body: it must be an object")
	}
	p := &payload{}
	defer func() {
		if err != nil {
			_ = p.Close()
		}
	}()
	var buf bytes.Buffer
	var parts []io.Reader
	flush := func() {
		b := bytes.Clone(buf.Bytes())
		buf.Reset()
		p.size += int64(len(b))
		parts = append(parts, bytes.NewReader(b))
	}
	mw := multipart.NewWriter(&buf)
	form := rb.ContentType == multipartForm
	for _, m := range fields {
		if m.Value == nil || slices.Contains(rb.Files, m.Key) {
			continue
		}
		if err := writeField(mw, m.Key, m.Value, form); err != nil {
			return nil, err
		}
	}
	unknown := false
	for _, m := range fields {
		if m.Value == nil || !slices.Contains(rb.Files, m.Key) {
			continue
		}
		paths, isList := m.Value.([]any)
		if !isList {
			paths = []any{m.Value}
		}
		for _, path := range paths {
			f, err := openFile(ctx, open, "body."+m.Key, path)
			if err != nil {
				return nil, err
			}
			body := f.Body
			if len(p.files) > 0 {
				_ = f.Body.Close()
				body = &laterFile{size: f.Size, open: func() (api.CallFile, error) { return openFile(ctx, open, "body."+m.Key, path) }}
			}
			p.files = append(p.files, body)
			h := textproto.MIMEHeader{"Content-Type": {f.ContentType}}
			if form {
				h.Set("Content-Disposition", multipart.FileContentDisposition(m.Key, f.Name))
			}
			if _, err := mw.CreatePart(h); err != nil {
				return nil, err
			}
			flush()
			parts = append(parts, body)
			unknown = unknown || f.Size < 0
			p.size += f.Size
		}
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}
	flush()
	if unknown {
		p.size = -1
	}
	p.Reader = io.MultiReader(parts...)
	p.contentType = rb.ContentType + "; boundary=" + mw.Boundary()
	return p, nil
}

// writeField writes one field: in a form a list is a part per item and a
// plain value plain text, as OpenAPI encodes them by default; anything else is JSON.
func writeField(mw *multipart.Writer, name string, v any, form bool) error {
	if list, ok := v.([]any); ok && form {
		for _, item := range list {
			if _, nested := item.([]any); nested {
				return errorf("Invalid request body: %s holds a list of lists", name)
			}
			if err := writeField(mw, name, item, form); err != nil {
				return err
			}
		}
		return nil
	}
	if form && !isObject(v) {
		return mw.WriteField(name, strValue(v))
	}
	b, err := json.Marshal(v)
	if err != nil {
		return errorf("Invalid request body: %s", err.Error())
	}
	h := textproto.MIMEHeader{"Content-Type": {"application/json; charset=UTF-8"}}
	if form {
		h.Set("Content-Disposition", fmt.Sprintf("form-data; name=%q", name))
	}
	w, err := mw.CreatePart(h)
	if err != nil {
		return err
	}
	_, err = w.Write(b)
	return err
}
