package workspace

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/domain"
)

// The sandbox manager keeps a sandbox's files in its task's files/ before the sandbox goes,
// each one object with its sha256, as the platform writes a task file.

func (r *Repository) savedKey(workspaceID, taskID, relative string) (string, error) {
	if err := ValidateIdentifier("workspace_id", workspaceID); err != nil {
		return "", err
	}
	if err := ValidateIdentifier("task_id", taskID); err != nil {
		return "", err
	}
	clean, err := NormalizeRelativePath(relative)
	if err != nil || clean != relative {
		return "", fmt.Errorf("sandbox file %q has an invalid path", relative)
	}
	return domain.TaskFilesPrefix(workspaceID, taskID) + clean, nil
}

// SavedDigest is the sha256 of the task file at relative; "" when there is none or it was
// stored without one, which no sandbox file matches.
func (r *Repository) SavedDigest(ctx context.Context, workspaceID, taskID, relative string) (string, error) {
	key, err := r.savedKey(workspaceID, taskID, relative)
	if err != nil {
		return "", err
	}
	head, err := r.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(r.cfg.Bucket), Key: aws.String(key)})
	if isNotFound(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read the saved %s: %w", relative, err)
	}
	digest := head.Metadata["sha256"]
	if len(digest) != 64 || !isLowerHex(digest) {
		return "", nil
	}
	return digest, nil
}

// SavedSizes is every task file's size, by path: what the task's limits count.
func (r *Repository) SavedSizes(ctx context.Context, workspaceID, taskID string) (map[string]int64, error) {
	if _, err := r.savedKey(workspaceID, taskID, "x"); err != nil {
		return nil, err
	}
	root := domain.TaskFilesPrefix(workspaceID, taskID)
	out := map[string]int64{}
	err := r.list(ctx, root, func(o s3Object) error {
		out[strings.TrimPrefix(o.key, root)] = o.size
		return nil
	})
	return out, err
}

// SaveFile stores body, size bytes whose sha256 is digest, as the task file at relative.
func (r *Repository) SaveFile(ctx context.Context, workspaceID, taskID, relative string, body io.Reader, size int64, digest string) error {
	key, err := r.savedKey(workspaceID, taskID, relative)
	if err != nil {
		return err
	}
	raw, err := hex.DecodeString(digest)
	if err != nil || len(raw) != 32 {
		return fmt.Errorf("sandbox file %q has an invalid sha256", relative)
	}
	_, err = r.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(r.cfg.Bucket), Key: aws.String(key), Body: body, ContentLength: aws.Int64(size),
		ContentType: aws.String(domain.ContentTypeOf(relative)), ChecksumSHA256: aws.String(base64.StdEncoding.EncodeToString(raw)),
		Metadata: map[string]string{"sha256": digest},
	})
	if err != nil {
		return fmt.Errorf("save %s: %w", relative, err)
	}
	return nil
}

// MarkSaved records that the task's sandbox files were saved at at.
func (r *Repository) MarkSaved(ctx context.Context, workspaceID, taskID string, at time.Time) error {
	if _, err := r.savedKey(workspaceID, taskID, "x"); err != nil {
		return err
	}
	body, err := json.Marshal(map[string]string{"saved_at": at.UTC().Format(time.RFC3339)})
	if err != nil {
		return err
	}
	_, err = r.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(r.cfg.Bucket), Key: aws.String(domain.TaskSavedMarkerKey(workspaceID, taskID)),
		Body: bytes.NewReader(body), ContentLength: aws.Int64(int64(len(body))), ContentType: aws.String("application/json"),
	})
	if err != nil {
		return fmt.Errorf("mark the task's sandbox files saved: %w", err)
	}
	return nil
}
