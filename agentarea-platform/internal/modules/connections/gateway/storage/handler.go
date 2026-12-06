package storage

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/blob"
)

const maxPathBytes = 512

var identifierRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

// ErrInstanceNotFound is what Instances returns for an instance that no
// longer exists; its token is then refused.
var ErrInstanceNotFound = errors.New("MCP instance not found")

// Instance is what the API reads of an MCP instance on every request.
type Instance struct {
	WorkspaceID string
	Spec        map[string]any
}

// Instances loads an instance's current workspace and spec. Every request
// consults it, so deleting an instance or dropping its opt-in revokes its tokens.
type Instances interface {
	Instance(ctx context.Context, instanceID string) (Instance, error)
}

// ObjectStore is the S3 surface the API and the import of objects written
// before the index use. It holds immutable bodies only: nothing it is sent
// carries a precondition.
type ObjectStore interface {
	GetObject(context.Context, *s3.GetObjectInput, ...func(*s3.Options)) (*s3.GetObjectOutput, error)
	HeadObject(context.Context, *s3.HeadObjectInput, ...func(*s3.Options)) (*s3.HeadObjectOutput, error)
	PutObject(context.Context, *s3.PutObjectInput, ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	DeleteObject(context.Context, *s3.DeleteObjectInput, ...func(*s3.Options)) (*s3.DeleteObjectOutput, error)
	ListObjectsV2(context.Context, *s3.ListObjectsV2Input, ...func(*s3.Options)) (*s3.ListObjectsV2Output, error)
}

// NewObjectStore is an S3 client over AGENTAREA_S3_* as the cluster blob
// profile builds it: static credentials, path-style against a custom endpoint.
func NewObjectStore(cfg blob.Config) (ObjectStore, error) {
	if cfg.AccessKey == "" || cfg.SecretKey == "" {
		return nil, errors.New("MCP storage needs AGENTAREA_S3_ACCESS_KEY and AGENTAREA_S3_SECRET_KEY")
	}
	var endpoint *string
	if cfg.Endpoint != "" {
		endpoint = aws.String(cfg.Endpoint)
	}
	return s3.New(s3.Options{
		Region:                     cfg.Region,
		Credentials:                aws.NewCredentialsCache(credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, "")),
		BaseEndpoint:               endpoint,
		UsePathStyle:               cfg.Endpoint != "",
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	}), nil
}

// Handler serves the MCP storage HTTP API at /mcp/{instance_id}/storage/...
type Handler struct {
	secret    []byte
	maxSize   int64
	bucket    string
	store     ObjectStore
	index     Index
	instances Instances
	imported  func() bool
	log       *slog.Logger
	now       func() time.Time
}

// NewHandler serves bucket (AGENTAREA_S3_ARTIFACTS_BUCKET). An object's
// version and body key are rows of index; every version's body is its own
// key, workspaces/{workspace_id}/apps/{instance_id}/{path}@{version}, under
// the platform's workspace files, so app objects show in Context. Tokens are
// checked against secret, the gateway secret. Nothing is served until
// imported reports the objects written before the index are in it.
func NewHandler(secret []byte, bucket string, store ObjectStore, index Index, instances Instances, imported func() bool, log *slog.Logger) (*Handler, error) {
	if len(secret) < 32 || bucket == "" || store == nil || index == nil || instances == nil || imported == nil || log == nil {
		return nil, errors.New("MCP storage handler requires a signing secret of at least 32 bytes, bucket, object store, object index, instance lookup, import state and logger")
	}
	return &Handler{
		secret: secret, maxSize: MaxObjectBytes, bucket: bucket, store: store, index: index, instances: instances,
		imported: imported, log: log, now: time.Now,
	}, nil
}

func errChanged() error {
	return fail(http.StatusPreconditionFailed, "the object changed; read it again and retry")
}

type apiError struct {
	status  int
	message string
}

func (e *apiError) Error() string { return e.message }

func fail(status int, message string) error { return &apiError{status: status, message: message} }

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := h.serve(w, r); err != nil {
		h.writeError(w, r, err)
	}
}

type grant struct{ workspaceID, instanceID string }

