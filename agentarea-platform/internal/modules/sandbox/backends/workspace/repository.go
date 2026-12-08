package workspace

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/config"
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
