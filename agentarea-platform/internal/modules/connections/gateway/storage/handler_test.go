package storage

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
)

type storedObject struct {
	data        []byte
	etag        string
	contentType string
	metadata    map[string]string
	checksum    string
	modified    time.Time
}

// fakeStore is an S3-compatible store without conditional writes: every
// If-Match is a failed precondition, whatever the ETag, and If-None-Match is
// ignored.
type fakeStore struct {
	mu      sync.Mutex
	objects map[string]storedObject
	counter int
	puts    []*s3.PutObjectInput
}

func newFakeStore() *fakeStore { return &fakeStore{objects: map[string]storedObject{}} }

func (f *fakeStore) GetObject(_ context.Context, in *s3.GetObjectInput, _ ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	object, ok := f.objects[aws.ToString(in.Key)]
	if !ok {
		return nil, &smithy.GenericAPIError{Code: "NoSuchKey"}
	}
	return &s3.GetObjectOutput{Body: io.NopCloser(bytes.NewReader(object.data)), ETag: aws.String(object.etag), ContentType: aws.String(object.contentType), ContentLength: aws.Int64(int64(len(object.data)))}, nil
}

func (f *fakeStore) HeadObject(_ context.Context, in *s3.HeadObjectInput, _ ...func(*s3.Options)) (*s3.HeadObjectOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	object, ok := f.objects[aws.ToString(in.Key)]
	if !ok {
		return nil, &smithy.GenericAPIError{Code: "NotFound"}
	}
	return &s3.HeadObjectOutput{ETag: aws.String(object.etag), ContentType: aws.String(object.contentType), ContentLength: aws.Int64(int64(len(object.data)))}, nil
}

func (f *fakeStore) PutObject(_ context.Context, in *s3.PutObjectInput, _ ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.puts = append(f.puts, in)
	if in.IfMatch != nil {
		return nil, &smithy.GenericAPIError{Code: "PreconditionFailed"}
	}
	data, _ := io.ReadAll(in.Body)
	f.counter++
	etag := fmt.Sprintf(`"etag-%d"`, f.counter)
	f.objects[aws.ToString(in.Key)] = storedObject{data: data, etag: etag, contentType: aws.ToString(in.ContentType), metadata: in.Metadata, checksum: aws.ToString(in.ChecksumSHA256), modified: time.Unix(1_800_000_000, 0)}
	return &s3.PutObjectOutput{ETag: aws.String(etag)}, nil
}

func (f *fakeStore) DeleteObject(_ context.Context, in *s3.DeleteObjectInput, _ ...func(*s3.Options)) (*s3.DeleteObjectOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if in.IfMatch != nil {
		return nil, &smithy.GenericAPIError{Code: "PreconditionFailed"}
	}
	delete(f.objects, aws.ToString(in.Key))
	return &s3.DeleteObjectOutput{}, nil
}