func (h *Handler) serve(w http.ResponseWriter, r *http.Request) error {
	if !h.imported() {
		w.Header().Set("Retry-After", "5")
		return fail(http.StatusServiceUnavailable, "MCP storage is indexing the objects written before its index; retry shortly")
	}
	instanceID, rest, ok := splitPath(r.URL.EscapedPath())
	if !ok {
		return fail(http.StatusNotFound, "not found")
	}
	g, err := h.authenticate(r, instanceID)
	if err != nil {
		return err
	}
	if rest == "/objects" {
		if r.Method != http.MethodGet {
			return fail(http.StatusMethodNotAllowed, "method not allowed")
		}
		return h.list(w, r, g)
	}
	escaped, ok := strings.CutPrefix(rest, "/objects/")
	if !ok {
		return fail(http.StatusNotFound, "not found")
	}
	relative, err := url.PathUnescape(escaped)
	if err != nil {
		return fail(http.StatusBadRequest, "path is not valid percent-encoding")
	}
	if err := ValidatePath(relative); err != nil {
		return fail(http.StatusBadRequest, err.Error())
	}
	switch r.Method {
	case http.MethodGet:
		return h.get(w, r, g, relative)
	case http.MethodHead:
		return h.head(w, r, g, relative)
	case http.MethodPut:
		return h.put(w, r, g, relative)
	case http.MethodDelete:
		return h.delete(w, r, g, relative)
	default:
		return fail(http.StatusMethodNotAllowed, "method not allowed")
	}
}

// splitPath takes /mcp/{instance_id}/storage{rest} apart.
func splitPath(escaped string) (instanceID, rest string, ok bool) {
	tail, ok := strings.CutPrefix(escaped, "/mcp/")
	if !ok {
		return "", "", false
	}
	instanceID, rest, ok = strings.Cut(tail, "/storage")
	if !ok || instanceID == "" || strings.Contains(instanceID, "/") {
		return "", "", false
	}
	return instanceID, rest, true
}

func (h *Handler) authenticate(r *http.Request, instanceID string) (grant, error) {
	token, ok := bearerToken(r.Header.Get("Authorization"))
	if !ok || token == "" {
		return grant{}, fail(http.StatusUnauthorized, "bearer token is required")
	}
	if !identifierRE.MatchString(instanceID) {
		return grant{}, fail(http.StatusBadRequest, "invalid instance_id")
	}
	inst, err := h.instances.Instance(r.Context(), instanceID)
	if errors.Is(err, ErrInstanceNotFound) {
		return grant{}, fail(http.StatusUnauthorized, "invalid MCP storage token")
	}
	if err != nil {
		h.log.Error("MCP storage could not load its MCP instance", "instance_id", instanceID, "error", err)
		return grant{}, fail(http.StatusServiceUnavailable, "MCP instance lookup failed")
	}
	if !identifierRE.MatchString(inst.WorkspaceID) {
		return grant{}, fail(http.StatusUnauthorized, "invalid MCP storage token")
	}
	g := grant{workspaceID: inst.WorkspaceID, instanceID: instanceID}
	err = verifyToken(token, h.secret, g.workspaceID, g.instanceID, h.now())
	if errors.Is(err, errClaimsMismatch) {
		return grant{}, fail(http.StatusForbidden, "the token does not grant this MCP instance")
	}
	if err != nil {
		return grant{}, fail(http.StatusUnauthorized, "invalid MCP storage token")
	}
	if enabled, err := Enabled(inst.Spec); err != nil || !enabled {
		return grant{}, fail(http.StatusForbidden, "storage is not enabled for this MCP instance")
	}
	return g, nil
}

// ValidatePath accepts a relative object path: no leading slash, no empty, "."
// or ".." segment, no backslash or control character, valid UTF-8, at most 512
// bytes.
func ValidatePath(value string) error {
	if value == "" {
		return errors.New("path is required")
	}
	if len(value) > maxPathBytes {
		return fmt.Errorf("path exceeds %d bytes", maxPathBytes)
	}
	if !utf8.ValidString(value) {
		return errors.New("path must be valid UTF-8")
	}
	for _, c := range value {
		if c < 0x20 || c == 0x7f || c == '\\' {
			return errors.New("path must not contain control characters or backslashes")
		}
	}
	for _, segment := range strings.Split(value, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return errors.New(`path must be relative, without empty, "." or ".." segments`)
		}
	}
	return nil
}

func objectPrefix(g grant) string {
	return "workspaces/" + g.workspaceID + "/apps/" + g.instanceID + "/"
}

func (h *Handler) object(r *http.Request, g grant, relative string) (Object, error) {
	o, ok, err := h.index.Get(r.Context(), g.workspaceID, g.instanceID, relative)
	if err != nil {
		return Object{}, fmt.Errorf("read MCP storage index: %w", err)
	}
	if !ok {
		return Object{}, fail(http.StatusNotFound, "object not found")
	}
	return o, nil
}

