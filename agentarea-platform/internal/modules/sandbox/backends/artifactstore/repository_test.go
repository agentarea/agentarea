package artifactstore

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

type fakeS3Client struct {
	list        *s3.ListObjectsV2Output
	head        *s3.HeadObjectOutput
	listCalls   int
	headCalls   int
	putBytes    int64
	putCalls    int
	conditional int
	mu          sync.Mutex
	stored      map[string]storedObject
	clock       time.Time
}

type storedObject struct {
	size        int64
	contentType string
	metadata    map[string]string
	modified    time.Time
}

func (f *fakeS3Client) GetObject(context.Context, *s3.GetObjectInput, ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	return &s3.GetObjectOutput{Body: io.NopCloser(strings.NewReader(""))}, nil
}

func (f *fakeS3Client) HeadObject(_ context.Context, input *s3.HeadObjectInput, _ ...func(*s3.Options)) (*s3.HeadObjectOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.headCalls++
	if o, ok := f.stored[aws.ToString(input.Key)]; ok {
		return &s3.HeadObjectOutput{ContentLength: aws.Int64(o.size), ContentType: aws.String(o.contentType), Metadata: o.metadata, LastModified: aws.Time(o.modified)}, nil
	}
	return f.head, nil
}

func (f *fakeS3Client) PutObject(_ context.Context, input *s3.PutObjectInput, _ ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	written, err := io.Copy(io.Discard, input.Body)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if input.IfMatch != nil || input.IfNoneMatch != nil {
		f.conditional++
	}
	f.putBytes = written
	f.putCalls++
	if f.stored == nil {
		f.stored = map[string]storedObject{}
	}
	if f.clock.IsZero() {
		f.clock = time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	}
	f.clock = f.clock.Add(time.Second)
	f.stored[aws.ToString(input.Key)] = storedObject{size: written, contentType: aws.ToString(input.ContentType), metadata: input.Metadata, modified: f.clock}
	return &s3.PutObjectOutput{}, nil
}

func (f *fakeS3Client) ListObjectsV2(_ context.Context, input *s3.ListObjectsV2Input, _ ...func(*s3.Options)) (*s3.ListObjectsV2Output, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listCalls++
	if f.list != nil {
		return f.list, nil
	}
	out := &s3.ListObjectsV2Output{}
	for key, o := range f.stored {
		if strings.HasPrefix(key, aws.ToString(input.Prefix)) {
			out.Contents = append(out.Contents, types.Object{Key: aws.String(key), Size: aws.Int64(o.size), LastModified: aws.Time(o.modified)})
		}
	}
	return out, nil
}

func TestListReturnsVerifiedSourceMetadata(t *testing.T) {
	createdAt := time.Date(2026, 7, 31, 12, 0, 0, 0, time.UTC)
	hash := strings.Repeat("a", 64)
	id := deriveArtifactID("reports/report.pdf", hash)
	key := "root/workspaces/workspace-1/tasks/task-1/artifacts/" + id + "/report.pdf"
	client := &fakeS3Client{
		list: &s3.ListObjectsV2Output{
			Contents: []types.Object{{Key: aws.String(key), Size: aws.Int64(99)}},
		},
		head: &s3.HeadObjectOutput{
			ContentLength: aws.Int64(42),
			ContentType:   aws.String("application/pdf"),
			LastModified:  aws.Time(createdAt),
			Metadata: map[string]string{
				"sha256":      hash,
				"source-path": base64.RawURLEncoding.EncodeToString([]byte("reports/report.pdf")),
			},
		},
	}
	repository, err := New(Config{Bucket: "artifacts", Prefix: "root", MaxBytes: 256 * 1024 * 1024, MaxCount: 100, MaxTotalBytes: 1024 * 1024 * 1024}, client)
	if err != nil {
		t.Fatal(err)
	}

	items, err := repository.List(context.Background(), "workspace-1", "task-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("items = %d, want 1", len(items))
	}
	item := items[0]
	if item.ID != id || item.Path != "reports/report.pdf" || item.Size != 42 || item.ContentType != "application/pdf" || item.SHA256 != hash {
		t.Fatalf("artifact = %+v", item)
	}
	if !item.CreatedAt.Equal(createdAt) || client.headCalls != 1 {
		t.Fatalf("created_at=%s head_calls=%d", item.CreatedAt, client.headCalls)
	}
}