// ListObjectsV2 pages two keys at a time so a caller that stops after the
// first page is caught.
func (f *fakeStore) ListObjectsV2(_ context.Context, in *s3.ListObjectsV2Input, _ ...func(*s3.Options)) (*s3.ListObjectsV2Output, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var keys []string
	for key := range f.objects {
		if strings.HasPrefix(key, aws.ToString(in.Prefix)) {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	start := 0
	if in.ContinuationToken != nil {
		start, _ = strconv.Atoi(*in.ContinuationToken)
	}
	end := min(start+2, len(keys))
	out := &s3.ListObjectsV2Output{IsTruncated: aws.Bool(end < len(keys))}
	if end < len(keys) {
		out.NextContinuationToken = aws.String(strconv.Itoa(end))
	}
	for _, key := range keys[start:end] {
		object := f.objects[key]
		out.Contents = append(out.Contents, types.Object{Key: aws.String(key), Size: aws.Int64(int64(len(object.data))), ETag: aws.String(object.etag), LastModified: &object.modified})
	}
	return out, nil
}

func (f *fakeStore) keys(prefix string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var keys []string
	for key := range f.objects {
		if strings.HasPrefix(key, prefix) {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys
}

// memoryIndex is the index's contract in memory: each write checks its
// precondition and writes under one lock, as the row statement does.
type memoryIndex struct {
	mu      sync.Mutex
	objects map[string]Object
}

func newMemoryIndex() *memoryIndex { return &memoryIndex{objects: map[string]Object{}} }

func memoryKey(workspaceID, instanceID, path string) string {
	return workspaceID + "\x00" + instanceID + "\x00" + path
}

func (m *memoryIndex) Get(_ context.Context, workspaceID, instanceID, path string) (Object, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.objects[memoryKey(workspaceID, instanceID, path)]
	return o, ok, nil
}

func (m *memoryIndex) List(_ context.Context, workspaceID, instanceID, prefix string) ([]Object, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Object{}
	for key, o := range m.objects {
		if strings.HasPrefix(key, memoryKey(workspaceID, instanceID, prefix)) {
			out = append(out, o)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

func (m *memoryIndex) Create(_ context.Context, workspaceID string, o Object) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := memoryKey(workspaceID, o.InstanceID, o.Path)
	if _, ok := m.objects[key]; ok {
		return false, nil
	}
	o.UpdatedAt = time.Now()
	m.objects[key] = o
	return true, nil
}

func (m *memoryIndex) Replace(_ context.Context, workspaceID string, o Object, version string) (string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := memoryKey(workspaceID, o.InstanceID, o.Path)
	current, ok := m.objects[key]
	if !ok || current.Version != version {
		return "", false, nil
	}
	o.UpdatedAt = time.Now()
	m.objects[key] = o
	return current.BodyKey, true, nil
}

func (m *memoryIndex) Delete(_ context.Context, workspaceID, instanceID, path, version string) (string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := memoryKey(workspaceID, instanceID, path)
	current, ok := m.objects[key]
	if !ok || current.Version != version {
		return "", false, nil
	}
	delete(m.objects, key)
	return current.BodyKey, true, nil
}

type fakeInstances map[string]Instance

func (f fakeInstances) Instance(_ context.Context, id string) (Instance, error) {
	if instance, ok := f[id]; ok {
		return instance, nil
	}
	return Instance{}, ErrInstanceNotFound
}

func testSecret() []byte { return []byte("0123456789abcdef0123456789abcdef") } // pragma: allowlist secret

func sign(t *testing.T, secret []byte, workspaceID, instanceID string) string {
	t.Helper()
	token, err := signToken(secret, workspaceID, instanceID, time.Now(), time.Hour)
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}
	return token
}

func randomID(t *testing.T, prefix string) string {
	t.Helper()
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return prefix + hex.EncodeToString(b)
}

type harness struct {
	t      *testing.T
	server *httptest.Server
	store  *fakeStore
	index  Index
	ws     string
	prefix string
	token  string
}

// indexes is every Index the API runs over in these tests: in memory always,
// and mcp_storage_objects when AGENTAREA_DB_TEST_URL names a database.
func indexes(t *testing.T) map[string]func(t *testing.T) Index {
	t.Helper()
	return map[string]func(t *testing.T) Index{
		"memory":   func(*testing.T) Index { return newMemoryIndex() },
		"postgres": func(t *testing.T) Index { return NewIndex(testPools(t)) },
	}
}

func eachIndex(t *testing.T, run func(t *testing.T, h *harness)) {
	t.Helper()
	for name, open := range indexes(t) {
		t.Run(name, func(t *testing.T) { run(t, newHarnessOver(t, open(t))) })
	}
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	return newHarnessOver(t, newMemoryIndex())
}

func newHarnessOver(t *testing.T, index Index) *harness {
	t.Helper()
	return newGatedHarness(t, index, func() bool { return true })
}

func newGatedHarness(t *testing.T, index Index, imported func() bool) *harness {
	t.Helper()
	ws := randomID(t, "ws-")
	instances := fakeInstances{
		"inst-1": {WorkspaceID: ws, Spec: map[string]any{"storage": map[string]any{"enabled": true}}},
		"inst-2": {WorkspaceID: ws, Spec: map[string]any{}},
		"inst-3": {WorkspaceID: ws, Spec: map[string]any{"storage": map[string]any{"enabled": true}}},
	}
	store := newFakeStore()
	handler, err := NewHandler(testSecret(), "artifacts", store, index, instances, imported, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("NewHandler() error = %v", err)
	}
	handler.maxSize = 64
	if x, ok := index.(dbIndex); ok {
		pools, _ := x.db.(*db.Pools)
		dropWorkspaceObjects(t, pools, ws)
	}
	return &harness{
		t: t, server: newServer(t, handler), store: store, index: index, ws: ws,
		prefix: "workspaces/" + ws + "/apps/inst-1/", token: sign(t, testSecret(), ws, "inst-1"),
	}
}

func (h *harness) do(method, rawPath string, body []byte, headers map[string]string) *http.Response {
	h.t.Helper()
	return h.doAt("inst-1", method, rawPath, body, headers)
}

func (h *harness) doAt(instanceID, method, rawPath string, body []byte, headers map[string]string) *http.Response {
	h.t.Helper()
	base := "/mcp/" + instanceID + "/storage"
	request, err := http.NewRequest(method, h.server.URL+base+rawPath, bytes.NewReader(body))
	if err != nil {
		h.t.Fatalf("NewRequest() error = %v", err)
	}
	request.URL.RawPath = base + rawPath
	request.Header.Set("Authorization", "Bearer "+h.token)
	for key, value := range headers {
		if value == "" {
			request.Header.Del(key)
			continue
		}
		request.Header.Set(key, value)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		h.t.Fatalf("%s %s error = %v", method, rawPath, err)
	}
	h.t.Cleanup(func() { _ = response.Body.Close() })
	return response
}

// seed indexes an object of another instance of the harness's workspace, its body in the store.
func (h *harness) seed(instanceID, path, version string, data []byte) {
	h.t.Helper()
	key := "workspaces/" + h.ws + "/apps/" + instanceID + "/" + path + "@" + version
	h.store.objects[key] = storedObject{data: data, etag: `"s3"`}
	created, err := h.index.Create(context.Background(), h.ws, Object{
		InstanceID: instanceID, Path: path, Version: version, Size: int64(len(data)),
		SHA256: strings.Repeat("0", 64), ContentType: "application/octet-stream", BodyKey: key,
	})
	if err != nil || !created {
		h.t.Fatalf("seed %s/%s: %v %v", instanceID, path, created, err)
	}
}

func putInput(key string, data []byte) *s3.PutObjectInput {
	return &s3.PutObjectInput{Bucket: aws.String("artifacts"), Key: aws.String(key), Body: bytes.NewReader(data), ContentType: aws.String("application/octet-stream")}
}

func newServer(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()
	// Served bare, as gin serves it: a ServeMux would clean ".." away before
	// the handler saw it.
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server
}

func expectStatus(t *testing.T, response *http.Response, want int) {
	t.Helper()
	if response.StatusCode != want {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("%s %s = %d (%s), want %d", response.Request.Method, response.Request.URL.Path, response.StatusCode, body, want)
	}
}

func TestCompareAndSwapLifecycle(t *testing.T) {
	eachIndex(t, func(t *testing.T, h *harness) {
		expectStatus(t, h.do(http.MethodPut, "/objects/db/app.sqlite", []byte("v1"), nil), http.StatusPreconditionRequired)

		created := h.do(http.MethodPut, "/objects/db/app.sqlite", []byte("v1"), map[string]string{"If-None-Match": "*"})
		expectStatus(t, created, http.StatusOK)
		first := created.Header.Get("ETag")
		if first == "" {
			t.Fatal("create returned no ETag")
		}

		updated := h.do(http.MethodPut, "/objects/db/app.sqlite", []byte("v2"), map[string]string{"If-Match": first})
		expectStatus(t, updated, http.StatusOK)
		second := updated.Header.Get("ETag")
		expectStatus(t, h.do(http.MethodPut, "/objects/db/app.sqlite", []byte("lost"), map[string]string{"If-Match": first}), http.StatusPreconditionFailed)

		read := h.do(http.MethodGet, "/objects/db/app.sqlite", nil, nil)
		expectStatus(t, read, http.StatusOK)
		if body, _ := io.ReadAll(read.Body); string(body) != "v2" || read.Header.Get("ETag") != second {
			t.Fatalf("GET = %q etag %q, want v2 etag %q", body, read.Header.Get("ETag"), second)
		}
		head := h.do(http.MethodHead, "/objects/db/app.sqlite", nil, nil)
		expectStatus(t, head, http.StatusOK)
		if head.Header.Get("ETag") != second || head.Header.Get("Content-Length") != "2" {
			t.Fatalf("HEAD headers = %v", head.Header)
		}
		if keys := h.store.keys(h.prefix); len(keys) != 1 || keys[0] != h.prefix+"db/app.sqlite@"+unquoteETag(second) {
			t.Fatalf("bodies = %v, want only the current version's", keys)
		}

		expectStatus(t, h.do(http.MethodDelete, "/objects/db/app.sqlite", nil, nil), http.StatusPreconditionRequired)
		expectStatus(t, h.do(http.MethodDelete, "/objects/db/app.sqlite", nil, map[string]string{"If-Match": second}), http.StatusNoContent)
		expectStatus(t, h.do(http.MethodGet, "/objects/db/app.sqlite", nil, nil), http.StatusNotFound)
		expectStatus(t, h.do(http.MethodHead, "/objects/db/app.sqlite", nil, nil), http.StatusNotFound)
		expectStatus(t, h.do(http.MethodDelete, "/objects/db/app.sqlite", nil, map[string]string{"If-Match": second}), http.StatusNotFound)
		expectStatus(t, h.do(http.MethodPut, "/objects/db/app.sqlite", []byte("v3"), map[string]string{"If-Match": second}), http.StatusPreconditionFailed)
		if keys := h.store.keys(h.prefix); len(keys) != 0 {
			t.Fatalf("bodies left after delete and a refused write: %v", keys)
		}
		for _, put := range h.store.puts {
			if put.IfMatch != nil || put.IfNoneMatch != nil {
				t.Fatalf("a write sent the store a precondition: %s", aws.ToString(put.Key))
			}
		}
	})
}

func TestCreateOnlyTwiceRefusesTheSecond(t *testing.T) {
	eachIndex(t, func(t *testing.T, h *harness) {
		expectStatus(t, h.do(http.MethodPut, "/objects/a", []byte("one"), map[string]string{"If-None-Match": "*"}), http.StatusOK)
		expectStatus(t, h.do(http.MethodPut, "/objects/a", []byte("two"), map[string]string{"If-None-Match": "*"}), http.StatusPreconditionFailed)
		read := h.do(http.MethodGet, "/objects/a", nil, nil)
		expectStatus(t, read, http.StatusOK)
		if body, _ := io.ReadAll(read.Body); string(body) != "one" {
			t.Fatalf("GET = %q, want the first create", body)
		}
		if keys := h.store.keys(h.prefix); len(keys) != 1 {
			t.Fatalf("bodies = %v, want the refused create's removed", keys)
		}
	})
}

func TestDeleteWithAStaleETagIsRefused(t *testing.T) {
	eachIndex(t, func(t *testing.T, h *harness) {
		created := h.do(http.MethodPut, "/objects/a", []byte("one"), map[string]string{"If-None-Match": "*"})
		expectStatus(t, created, http.StatusOK)
		updated := h.do(http.MethodPut, "/objects/a", []byte("two"), map[string]string{"If-Match": created.Header.Get("ETag")})
		expectStatus(t, updated, http.StatusOK)
		expectStatus(t, h.do(http.MethodDelete, "/objects/a", nil, map[string]string{"If-Match": created.Header.Get("ETag")}), http.StatusPreconditionFailed)
		expectStatus(t, h.do(http.MethodGet, "/objects/a", nil, nil), http.StatusOK)
		expectStatus(t, h.do(http.MethodDelete, "/objects/a", nil, map[string]string{"If-Match": unquoteETag(updated.Header.Get("ETag"))}), http.StatusNoContent)
	})
}

func TestConcurrentWritesFromOneETagLetExactlyOneWin(t *testing.T) {
	eachIndex(t, func(t *testing.T, h *harness) {
		created := h.do(http.MethodPut, "/objects/app.sqlite", []byte("v1"), map[string]string{"If-None-Match": "*"})
		expectStatus(t, created, http.StatusOK)
		etag := created.Header.Get("ETag")
		const writers = 8
		type result struct {
			status int
			etag   string
			body   string
		}
		results := make(chan result, writers)
		var wg sync.WaitGroup
		for i := range writers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				body := fmt.Sprintf("w%d", i)
				response := h.do(http.MethodPut, "/objects/app.sqlite", []byte(body), map[string]string{"If-Match": etag})
				results <- result{status: response.StatusCode, etag: response.Header.Get("ETag"), body: body}
			}()
		}
		wg.Wait()
		close(results)
		var winner result
		won := 0
		for r := range results {
			switch r.status {
			case http.StatusOK:
				won++
				winner = r
			case http.StatusPreconditionFailed:
			default:
				t.Fatalf("status = %d, want 200 or 412", r.status)
			}
		}
		if won != 1 {
			t.Fatalf("%d writers won from the same ETag, want exactly 1", won)
		}
		read := h.do(http.MethodGet, "/objects/app.sqlite", nil, nil)
		expectStatus(t, read, http.StatusOK)
		if body, _ := io.ReadAll(read.Body); string(body) != winner.body || read.Header.Get("ETag") != winner.etag {
			t.Fatalf("GET = %q etag %q, want the winner's %q etag %q", body, read.Header.Get("ETag"), winner.body, winner.etag)
		}
		if keys := h.store.keys(h.prefix); len(keys) != 1 {
			t.Fatalf("bodies = %v, want the losers' and the replaced one removed", keys)
		}
	})
}

func TestWritesLandUnderTheInstancePrefixWithArtifactMetadata(t *testing.T) {
	h := newHarness(t)
	response := h.do(http.MethodPut, "/objects/notes.json", []byte(`{"a":1}`), map[string]string{"If-None-Match": "*"})
	expectStatus(t, response, http.StatusOK)

	object, ok := h.store.objects[h.prefix+"notes.json@"+unquoteETag(response.Header.Get("ETag"))]
	if !ok {
		t.Fatalf("stored keys = %v", h.store.keys(""))
	}
	digest := sha256.Sum256([]byte(`{"a":1}`))
	if object.metadata["sha256"] != hex.EncodeToString(digest[:]) || object.checksum != base64.StdEncoding.EncodeToString(digest[:]) {
		t.Fatalf("metadata = %v checksum = %q", object.metadata, object.checksum)
	}
	if object.contentType != "application/json" {
		t.Fatalf("content type = %q, want guessed application/json", object.contentType)
	}
	expectStatus(t, h.do(http.MethodPut, "/objects/blob", []byte("x"), map[string]string{"If-None-Match": "*", "Content-Type": "application/vnd.sqlite3"}), http.StatusOK)
	head := h.do(http.MethodHead, "/objects/blob", nil, nil)
	expectStatus(t, head, http.StatusOK)
	if got := head.Header.Get("Content-Type"); got != "application/vnd.sqlite3" {
		t.Fatalf("content type = %q, want the caller's", got)
	}
}

func TestPreconditionsMustBeExactlyOne(t *testing.T) {
	h := newHarness(t)
	expectStatus(t, h.do(http.MethodPut, "/objects/a", []byte("x"), map[string]string{"If-None-Match": "*", "If-Match": `"e"`}), http.StatusBadRequest)
	expectStatus(t, h.do(http.MethodPut, "/objects/a", []byte("x"), map[string]string{"If-None-Match": `"e"`}), http.StatusBadRequest)
}

func TestBodyOverTheLimitIsRefused(t *testing.T) {
	h := newHarness(t)
	expectStatus(t, h.do(http.MethodPut, "/objects/big", bytes.Repeat([]byte("x"), 65), map[string]string{"If-None-Match": "*"}), http.StatusRequestEntityTooLarge)
	expectStatus(t, h.do(http.MethodPut, "/objects/fits", bytes.Repeat([]byte("x"), 64), map[string]string{"If-None-Match": "*"}), http.StatusOK)
}

func TestPathsThatCouldEscapeThePrefixAreRefused(t *testing.T) {
	h := newHarness(t)
	for _, raw := range []string{
		"/objects/../inst-2/app.sqlite",
		"/objects/%2e%2e/inst-2/app.sqlite",
		"/objects/a/%2E%2E/%2E%2E/x",
		"/objects/a//b",
		"/objects/./a",
		"/objects/%2Fabs",
		"/objects/a%5Cb",
		"/objects/a%00b",
		"/objects/%ff",
		"/objects/" + strings.Repeat("a", maxPathBytes+1),
		"/objects/",
	} {
		expectStatus(t, h.do(http.MethodPut, raw, []byte("x"), map[string]string{"If-None-Match": "*"}), http.StatusBadRequest)
	}
	if len(h.store.puts) != 0 {
		t.Fatalf("a refused path reached the store: %v", aws.ToString(h.store.puts[0].Key))
	}
}

func TestListReturnsTheInstanceObjectsRelativeToIt(t *testing.T) {
	eachIndex(t, func(t *testing.T, h *harness) {
		for _, name := range []string{"c", "b/2", "a", "b/1"} {
			expectStatus(t, h.do(http.MethodPut, "/objects/"+name, []byte(name), map[string]string{"If-None-Match": "*"}), http.StatusOK)
		}
		h.seed("inst-2", "secret", "v", []byte("x")) // pragma: allowlist secret

		var listing struct {
			Objects []listedObject `json:"objects"`
		}
		response := h.do(http.MethodGet, "/objects", nil, nil)
		expectStatus(t, response, http.StatusOK)
		if err := json.NewDecoder(response.Body).Decode(&listing); err != nil {
			t.Fatalf("decode listing: %v", err)
		}
		paths := make([]string, 0, len(listing.Objects))
		for _, object := range listing.Objects {
			paths = append(paths, object.Path)
		}
		if strings.Join(paths, ",") != "a,b/1,b/2,c" {
			t.Fatalf("listed %v", paths)
		}
		if listing.Objects[0].ETag == "" || listing.Objects[0].Size != 1 || listing.Objects[0].LastModified == "" {
			t.Fatalf("listed object = %+v", listing.Objects[0])
		}

		response = h.do(http.MethodGet, "/objects?prefix=b/", nil, nil)
		expectStatus(t, response, http.StatusOK)
		listing.Objects = nil
		_ = json.NewDecoder(response.Body).Decode(&listing)
		if len(listing.Objects) != 2 {
			t.Fatalf("prefix listing = %+v", listing.Objects)
		}
		expectStatus(t, h.do(http.MethodGet, "/objects?prefix=../inst-2", nil, nil), http.StatusBadRequest)
	})
}

func TestTokensAreRefusedFailClosed(t *testing.T) {
	h := newHarness(t)
	expectStatus(t, h.do(http.MethodGet, "/objects", nil, map[string]string{"Authorization": ""}), http.StatusUnauthorized)
	expectStatus(t, h.do(http.MethodGet, "/objects", nil, map[string]string{"Authorization": "Bearer nonsense"}), http.StatusUnauthorized)

	other := sign(t, []byte("ffffffffffffffffffffffffffffffff"), h.ws, "inst-1")
	expectStatus(t, h.do(http.MethodGet, "/objects", nil, map[string]string{"Authorization": "Bearer " + other}), http.StatusUnauthorized)

	expired, _ := signToken(testSecret(), h.ws, "inst-1", time.Now().Add(-2*time.Hour), time.Hour)
	expectStatus(t, h.do(http.MethodGet, "/objects", nil, map[string]string{"Authorization": "Bearer " + expired}), http.StatusUnauthorized)

	expectStatus(t, h.doAt("deleted", http.MethodGet, "/objects", nil, nil), http.StatusUnauthorized)

	moved := sign(t, testSecret(), "ws-9", "inst-1")
	expectStatus(t, h.do(http.MethodGet, "/objects", nil, map[string]string{"Authorization": "Bearer " + moved}), http.StatusForbidden)

	optedOut := sign(t, testSecret(), h.ws, "inst-2")
	expectStatus(t, h.doAt("inst-2", http.MethodGet, "/objects", nil, map[string]string{"Authorization": "Bearer " + optedOut}), http.StatusForbidden)
}

func TestATokenOpensOnlyItsOwnInstancePath(t *testing.T) {
	h := newHarness(t)
	h.seed("inst-3", "app.sqlite", "x", []byte("x"))
	expectStatus(t, h.doAt("inst-3", http.MethodGet, "/objects/app.sqlite", nil, nil), http.StatusForbidden)
	expectStatus(t, h.doAt("inst-3", http.MethodPut, "/objects/app.sqlite", []byte("y"), map[string]string{"If-Match": `"x"`}), http.StatusForbidden)
	expectStatus(t, h.doAt("..", http.MethodGet, "/objects/app.sqlite", nil, nil), http.StatusBadRequest)
	if len(h.store.puts) != 0 {
		t.Fatal("a write for another instance reached the store")
	}
}

// staleIndex answers its first Get with the row as it was before a write that
// has since replaced or deleted it, as a read racing that write sees it.
type staleIndex struct {
	Index
	once  sync.Once
	stale Object
}

func (s *staleIndex) Get(ctx context.Context, workspaceID, instanceID, path string) (Object, bool, error) {
	stale := false
	s.once.Do(func() { stale = true })
	if stale {
		return s.stale, true, nil
	}
	return s.Index.Get(ctx, workspaceID, instanceID, path)
}

func TestAReadRacingAWriteFollowsTheRow(t *testing.T) {
	index := &staleIndex{Index: newMemoryIndex()}
	h := newHarnessOver(t, index)
	created := h.do(http.MethodPut, "/objects/a", []byte("one"), map[string]string{"If-None-Match": "*"})
	expectStatus(t, created, http.StatusOK)
	index.stale, _, _ = index.Index.Get(context.Background(), h.ws, "inst-1", "a")
	updated := h.do(http.MethodPut, "/objects/a", []byte("two"), map[string]string{"If-Match": created.Header.Get("ETag")})
	expectStatus(t, updated, http.StatusOK)

	read := h.do(http.MethodGet, "/objects/a", nil, nil)
	expectStatus(t, read, http.StatusOK)
	if body, _ := io.ReadAll(read.Body); string(body) != "two" || read.Header.Get("ETag") != updated.Header.Get("ETag") {
		t.Fatalf("GET = %q etag %q, want the version that replaced the one first read", body, read.Header.Get("ETag"))
	}

	index.once = sync.Once{}
	index.stale, _, _ = index.Index.Get(context.Background(), h.ws, "inst-1", "a")
	expectStatus(t, h.do(http.MethodDelete, "/objects/a", nil, map[string]string{"If-Match": updated.Header.Get("ETag")}), http.StatusNoContent)
	expectStatus(t, h.do(http.MethodGet, "/objects/a", nil, nil), http.StatusNotFound)
}

// The incident of 2026-11-28: an app's object written before the index, not
// imported yet. A 404 told the app its database did not exist, so it created
// an empty one, and the import then left the real one out. Until the import
// is recorded the API answers nothing, so no app ever takes that 404.
func TestNothingIsServedUntilObjectsWrittenBeforeTheIndexAreImported(t *testing.T) {
	var imported atomic.Bool
	h := newGatedHarness(t, newMemoryIndex(), imported.Load)
	if _, err := h.store.PutObject(context.Background(), putInput(h.prefix+"app.sqlite", []byte("the tracker"))); err != nil {
		t.Fatal(err)
	}

	for _, r := range []struct {
		method  string
		path    string
		body    []byte
		headers map[string]string
	}{
		{http.MethodHead, "/objects/app.sqlite", nil, nil},
		{http.MethodGet, "/objects/app.sqlite", nil, nil},
		{http.MethodPut, "/objects/app.sqlite", []byte("empty"), map[string]string{"If-None-Match": "*"}},
		{http.MethodGet, "/objects", nil, nil},
	} {
		response := h.do(r.method, r.path, r.body, r.headers)
		expectStatus(t, response, http.StatusServiceUnavailable)
		if response.Header.Get("Retry-After") == "" {
			t.Fatalf("%s %s: 503 without Retry-After", r.method, r.path)
		}
	}
	if keys := h.store.keys(h.prefix); len(keys) != 1 || keys[0] != h.prefix+"app.sqlite" {
		t.Fatalf("objects under the instance = %v, want only the one written before the index", keys)
	}

	imported.Store(true)
	expectStatus(t, h.do(http.MethodGet, "/objects/app.sqlite", nil, nil), http.StatusNotFound)
}

// A body an older API rewrote in place after the import indexed it: the read
// sends the body as it is, at its own length.
func TestAReadSendsTheBodyAtItsOwnLength(t *testing.T) {
	h := newHarness(t)
	key := h.prefix + "app.sqlite"
	if _, err := h.store.PutObject(context.Background(), putInput(key, []byte("v1"))); err != nil {
		t.Fatal(err)
	}
	if _, err := h.index.Create(context.Background(), h.ws, Object{
		InstanceID: "inst-1", Path: "app.sqlite", Version: "v1", Size: 2,
		SHA256: strings.Repeat("0", 64), ContentType: "application/octet-stream", BodyKey: key,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.store.PutObject(context.Background(), putInput(key, []byte("v2, longer"))); err != nil {
		t.Fatal(err)
	}
	read := h.do(http.MethodGet, "/objects/app.sqlite", nil, nil)
	expectStatus(t, read, http.StatusOK)
	if body, err := io.ReadAll(read.Body); err != nil || string(body) != "v2, longer" {
		t.Fatalf("GET = %q, %v; want the body as stored", body, err)
	}
}
