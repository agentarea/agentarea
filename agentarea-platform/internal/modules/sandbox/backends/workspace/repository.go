package workspace

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/config"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/domain"
)

var (
	ErrWorkspaceNotFound = errors.New("workspace_not_found")
	ErrQuotaExceeded     = errors.New("workspace_quota_exceeded")
)

type RepositoryConfig struct {
	Bucket         string
	Prefix         string
	Region         string
	Endpoint       string
	SignedURLTTL   time.Duration
	MaxFiles       int
	MaxFileBytes   int64
	MaxBytes       int64
	ForcePathStyle bool
	// AccessKey and SecretKey are AGENTAREA_S3_ACCESS_KEY / _SECRET_KEY, the
	// object store's own credentials. The store is usually not AWS, so the AWS
	// SDK's AWS_* chain is used only when both are unset (an IAM role); app
	// builds the client from them.
	AccessKey string
	SecretKey string
}

type s3Client interface {
	GetObject(context.Context, *s3.GetObjectInput, ...func(*s3.Options)) (*s3.GetObjectOutput, error)
	HeadObject(context.Context, *s3.HeadObjectInput, ...func(*s3.Options)) (*s3.HeadObjectOutput, error)
	PutObject(context.Context, *s3.PutObjectInput, ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	ListObjectsV2(context.Context, *s3.ListObjectsV2Input, ...func(*s3.Options)) (*s3.ListObjectsV2Output, error)
}

type s3Presigner interface {
	PresignGetObject(context.Context, *s3.GetObjectInput, ...func(*s3.PresignOptions)) (*v4.PresignedHTTPRequest, error)
}

// Repository is the data plane's reader of task files (layout in
// sandbox/domain/taskfiles.go) and the writer of execution output.
type Repository struct {
	cfg     RepositoryConfig
	client  s3Client
	presign s3Presigner
}

// LoadConfig reads the workspace store and its quotas; l reports what is
// missing or malformed. The S3 endpoint, region and credentials are the
// object store app builds the client for.
func LoadConfig(l *config.Loader) RepositoryConfig {
	cfg := RepositoryConfig{
		Bucket:       l.StringEnv("AGENTAREA_SANDBOX_S3_BUCKET", l.StringEnv("AGENTAREA_S3_ARTIFACTS_BUCKET", "")),
		Prefix:       strings.Trim(l.StringEnv("AGENTAREA_SANDBOX_S3_PREFIX", ""), "/"),
		Region:       l.StringEnv("AGENTAREA_SANDBOX_S3_REGION", l.StringEnv("AGENTAREA_S3_REGION", "us-east-1")),
		Endpoint:     strings.TrimRight(l.StringEnv("AGENTAREA_SANDBOX_S3_ENDPOINT", l.StringEnv("AGENTAREA_S3_ENDPOINT", "")), "/"),
		MaxFiles:     int(requiredPositiveInt(l, "AGENTAREA_SANDBOX_MAX_FILES", strconv.IntSize)),
		MaxFileBytes: requiredPositiveInt(l, "AGENTAREA_SANDBOX_MAX_FILE_SIZE", 64),
		MaxBytes:     requiredPositiveInt(l, "AGENTAREA_SANDBOX_MAX_TOTAL_SIZE", 64),
		AccessKey:    l.StringEnv("AGENTAREA_S3_ACCESS_KEY", ""),
		SecretKey:    l.StringEnv("AGENTAREA_S3_SECRET_KEY", ""),
	}
	ttl, err := time.ParseDuration(l.StringEnv("AGENTAREA_SANDBOX_S3_URL_TTL", ""))
	if err != nil || ttl <= 0 {
		l.Fail("AGENTAREA_SANDBOX_S3_URL_TTL", errors.New("must be a positive duration"))
	}
	cfg.SignedURLTTL = ttl
	forcePathStyle, err := strconv.ParseBool(l.StringEnv("AGENTAREA_SANDBOX_S3_PATH_STYLE", ""))
	if err != nil {
		l.Fail("AGENTAREA_SANDBOX_S3_PATH_STYLE", errors.New("must be true or false"))
	}
	cfg.ForcePathStyle = forcePathStyle
	if cfg.Bucket == "" {
		l.Fail("AGENTAREA_SANDBOX_S3_BUCKET", errors.New("workspace S3 bucket is required; set AGENTAREA_SANDBOX_S3_BUCKET or AGENTAREA_S3_ARTIFACTS_BUCKET"))
	}
	return cfg
}

func requiredPositiveInt(l *config.Loader, name string, bits int) int64 {
	value, err := strconv.ParseInt(l.StringEnv(name, ""), 10, bits)
	if err != nil || value <= 0 {
		l.Fail(name, errors.New("must be a positive integer"))
	}
	return value
}

func NewRepository(cfg RepositoryConfig, client s3Client, presigner s3Presigner) (*Repository, error) {
	if cfg.Bucket == "" || client == nil || presigner == nil {
		return nil, fmt.Errorf("workspace bucket, S3 client, and presigner are required")
	}
	if cfg.SignedURLTTL <= 0 || cfg.MaxFiles <= 0 || cfg.MaxFileBytes <= 0 || cfg.MaxBytes <= 0 || cfg.MaxFileBytes > cfg.MaxBytes {
		return nil, fmt.Errorf("workspace signed URL TTL and quota limits must be positive and internally consistent")
	}
	return &Repository{cfg: cfg, client: client, presign: presigner}, nil
}

// PutExecutionOutput persists a bounded command stream as an immutable,
// content-addressed task object. The
// session model keeps the live workspace on the sandbox's own disk, so output
// offload only needs the task identity, not a manifest generation. The returned
// entry carries no credentials or signed transfer URL and is safe to persist in
// control-plane records.
func (r *Repository) PutExecutionOutput(ctx context.Context, workspaceID, taskID, executionID, stream string, content []byte) (Entry, error) {
	if err := ValidateIdentifier("workspace_id", workspaceID); err != nil {
		return Entry{}, err
	}
	if err := ValidateIdentifier("task_id", taskID); err != nil {
		return Entry{}, err
	}
	if err := ValidateIdentifier("execution_id", executionID); err != nil {
		return Entry{}, err
	}
	if stream != "stdout" && stream != "stderr" {
		return Entry{}, fmt.Errorf("execution output stream must be stdout or stderr")
	}
	if int64(len(content)) > r.cfg.MaxFileBytes {
		return Entry{}, fmt.Errorf("%w: execution %s exceeds %d bytes", ErrQuotaExceeded, stream, r.cfg.MaxFileBytes)
	}
	digest := sha256.Sum256(content)
	hash := hex.EncodeToString(digest[:])
	key := path.Join(r.taskPrefix(workspaceID, taskID), "objects", hash)
	objectURI := r.objectURI(key)
	_, putErr := r.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:         aws.String(r.cfg.Bucket),
		Key:            aws.String(key),
		Body:           bytes.NewReader(content),
		ContentLength:  aws.Int64(int64(len(content))),
		ContentType:    aws.String("text/plain; charset=utf-8"),
		ChecksumSHA256: aws.String(base64.StdEncoding.EncodeToString(digest[:])),
		Metadata:       map[string]string{"sha256": hash},
	})
	if putErr != nil {
		return Entry{}, fmt.Errorf("store execution %s: %w", stream, putErr)
	}
	if err := r.verifyObjectBody(ctx, workspaceID, taskID, objectURI, hash, int64(len(content))); err != nil {
		return Entry{}, fmt.Errorf("verify immutable execution %s: %w", stream, err)
	}
	head, err := r.headObject(ctx, objectURI)
	if err != nil {
		return Entry{}, fmt.Errorf("read immutable execution %s identity: %w", stream, err)
	}
	versionOrETag := ""
	if head.VersionId != nil && *head.VersionId != "" {
		versionOrETag = "version:" + *head.VersionId
	} else if head.ETag != nil {
		versionOrETag = strings.Trim(*head.ETag, `"`)
	}
	entry := Entry{
		RelativePath:        path.Join(".agentarea", "executions", executionID, stream+".txt"),
		ObjectURI:           objectURI,
		ObjectVersionOrETag: versionOrETag,
		SHA256:              hash,
		Size:                int64(len(content)),
		ContentType:         "text/plain; charset=utf-8",
		Mode:                0o600,
	}
	if err := entry.Validate(); err != nil {
		return Entry{}, fmt.Errorf("invalid execution output ref: %w", err)
	}
	return entry, nil
}

