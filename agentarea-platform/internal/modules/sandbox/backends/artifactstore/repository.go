// Package artifactstore persists only files explicitly published from a live
// sandbox. It is intentionally separate from the task input manifest and from
// the ephemeral workspace snapshot lifecycle.
package artifactstore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"mime"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/workspace"
)

var (
	artifactIDPattern = regexp.MustCompile(`^art_[0-9a-f]{32}$`)
	sha256Pattern     = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// declaredTypeKey marks an object whose content type an agent declared, as
// opposed to one the file extension gave.
const declaredTypeKey = "declared-type"

var ErrArtifactNotFound = errors.New("artifact_not_found")
var ErrArtifactQuotaExceeded = errors.New("artifact_quota_exceeded")

type Config struct {
	Bucket        string
	Prefix        string
	MaxBytes      int64
	MaxCount      int
	MaxTotalBytes int64
}

// ObjectStoreClient is the S3 surface the repository uses.
type ObjectStoreClient interface {
	GetObject(context.Context, *s3.GetObjectInput, ...func(*s3.Options)) (*s3.GetObjectOutput, error)
	HeadObject(context.Context, *s3.HeadObjectInput, ...func(*s3.Options)) (*s3.HeadObjectOutput, error)
	PutObject(context.Context, *s3.PutObjectInput, ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	ListObjectsV2(context.Context, *s3.ListObjectsV2Input, ...func(*s3.Options)) (*s3.ListObjectsV2Output, error)
}

type Repository struct {
	cfg       Config
	client    ObjectStoreClient
	published PublicationObserver
}

type Artifact struct {
	ID          string    `json:"id"`
	Path        string    `json:"path"`
	Name        string    `json:"name"`
	Size        int64     `json:"size"`
	ContentType string    `json:"content_type"`
	SHA256      string    `json:"sha256"`
	CreatedAt   time.Time `json:"created_at"`
	objectKey   string
}

func ConfigFromWorkspace(workspaceConfig workspace.RepositoryConfig) Config {
	return Config{
		Bucket:        workspaceConfig.Bucket,
		Prefix:        workspaceConfig.Prefix,
		MaxBytes:      workspaceConfig.MaxFileBytes,
		MaxCount:      workspaceConfig.MaxFiles,
		MaxTotalBytes: workspaceConfig.MaxBytes,
	}
}

func New(cfg Config, client ObjectStoreClient) (*Repository, error) {
	if cfg.Bucket == "" || client == nil {
		return nil, fmt.Errorf("artifact bucket and S3 client are required")
	}
	if cfg.MaxBytes <= 0 || cfg.MaxCount <= 0 || cfg.MaxTotalBytes <= 0 || cfg.MaxBytes > cfg.MaxTotalBytes {
		return nil, fmt.Errorf("artifact file, count, and total byte limits must be positive and internally consistent")
	}
	cfg.Prefix = strings.Trim(cfg.Prefix, "/")
	return &Repository{cfg: cfg, client: client}, nil
}

func (r *Repository) Publish(ctx context.Context, workspaceID, taskID, sourcePath, contentType string, content []byte) (Artifact, error) {
	return r.PublishStream(ctx, workspaceID, taskID, sourcePath, contentType, bytes.NewReader(content), int64(len(content)))
}

// PublishStream promotes one live sandbox file without routing its bytes
// through JSON/base64 or retaining the whole object in manager memory. A
// bounded temporary spool establishes the digest before the content-addressed
// S3 key is chosen; the spool is removed on every path.
func (r *Repository) PublishStream(ctx context.Context, workspaceID, taskID, sourcePath, contentType string, source io.Reader, expectedSize int64) (Artifact, error) {
	if err := workspace.ValidateIdentifier("workspace_id", workspaceID); err != nil {
		return Artifact{}, err
	}
	if err := workspace.ValidateIdentifier("task_id", taskID); err != nil {
		return Artifact{}, err
	}
	normalized, err := workspace.NormalizeRelativePath(sourcePath)
	if err != nil {
		return Artifact{}, err
	}
	if source == nil || expectedSize < 0 || expectedSize > r.cfg.MaxBytes {
		return Artifact{}, fmt.Errorf("artifact exceeds %d byte limit", r.cfg.MaxBytes)
	}
	temp, err := os.CreateTemp("", "agentarea-artifact-*")
	if err != nil {
		return Artifact{}, fmt.Errorf("create artifact spool: %w", err)
	}
	tempName := temp.Name()
	defer func() {
		_ = temp.Close()
		_ = os.Remove(tempName)
	}()
	hasher := sha256.New()
	written, err := io.Copy(io.MultiWriter(temp, hasher), io.LimitReader(source, expectedSize+1))
	if err != nil {
		return Artifact{}, fmt.Errorf("spool artifact: %w", err)
	}
	if written != expectedSize {
		return Artifact{}, fmt.Errorf("artifact size changed during publication: got %d, expected %d", written, expectedSize)
	}
	if err := temp.Sync(); err != nil {
		return Artifact{}, fmt.Errorf("sync artifact spool: %w", err)
	}
	if _, err := temp.Seek(0, io.SeekStart); err != nil {
		return Artifact{}, fmt.Errorf("rewind artifact spool: %w", err)
	}
	digest := hasher.Sum(nil)
	hash := hex.EncodeToString(digest)
	id := deriveArtifactID(normalized, hash)
	stored, err := r.stored(ctx, workspaceID, taskID)
	if err != nil {
		return Artifact{}, err
	}
	published, err := r.admit(stored, id, expectedSize)
	if err != nil {
		return Artifact{}, err
	}
	name := path.Base(normalized)
	declared := contentType != ""
	if !declared {
		if contentType, err = r.declaredType(ctx, workspaceID, taskID, stored, normalized); err != nil {
			return Artifact{}, err
		}
		declared = contentType != ""
	}
	if !declared {
		contentType = mime.TypeByExtension(path.Ext(name))
		if contentType == "" {
			contentType = "application/octet-stream"
		}
	}
	key := path.Join(r.artifactPrefix(workspaceID, taskID), id, name)
	now := time.Now().UTC()
	write := !published
	if published {
		head, err := r.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(r.cfg.Bucket), Key: aws.String(key)})
		if err != nil || aws.ToInt64(head.ContentLength) != expectedSize || head.Metadata["sha256"] != hash {
			return Artifact{}, fmt.Errorf("artifact identity collision")
		}
		current := aws.ToString(head.ContentType)
		if !declared || (current == contentType && head.Metadata[declaredTypeKey] != "") {
			contentType = current
			if head.LastModified != nil {
				now = head.LastModified.UTC()
			}
		} else {
			write = true
		}
	}
	if write {
		metadata := map[string]string{
			"sha256":      hash,
			"source-path": base64.RawURLEncoding.EncodeToString([]byte(normalized)),
		}
		if declared {
			metadata[declaredTypeKey] = "true"
		}
		if _, err := r.client.PutObject(ctx, &s3.PutObjectInput{
			Bucket:         aws.String(r.cfg.Bucket),
			Key:            aws.String(key),
			Body:           temp,
			ContentLength:  aws.Int64(expectedSize),
			ContentType:    aws.String(contentType),
			ChecksumSHA256: aws.String(base64.StdEncoding.EncodeToString(digest)),
			Metadata:       metadata,
		}); err != nil {
			return Artifact{}, fmt.Errorf("publish artifact: %w", err)
		}
	}
	artifact := Artifact{ID: id, Path: normalized, Name: name, Size: expectedSize, ContentType: contentType, SHA256: hash, CreatedAt: now, objectKey: key}
	if err := r.observePublication(ctx, workspaceID, taskID, artifact); err != nil {
		return Artifact{}, err
	}
	return artifact, nil
}

