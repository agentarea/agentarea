package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/store"
)

// importLock names the advisory lock that serializes the import across the
// mcp role's processes.
const importLock = "mcp-storage-import"

// versionedBody is a body key's tail as the API writes it: {path}@{version}.
var versionedBody = regexp.MustCompile(`@[0-9a-f]{32}$`)

const (
	importRetryFirst = time.Second
	importRetryMax   = time.Minute
)

// Importer indexes the objects MCP apps wrote before mcp_storage_objects
// existed, once for the platform, before the storage API serves: the API
// answers nothing until Imported, so no app reads an object it holds as
// absent and starts over on an empty one.
type Importer struct {
	db      db.Database
	objects ObjectStore
	bucket  string
	log     *slog.Logger
	done    atomic.Bool
}

// NewImporter reads bucket through objects and records the import in database.
func NewImporter(database db.Database, objects ObjectStore, bucket string, log *slog.Logger) *Importer {
	return &Importer{db: database, objects: objects, bucket: bucket, log: log}
}

// Imported reports whether the import is recorded.
func (i *Importer) Imported() bool { return i.done.Load() }

// Run imports, retrying a failure until it is recorded, then holds until ctx
// ends, as a component of the role.
func (i *Importer) Run(ctx context.Context) error {
	wait := importRetryFirst
	for {
		err := i.importOnce(ctx)
		if err == nil {
			i.done.Store(true)
			<-ctx.Done()
			return nil
		}
		if ctx.Err() != nil {
			return nil
		}
		i.log.ErrorContext(ctx, "MCP storage is not serving: the objects written before its index are not imported", "retry_in", wait, "error", err)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		}
		wait = min(2*wait, importRetryMax)
	}
}

func (i *Importer) importOnce(ctx context.Context) error {
	return i.db.Lock(ctx, db.TextKey(importLock), func(ctx context.Context, q db.Querier) error {
		done, err := store.StorageObjects{}.Imported(ctx, q)
		if err != nil || done {
			return err
		}
		if err := importObjects(ctx, q, i.objects, i.bucket, i.log); err != nil {
			return err
		}
		return store.StorageObjects{}.RecordImport(ctx, q)
	})
}

// importObjects indexes every instance's objects written before the index:
// each body stays at its key, and its version is the S3 ETag the API handed
// out for it, so an app's ETag still matches.
func importObjects(ctx context.Context, q db.Querier, objects ObjectStore, bucket string, log *slog.Logger) error {
	instances, err := store.StorageObjects{}.Instances(ctx, q)
	if err != nil {
		return err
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
				key := aws.ToString(item.Key)
				relative := strings.TrimPrefix(key, prefix)
				if versionedBody.MatchString(relative) {
					continue
				}
				if err := ValidatePath(relative); err != nil {
					log.WarnContext(ctx, "MCP storage left out an object no app could have written", "key", key, "error", err)
					continue
				}
				o, err := readLegacyObject(ctx, objects, bucket, inst.ID, relative, item)
				if err != nil {
					return err
				}
				held, err := store.StorageObjects{}.Import(ctx, q, inst.WorkspaceID, o)
				if err != nil {
					return fmt.Errorf("index MCP storage object %s: %w", o.BodyKey, err)
				}
				if held != "" {
					log.WarnContext(ctx, "MCP storage left out an object written before its index: the path already holds a newer one",
						"key", key, "indexed", held)
					continue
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

func readLegacyObject(ctx context.Context, objects ObjectStore, bucket, instanceID, relative string, item types.Object) (Object, error) {
	key := aws.ToString(item.Key)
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