func TestGetRejectsInvalidScopeBeforeS3(t *testing.T) {
	client := &fakeS3Client{list: &s3.ListObjectsV2Output{}}
	repository, err := New(Config{Bucket: "artifacts", MaxBytes: 256 * 1024 * 1024, MaxCount: 100, MaxTotalBytes: 1024 * 1024 * 1024}, client)
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = repository.Get(
		context.Background(),
		"../other-workspace",
		"task-1",
		"art_0123456789abcdef0123456789abcdef",
	)
	if err == nil || errors.Is(err, ErrArtifactNotFound) {
		t.Fatalf("error = %v, want scope validation failure", err)
	}
	if client.listCalls != 0 {
		t.Fatalf("S3 list calls = %d, want 0", client.listCalls)
	}
}

func TestPublishStreamAcceptsArtifactBeyondLegacyInlineLimit(t *testing.T) {
	client := &fakeS3Client{}
	repository, err := New(Config{Bucket: "artifacts", MaxBytes: 32 * 1024 * 1024, MaxCount: 100, MaxTotalBytes: 1024 * 1024 * 1024}, client)
	if err != nil {
		t.Fatal(err)
	}
	content := bytes.Repeat([]byte("a"), 16*1024*1024+1)
	artifact, err := repository.PublishStream(
		context.Background(), "workspace-1", "task-1", "reports/large.bin",
		"application/octet-stream", bytes.NewReader(content), int64(len(content)),
	)
	if err != nil {
		t.Fatal(err)
	}
	if artifact.Size != int64(len(content)) || client.putBytes != int64(len(content)) {
		t.Fatalf("artifact size=%d uploaded=%d want=%d", artifact.Size, client.putBytes, len(content))
	}
}