// get reads the row, then its body. A write that lands in between deletes
// the body the row named, so a missing body sends it back to the row: a newer
// version is read instead, a deleted object is not found.
func (h *Handler) get(w http.ResponseWriter, r *http.Request, g grant, relative string) error {
	o, err := h.object(r, g, relative)
	if err != nil {
		return err
	}
	out, err := h.store.GetObject(r.Context(), &s3.GetObjectInput{Bucket: aws.String(h.bucket), Key: aws.String(o.BodyKey)})
	for attempt := 0; isNotFound(err) && attempt < 3; attempt++ {
		current, lookupErr := h.object(r, g, relative)
		if lookupErr != nil {
			return lookupErr
		}
		if current.Version == o.Version {
			break
		}
		o = current
		out, err = h.store.GetObject(r.Context(), &s3.GetObjectInput{Bucket: aws.String(h.bucket), Key: aws.String(o.BodyKey)})
	}
	if err != nil {
		return fmt.Errorf("get MCP storage object body %s: %w", o.BodyKey, err)
	}
	defer func() {
		if err := out.Body.Close(); err != nil {
			h.log.Warn("MCP storage object body did not close", "key", o.BodyKey, "error", err)
		}
	}()
	if out.ContentLength != nil {
		o.Size = *out.ContentLength
	}
	writeObjectHeaders(w, o)
	w.WriteHeader(http.StatusOK)
	if _, err := io.Copy(w, out.Body); err != nil {
		h.log.Warn("MCP storage read was interrupted", "key", o.BodyKey, "error", err)
	}
	return nil
}

func (h *Handler) head(w http.ResponseWriter, r *http.Request, g grant, relative string) error {
	o, err := h.object(r, g, relative)
	if err != nil {
		return err
	}
	writeObjectHeaders(w, o)
	w.WriteHeader(http.StatusOK)
	return nil
}

func writeObjectHeaders(w http.ResponseWriter, o Object) {
	w.Header().Set("ETag", quoteETag(o.Version))
	w.Header().Set("Content-Type", o.ContentType)
	w.Header().Set("Content-Length", strconv.FormatInt(o.Size, 10))
}

func (h *Handler) put(w http.ResponseWriter, r *http.Request, g grant, relative string) error {
	ifMatch, ifNoneMatch := strings.TrimSpace(r.Header.Get("If-Match")), strings.TrimSpace(r.Header.Get("If-None-Match"))
	switch {
	case ifMatch == "" && ifNoneMatch == "":
		return fail(http.StatusPreconditionRequired, `a write requires If-Match: <etag> or If-None-Match: *`)
	case ifMatch != "" && ifNoneMatch != "":
		return fail(http.StatusBadRequest, "send exactly one of If-Match and If-None-Match")
	case ifNoneMatch != "" && ifNoneMatch != "*":
		return fail(http.StatusBadRequest, `If-None-Match accepts only "*"`)
	}
	if r.ContentLength > h.maxSize {
		return fail(http.StatusRequestEntityTooLarge, fmt.Sprintf("object exceeds %d bytes", h.maxSize))
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, h.maxSize))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return fail(http.StatusRequestEntityTooLarge, fmt.Sprintf("object exceeds %d bytes", h.maxSize))
		}
		return fail(http.StatusBadRequest, "could not read the request body")
	}
	contentType := strings.TrimSpace(r.Header.Get("Content-Type"))
	if contentType == "" {
		contentType = guessContentType(relative)
	}
	version, err := newVersion()
	if err != nil {
		return err
	}
	digest := sha256.Sum256(data)
	o := Object{
		InstanceID: g.instanceID, Path: relative, Version: version, Size: int64(len(data)),
		SHA256: hex.EncodeToString(digest[:]), ContentType: contentType, BodyKey: objectPrefix(g) + relative + "@" + version,
	}
	if _, err := h.store.PutObject(r.Context(), &s3.PutObjectInput{
		Bucket:         aws.String(h.bucket),
		Key:            aws.String(o.BodyKey),
		Body:           bytes.NewReader(data),
		ContentLength:  aws.Int64(o.Size),
		ContentType:    aws.String(contentType),
		ChecksumSHA256: aws.String(base64.StdEncoding.EncodeToString(digest[:])),
		Metadata:       map[string]string{"sha256": o.SHA256},
	}); err != nil {
		return fmt.Errorf("put MCP storage object body: %w", err)
	}
	var previous string
	var written bool
	if ifMatch == "" {
		written, err = h.index.Create(r.Context(), g.workspaceID, o)
	} else {
		previous, written, err = h.index.Replace(r.Context(), g.workspaceID, o, unquoteETag(ifMatch))
	}
	if err != nil {
		return fmt.Errorf("write MCP storage index for body %s: %w", o.BodyKey, err)
	}
	if !written {
		h.deleteBody(r.Context(), o.BodyKey, "refused")
		return errChanged()
	}
	if previous != "" {
		h.deleteBody(r.Context(), previous, "replaced")
	}
	etag := quoteETag(version)
	w.Header().Set("ETag", etag)
	writeJSON(w, http.StatusOK, map[string]any{"etag": etag, "size": len(data)}, h.log)
	return nil
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request, g grant, relative string) error {
	ifMatch := strings.TrimSpace(r.Header.Get("If-Match"))
	if ifMatch == "" {
		return fail(http.StatusPreconditionRequired, "a delete requires If-Match: <etag>")
	}
	bodyKey, deleted, err := h.index.Delete(r.Context(), g.workspaceID, g.instanceID, relative, unquoteETag(ifMatch))
	if err != nil {
		return fmt.Errorf("write MCP storage index: %w", err)
	}
	if !deleted {
		if _, err := h.object(r, g, relative); err != nil {
			return err
		}
		return errChanged()
	}
	h.deleteBody(r.Context(), bodyKey, "deleted")
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// deleteBody removes a body no row points to. The write it follows has
// already been answered for, so a failure leaves an orphan and is logged.
func (h *Handler) deleteBody(ctx context.Context, key, why string) {
	if _, err := h.store.DeleteObject(context.WithoutCancel(ctx), &s3.DeleteObjectInput{Bucket: aws.String(h.bucket), Key: aws.String(key)}); err != nil {
		h.log.Error("MCP storage left an orphaned object body", "key", key, "body", why, "error", err)
	}
}

// newVersion is a fresh version: random, so no two writes share a body key.
func newVersion() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate MCP storage object version: %w", err)
	}
	return hex.EncodeToString(b), nil
}

