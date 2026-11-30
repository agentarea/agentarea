package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/store"
)

// OpenObjectStore is the object store and its bucket, opened only when there
// is an instance whose objects to read.
type OpenObjectStore func(ctx context.Context) (ObjectStore, string, error)

// ImportObjects indexes the objects every MCP instance wrote before
// mcp_storage_objects existed: each body stays at its key, and its version is
// the S3 ETag the API handed out for it, so an app's ETag still matches.
// Run by `agentarea mcp-storage import-objects` in one transaction q.
func ImportObjects(ctx context.Context, q db.Querier, open OpenObjectStore, log *slog.Logger) error {
	instances, err := store.StorageObjects{}.Instances(ctx, q)
	if err != nil || len(instances) == 0 {
		return err
	}
	objects, bucket, err := open(ctx)
	if err != nil {
		return fmt.Errorf("MCP storage import: %w", err)
	}
	imported := 0
	for _, inst := range instances {
		prefix := objectPrefix(grant{workspaceID: inst.WorkspaceID, instanceID: inst.ID})
		var token *string
		for {
			page, err := objects.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
				Bucket: aws.String(bucket), Prefix: aws.String(prefix), ContinuationToken: token,
			})
			if err != nil {
				return fmt.Errorf("list MCP storage objects under %s: %w", prefix, err)
			}
			for _, item := range page.Contents {
				o, err := readLegacyObject(ctx, objects, bucket, inst.ID, prefix, item)
				if err != nil {
					return err
				}
				if err := (store.StorageObjects{}).Import(ctx, q, inst.WorkspaceID, o); err != nil {
					return fmt.Errorf("index MCP storage object %s: %w", o.BodyKey, err)
				}
				imported++
			}
			if !aws.ToBool(page.IsTruncated) || page.NextContinuationToken == nil {
				break
			}
			token = page.NextContinuationToken
		}
	}
	log.InfoContext(ctx, "Indexed the MCP storage objects written before the index", "instances", len(instances), "objects", imported)
	return nil
}

func readLegacyObject(ctx context.Context, objects ObjectStore, bucket, instanceID, prefix string, item types.Object) (Object, error) {
	key := aws.ToString(item.Key)
	relative := strings.TrimPrefix(key, prefix)
	if err := ValidatePath(relative); err != nil {
		return Object{}, fmt.Errorf("MCP storage object %s has no valid path: %w", key, err)
	}
	if item.LastModified == nil {
		return Object{}, fmt.Errorf("MCP storage object %s has no last-modified time", key)
	}
	out, err := objects.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(bucket), Key: aws.String(key)})
	if err != nil {
		return Object{}, fmt.Errorf("read MCP storage object %s: %w", key, err)
	}
	digest := sha256.New()
	size, err := io.Copy(digest, out.Body)
	err = errors.Join(err, out.Body.Close())
	if err != nil {
		return Object{}, fmt.Errorf("read MCP storage object %s: %w", key, err)
	}
	version := unquoteETag(aws.ToString(out.ETag))
	if version == "" {
		return Object{}, fmt.Errorf("MCP storage object %s has no ETag", key)
	}
	return Object{
		InstanceID: instanceID, Path: relative, Version: version, Size: size, SHA256: hex.EncodeToString(digest.Sum(nil)),
		ContentType: aws.ToString(out.ContentType), BodyKey: key, UpdatedAt: *item.LastModified,
	}, nil
}