func (r *Repository) List(ctx context.Context, workspaceID, taskID string) ([]Artifact, error) {
	if err := workspace.ValidateIdentifier("workspace_id", workspaceID); err != nil {
		return nil, err
	}
	if err := workspace.ValidateIdentifier("task_id", taskID); err != nil {
		return nil, err
	}
	prefix := r.artifactPrefix(workspaceID, taskID) + "/"
	var token *string
	items := make([]Artifact, 0)
	for {
		page, err := r.client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
			Bucket:            aws.String(r.cfg.Bucket),
			Prefix:            aws.String(prefix),
			ContinuationToken: token,
		})
		if err != nil {
			return nil, fmt.Errorf("list artifacts: %w", err)
		}
		for _, object := range page.Contents {
			key := aws.ToString(object.Key)
			relative := strings.TrimPrefix(key, prefix)
			parts := strings.Split(relative, "/")
			if len(parts) != 2 || !artifactIDPattern.MatchString(parts[0]) || parts[1] == "" {
				continue
			}
			head, err := r.client.HeadObject(ctx, &s3.HeadObjectInput{
				Bucket: aws.String(r.cfg.Bucket),
				Key:    aws.String(key),
			})
			if err != nil {
				return nil, fmt.Errorf("read artifact metadata: %w", err)
			}
			hash := head.Metadata["sha256"]
			if !sha256Pattern.MatchString(hash) {
				return nil, fmt.Errorf("artifact %q has no valid content identity", parts[0])
			}
			encoded := head.Metadata["source-path"]
			decoded, decodeErr := base64.RawURLEncoding.DecodeString(encoded)
			if encoded == "" || decodeErr != nil {
				return nil, fmt.Errorf("artifact %q has invalid source path metadata", parts[0])
			}
			sourcePath, normalizeErr := workspace.NormalizeRelativePath(string(decoded))
			if normalizeErr != nil {
				return nil, fmt.Errorf("artifact %q has invalid source path: %w", parts[0], normalizeErr)
			}
			if deriveArtifactID(sourcePath, hash) != parts[0] {
				return nil, fmt.Errorf("artifact %q identity does not match its path and digest", parts[0])
			}
			createdAt := time.Time{}
			if head.LastModified != nil {
				createdAt = head.LastModified.UTC()
			} else if object.LastModified != nil {
				createdAt = object.LastModified.UTC()
			}
			items = append(items, Artifact{
				ID:          parts[0],
				Path:        sourcePath,
				Name:        parts[1],
				Size:        aws.ToInt64(head.ContentLength),
				ContentType: aws.ToString(head.ContentType),
				SHA256:      hash,
				CreatedAt:   createdAt,
				objectKey:   key,
			})
		}
		if !aws.ToBool(page.IsTruncated) || page.NextContinuationToken == nil {
			break
		}
		token = page.NextContinuationToken
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].ID < items[j].ID
		}
		return items[i].CreatedAt.After(items[j].CreatedAt)
	})
	return items, nil
}