func TestPublishCountsTheQuotaFromStoredArtifactsWithoutConditionalWrites(t *testing.T) {
	client := &fakeS3Client{}
	repository, err := New(Config{Bucket: "artifacts", MaxBytes: 1024, MaxCount: 1, MaxTotalBytes: 1024}, client)
	if err != nil {
		t.Fatal(err)
	}
	publish := func(path string) (Artifact, error) {
		return repository.PublishStream(context.Background(), "workspace-1", "task-1", path, "text/plain", strings.NewReader(path), int64(len(path)))
	}
	first, err := publish("reports/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	again, err := publish("reports/a.txt")
	if err != nil || again.ID != first.ID {
		t.Fatalf("publishing the same file again = %+v %v", again, err)
	}
	if _, err := publish("reports/b.txt"); !errors.Is(err, ErrArtifactQuotaExceeded) {
		t.Fatalf("a second artifact over a count of one = %v", err)
	}
	items, err := repository.List(context.Background(), "workspace-1", "task-1")
	if err != nil || len(items) != 1 || items[0].ID != first.ID {
		t.Fatalf("listed = %+v %v", items, err)
	}
	if client.conditional != 0 {
		t.Fatalf("%d conditional requests were sent", client.conditional)
	}
}

func TestPublishWithADeclaredMediaTypeRelabelsTheSameArtifact(t *testing.T) {
	client := &fakeS3Client{}
	repository, err := New(Config{Bucket: "artifacts", MaxBytes: 1024, MaxCount: 10, MaxTotalBytes: 1024}, client)
	if err != nil {
		t.Fatal(err)
	}
	const declared = "application/vnd.example.estimate+json"
	publish := func(contentType string) Artifact {
		t.Helper()
		body := `{"format":"example.estimate/1"}`
		a, err := repository.PublishStream(context.Background(), "workspace-1", "task-1", "outputs/estimate.json", contentType, strings.NewReader(body), int64(len(body)))
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	byExtension := publish("")
	if byExtension.ContentType != "application/json" {
		t.Fatalf("by extension = %q", byExtension.ContentType)
	}
	relabelled := publish(declared)
	if relabelled.ID != byExtension.ID || relabelled.ContentType != declared || client.putCalls != 2 {
		t.Fatalf("relabelled = %+v after %d puts", relabelled, client.putCalls)
	}
	kept := publish("")
	if kept.ContentType != declared || client.putCalls != 2 {
		t.Fatalf("an undeclared publication = %+v after %d puts", kept, client.putCalls)
	}
	items, err := repository.List(context.Background(), "workspace-1", "task-1")
	if err != nil || len(items) != 1 || items[0].ContentType != declared {
		t.Fatalf("listed = %+v %v", items, err)
	}
}

func TestAFileChangedWithoutANewDeclarationKeepsItsDeclaredMediaType(t *testing.T) {
	client := &fakeS3Client{}
	repository, err := New(Config{Bucket: "artifacts", MaxBytes: 1024, MaxCount: 10, MaxTotalBytes: 1024}, client)
	if err != nil {
		t.Fatal(err)
	}
	const estimate, invoice = "application/vnd.example.estimate+json", "application/vnd.example.invoice+json"
	publish := func(task, path, contentType, body string) Artifact {
		t.Helper()
		a, err := repository.PublishStream(context.Background(), "workspace-1", task, path, contentType, strings.NewReader(body), int64(len(body)))
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	first := publish("task-1", "outputs/estimate.json", estimate, `{"total":1}`)
	changed := publish("task-1", "outputs/estimate.json", "", `{"total":2}`)
	if changed.ID == first.ID || changed.ContentType != estimate {
		t.Fatalf("changed without a declaration = %+v", changed)
	}
	if again := publish("task-1", "outputs/estimate.json", "", `{"total":3}`); again.ContentType != estimate {
		t.Fatalf("changed a second time = %+v", again)
	}
	items, err := repository.List(context.Background(), "workspace-1", "task-1")
	if err != nil || len(items) != 3 || items[0].SHA256 == first.SHA256 {
		t.Fatalf("listed = %+v %v", items, err)
	}
	for _, item := range items {
		if item.ContentType != estimate {
			t.Fatalf("listed = %+v", items)
		}
	}

	if other := publish("task-1", "estimate.json", "", `{"total":2}`); other.ContentType != "application/json" {
		t.Fatalf("another path of the same name = %+v", other)
	}
	if other := publish("task-2", "outputs/estimate.json", "", `{"total":2}`); other.ContentType != "application/json" {
		t.Fatalf("the same path in another task = %+v", other)
	}

	redeclared := publish("task-1", "outputs/estimate.json", invoice, `{"total":4}`)
	if redeclared.ContentType != invoice {
		t.Fatalf("declared anew = %+v", redeclared)
	}
	if after := publish("task-1", "outputs/estimate.json", "", `{"total":5}`); after.ContentType != invoice {
		t.Fatalf("changed after the new declaration = %+v", after)
	}
	puts := client.putCalls
	reverted := publish("task-1", "outputs/estimate.json", "", `{"total":1}`)
	if reverted.ID != first.ID || reverted.ContentType != invoice || client.putCalls != puts+1 {
		t.Fatalf("changed back to its first content = %+v after %d puts", reverted, client.putCalls-puts)
	}
	if items, err = repository.List(context.Background(), "workspace-1", "task-1"); err != nil || items[0].ID != first.ID {
		t.Fatalf("listed = %+v %v", items, err)
	}
}

func TestAMediaTypeFromTheExtensionIsNeverInherited(t *testing.T) {
	client := &fakeS3Client{}
	repository, err := New(Config{Bucket: "artifacts", MaxBytes: 1024, MaxCount: 10, MaxTotalBytes: 1024}, client)
	if err != nil {
		t.Fatal(err)
	}
	publish := func(path, body string) Artifact {
		t.Helper()
		a, err := repository.PublishStream(context.Background(), "workspace-1", "task-1", path, "", strings.NewReader(body), int64(len(body)))
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	if a := publish("outputs/report", "v1"); a.ContentType != "application/octet-stream" {
		t.Fatalf("no extension = %+v", a)
	}
	for key, o := range client.stored {
		o.contentType = "text/x-stale"
		client.stored[key] = o
	}
	if a := publish("outputs/report", "v2"); a.ContentType != "application/octet-stream" {
		t.Fatalf("changed = %+v", a)
	}
}