type listedObject struct {
	Path         string `json:"path"`
	Size         int64  `json:"size"`
	ETag         string `json:"etag"`
	LastModified string `json:"last_modified"`
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request, g grant) error {
	prefix := r.URL.Query().Get("prefix")
	if prefix != "" {
		if err := ValidatePath(strings.TrimSuffix(prefix, "/")); err != nil {
			return fail(http.StatusBadRequest, "prefix: "+err.Error())
		}
	}
	rows, err := h.index.List(r.Context(), g.workspaceID, g.instanceID, prefix)
	if err != nil {
		return fmt.Errorf("list MCP storage index: %w", err)
	}
	objects := make([]listedObject, 0, len(rows))
	for _, o := range rows {
		objects = append(objects, listedObject{
			Path: o.Path, Size: o.Size, ETag: quoteETag(o.Version), LastModified: o.UpdatedAt.UTC().Format(time.RFC3339),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"objects": objects}, h.log)
	return nil
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var api *apiError
	if errors.As(err, &api) {
		if api.status == http.StatusUnauthorized {
			w.Header().Set("WWW-Authenticate", `Bearer realm="mcp-storage"`)
		}
		writeJSON(w, api.status, map[string]string{"error": api.message}, h.log)
		return
	}
	h.log.Error("MCP storage request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	writeJSON(w, http.StatusBadGateway, map[string]string{"error": "object store request failed"}, h.log)
}

func writeJSON(w http.ResponseWriter, status int, body any, log *slog.Logger) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Warn("MCP storage response was not written", "error", err)
	}
}

func guessContentType(relative string) string {
	if t := mime.TypeByExtension(path.Ext(relative)); t != "" {
		return t
	}
	return "application/octet-stream"
}

func quoteETag(etag string) string {
	if etag == "" || strings.HasPrefix(etag, `"`) || strings.HasPrefix(etag, "W/") {
		return etag
	}
	return `"` + etag + `"`
}

// unquoteETag is the version an If-Match names; a weak or malformed tag names
// none, so it never matches.
func unquoteETag(etag string) string {
	if len(etag) >= 2 && strings.HasPrefix(etag, `"`) && strings.HasSuffix(etag, `"`) {
		return etag[1 : len(etag)-1]
	}
	return etag
}

func isNotFound(err error) bool {
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) && (apiErr.ErrorCode() == "NoSuchKey" || apiErr.ErrorCode() == "NotFound") {
		return true
	}
	var withStatus interface{ HTTPStatusCode() int }
	return errors.As(err, &withStatus) && withStatus.HTTPStatusCode() == http.StatusNotFound
}