func (r *Repository) Get(ctx context.Context, workspaceID, taskID, artifactID string) (Artifact, []byte, error) {
	artifact, content, err := r.Open(ctx, workspaceID, taskID, artifactID)
	if err != nil {
		return Artifact{}, nil, err
	}
	defer func() { _ = content.Close() }()
	data, err := io.ReadAll(content)
	if err != nil {
		return Artifact{}, nil, fmt.Errorf("read artifact: %w", err)
	}
	return artifact, data, nil
}

// Open returns a verified streaming artifact body. Identity and metadata are
// validated before any bytes are exposed; size and SHA-256 are checked as the
// caller reaches EOF so the API can relay large artifacts in constant memory.
func (r *Repository) Open(ctx context.Context, workspaceID, taskID, artifactID string) (Artifact, io.ReadCloser, error) {
	if err := workspace.ValidateIdentifier("workspace_id", workspaceID); err != nil {
		return Artifact{}, nil, err
	}
	if err := workspace.ValidateIdentifier("task_id", taskID); err != nil {
		return Artifact{}, nil, err
	}
	if !artifactIDPattern.MatchString(artifactID) {
		return Artifact{}, nil, ErrArtifactNotFound
	}
	prefix := path.Join(r.artifactPrefix(workspaceID, taskID), artifactID) + "/"
	page, err := r.client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{Bucket: aws.String(r.cfg.Bucket), Prefix: aws.String(prefix), MaxKeys: aws.Int32(2)})
	if err != nil {
		return Artifact{}, nil, err
	}
	if len(page.Contents) != 1 {
		return Artifact{}, nil, ErrArtifactNotFound
	}
	key := aws.ToString(page.Contents[0].Key)
	object, err := r.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(r.cfg.Bucket), Key: aws.String(key)})
	if err != nil {
		return Artifact{}, nil, err
	}
	size := aws.ToInt64(object.ContentLength)
	if size < 0 || size > r.cfg.MaxBytes {
		_ = object.Body.Close()
		return Artifact{}, nil, fmt.Errorf("artifact exceeds %d byte limit", r.cfg.MaxBytes)
	}
	hash := object.Metadata["sha256"]
	if !sha256Pattern.MatchString(hash) {
		_ = object.Body.Close()
		return Artifact{}, nil, fmt.Errorf("artifact checksum verification failed")
	}
	encoded := object.Metadata["source-path"]
	decoded, decodeErr := base64.RawURLEncoding.DecodeString(encoded)
	if encoded == "" || decodeErr != nil {
		_ = object.Body.Close()
		return Artifact{}, nil, fmt.Errorf("artifact has invalid source path metadata")
	}
	sourcePath, normalizeErr := workspace.NormalizeRelativePath(string(decoded))
	if normalizeErr != nil {
		_ = object.Body.Close()
		return Artifact{}, nil, fmt.Errorf("artifact has invalid source path: %w", normalizeErr)
	}
	if deriveArtifactID(sourcePath, hash) != artifactID {
		_ = object.Body.Close()
		return Artifact{}, nil, fmt.Errorf("artifact identity does not match its path and digest")
	}
	createdAt := time.Time{}
	if object.LastModified != nil {
		createdAt = object.LastModified.UTC()
	}
	item := Artifact{ID: artifactID, Path: sourcePath, Name: path.Base(key), Size: size, ContentType: aws.ToString(object.ContentType), SHA256: hash, CreatedAt: createdAt, objectKey: key}
	return item, &verifyingReadCloser{source: object.Body, expectedSize: size, expectedSHA256: hash, hasher: sha256.New()}, nil
}