func (r *Repository) verifyObjectBody(ctx context.Context, workspaceID, taskID, objectURI, expectedHash string, expectedSize int64) error {
	bucket, key, err := r.authorizeObjectURI(workspaceID, taskID, objectURI, "objects/"+expectedHash)
	if err != nil {
		return err
	}
	head, err := r.headObject(ctx, objectURI)
	if err != nil {
		return err
	}
	if head.ContentLength == nil || *head.ContentLength != expectedSize || head.Metadata["sha256"] != expectedHash {
		return fmt.Errorf("object size/checksum metadata mismatch")
	}
	object, err := r.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(bucket), Key: aws.String(key)})
	if err != nil {
		return err
	}
	defer func() { _ = object.Body.Close() }()
	hasher := sha256.New()
	written, err := io.Copy(hasher, io.LimitReader(object.Body, expectedSize+1))
	if err != nil || written != expectedSize || hex.EncodeToString(hasher.Sum(nil)) != expectedHash {
		return fmt.Errorf("object body verification failed")
	}
	return nil
}

func (r *Repository) headObject(ctx context.Context, objectURI string) (*s3.HeadObjectOutput, error) {
	parsed, err := url.Parse(objectURI)
	if err != nil {
		return nil, err
	}
	return r.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(parsed.Host), Key: aws.String(strings.TrimPrefix(parsed.Path, "/")), ChecksumMode: types.ChecksumModeEnabled})
}

func (r *Repository) authorizeObjectURI(workspaceID, taskID, objectURI, suffix string) (string, string, error) {
	parsed, err := url.Parse(objectURI)
	if err != nil || parsed.Scheme != "s3" || parsed.Host != r.cfg.Bucket || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", "", fmt.Errorf("workspace object uses an unauthorized bucket or URI")
	}
	key := strings.TrimPrefix(parsed.Path, "/")
	expected := path.Join(r.taskPrefix(workspaceID, taskID), suffix)
	if key != expected {
		return "", "", fmt.Errorf("workspace object is outside the authorized task prefix")
	}
	return parsed.Host, key, nil
}

func (r *Repository) taskPrefix(workspaceID, taskID string) string {
	return domain.TaskKeyPrefix(workspaceID, taskID)
}

func (r *Repository) objectURI(key string) string {
	return "s3://" + r.cfg.Bucket + "/" + key
}

func isNotFound(err error) bool {
	var apiErr smithy.APIError
	return errors.As(err, &apiErr) && (apiErr.ErrorCode() == "NoSuchKey" || apiErr.ErrorCode() == "NotFound" || apiErr.ErrorCode() == "404")
}

func flattenHeaders(headers map[string][]string) map[string]string {
	if len(headers) == 0 {
		return nil
	}
	flattened := make(map[string]string, len(headers))
	for key, values := range headers {
		flattened[key] = strings.Join(values, ",")
	}
	return flattened
}