type storedArtifact struct {
	id, name string
	size     int64
	modified time.Time
}

// stored is the task's artifacts as the bucket lists them. An S3 object appears
// whole or not at all, so a listed artifact is a complete one.
func (r *Repository) stored(ctx context.Context, workspaceID, taskID string) ([]storedArtifact, error) {
	prefix := r.artifactPrefix(workspaceID, taskID) + "/"
	var out []storedArtifact
	var token *string
	for {
		page, err := r.client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{Bucket: aws.String(r.cfg.Bucket), Prefix: aws.String(prefix), ContinuationToken: token})
		if err != nil {
			return nil, fmt.Errorf("list artifacts: %w", err)
		}
		for _, object := range page.Contents {
			parts := strings.Split(strings.TrimPrefix(aws.ToString(object.Key), prefix), "/")
			if len(parts) == 2 && artifactIDPattern.MatchString(parts[0]) && parts[1] != "" {
				out = append(out, storedArtifact{id: parts[0], name: parts[1], size: aws.ToInt64(object.Size), modified: aws.ToTime(object.LastModified)})
			}
		}
		if !aws.ToBool(page.IsTruncated) || page.NextContinuationToken == nil {
			break
		}
		token = page.NextContinuationToken
	}
	return out, nil
}

// admit is the task's artifact quota, counted from what is stored: true when
// the artifact is already published.
func (r *Repository) admit(stored []storedArtifact, artifactID string, size int64) (bool, error) {
	sizes := map[string]int64{}
	for _, a := range stored {
		sizes[a.id] += a.size
	}
	if existing, ok := sizes[artifactID]; ok {
		if existing != size {
			return false, fmt.Errorf("artifact quota identity collision")
		}
		return true, nil
	}
	var total int64
	for _, n := range sizes {
		total += n
	}
	if len(sizes)+1 > r.cfg.MaxCount || size > r.cfg.MaxTotalBytes-total {
		return false, fmt.Errorf("%w: artifact count or total bytes would exceed policy", ErrArtifactQuotaExceeded)
	}
	return false, nil
}

// declaredType is the media type last declared for sourcePath in the task, "" when none
// was: a file changed without a new declaration is still the format its path was declared as.
func (r *Repository) declaredType(ctx context.Context, workspaceID, taskID string, stored []storedArtifact, sourcePath string) (string, error) {
	name := path.Base(sourcePath)
	encoded := base64.RawURLEncoding.EncodeToString([]byte(sourcePath))
	var versions []storedArtifact
	for _, a := range stored {
		if a.name == name {
			versions = append(versions, a)
		}
	}
	sort.Slice(versions, func(i, j int) bool {
		if versions[i].modified.Equal(versions[j].modified) {
			return versions[i].id < versions[j].id
		}
		return versions[i].modified.After(versions[j].modified)
	})
	for _, a := range versions {
		key := path.Join(r.artifactPrefix(workspaceID, taskID), a.id, a.name)
		head, err := r.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(r.cfg.Bucket), Key: aws.String(key)})
		if err != nil {
			return "", fmt.Errorf("read artifact metadata: %w", err)
		}
		if head.Metadata["source-path"] == encoded && head.Metadata[declaredTypeKey] != "" {
			return aws.ToString(head.ContentType), nil
		}
	}
	return "", nil
}

type verifyingReadCloser struct {
	source         io.ReadCloser
	expectedSize   int64
	expectedSHA256 string
	hasher         hash.Hash
	read           int64
	verified       bool
}

func (r *verifyingReadCloser) Read(buffer []byte) (int, error) {
	n, err := r.source.Read(buffer)
	if n > 0 {
		r.read += int64(n)
		_, _ = r.hasher.Write(buffer[:n])
		if r.read > r.expectedSize {
			return n, fmt.Errorf("artifact size exceeds declared length")
		}
	}
	if errors.Is(err, io.EOF) && !r.verified {
		r.verified = true
		if r.read != r.expectedSize || hex.EncodeToString(r.hasher.Sum(nil)) != r.expectedSHA256 {
			return n, fmt.Errorf("artifact checksum verification failed")
		}
	}
	return n, err
}

func (r *verifyingReadCloser) Close() error { return r.source.Close() }

func (r *Repository) artifactPrefix(workspaceID, taskID string) string {
	base := path.Join("workspaces", workspaceID, "tasks", taskID, "artifacts")
	if r.cfg.Prefix == "" {
		return base
	}
	return path.Join(r.cfg.Prefix, base)
}

func deriveArtifactID(sourcePath, hash string) string {
	identity := sha256.Sum256([]byte(sourcePath + "\x00" + hash))
	return "art_" + hex.EncodeToString(identity[:16])
}
