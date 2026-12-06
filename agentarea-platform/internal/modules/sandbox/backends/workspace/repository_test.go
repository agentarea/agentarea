package workspace

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/config"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/domain"
)

func digestOf(data string) string {
	sum := sha256.Sum256([]byte(data))
	return hex.EncodeToString(sum[:])
}

func inputsFixture(t *testing.T) (*Repository, *fakeS3) {
	t.Helper()
	storage := newFakeS3()
	repository, err := NewRepository(RepositoryConfig{Bucket: "trusted", SignedURLTTL: time.Minute, MaxFiles: 100, MaxFileBytes: 512 * 1024, MaxBytes: 1024 * 1024}, storage, storage)
	if err != nil {
		t.Fatal(err)
	}
	return repository, storage
}

func (f *fakeS3) taskFile(path, data string) {
	f.put(domain.TaskFilesPrefix("ws-1", "task-1")+path, []byte(data), "", map[string]string{"sha256": digestOf(data)})
}

func (f *fakeS3) skill(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	ref := domain.SkillRef{Package: "skills/ws-1/packages/" + strings.Repeat("d", 64) + "/"}
	for p, data := range files {
		f.put(ref.Package+p, []byte(data), "", nil)
		ref.Files = append(ref.Files, domain.SkillRefFile{Path: p, Size: int64(len(data)), SHA256: digestOf(data)})
	}
	sort.Slice(ref.Files, func(i, j int) bool { return ref.Files[i].Path < ref.Files[j].Path })
	body, _ := json.Marshal(ref)
	f.put(domain.TaskSkillRefKey("ws-1", "task-1", dir), body, "", nil)
}

func paths(inputs []Input) []string {
	out := make([]string, len(inputs))
	for i, in := range inputs {
		out[i] = in.RelativePath
	}
	return out
}

func TestInputsAreTheTaskInputFilesAndTheActivatedSkillsPackages(t *testing.T) {
	repository, storage := inputsFixture(t)
	ctx := context.Background()
	storage.taskFile("inputs/attachments/estimate.pdf", "%PDF")
	storage.taskFile("outputs/report.md", "not an input")
	storage.skill(t, "estimate-1a2b3c4d", map[string]string{"SKILL.md": "# estimate", "scripts/calc.py": "print(1)"})

	current, err := repository.CurrentInputs(ctx, "ws-1", "task-1")
	if err != nil {
		t.Fatal(err)
	}
	inputs, err := repository.Expand(ctx, current)
	if err != nil {
		t.Fatal(err)
	}
	want := "inputs/attachments/estimate.pdf inputs/skills/estimate-1a2b3c4d/SKILL.md inputs/skills/estimate-1a2b3c4d/scripts/calc.py"
	if got := strings.Join(paths(inputs), " "); got != want {
		t.Fatalf("inputs = %s", got)
	}
	if inputs[2].Key != "skills/ws-1/packages/"+strings.Repeat("d", 64)+"/scripts/calc.py" {
		t.Fatalf("a skill file is read from %s, not from its package", inputs[2].Key)
	}
	downloads, err := repository.Sign(ctx, inputs)
	if err != nil {
		t.Fatal(err)
	}
	if downloads[0].SHA256 != digestOf("%PDF") || downloads[2].SHA256 != digestOf("print(1)") || downloads[2].Size != 8 {
		t.Fatalf("downloads = %+v", downloads)
	}
	if storage.conditional != 0 {
		t.Fatalf("%d conditional requests were sent", storage.conditional)
	}
}

func TestASavedFileIsNotAnInputButANewSandboxIsGivenIt(t *testing.T) {
	repository, storage := inputsFixture(t)
	ctx := context.Background()
	storage.taskFile("inputs/attachments/estimate.pdf", "%PDF")
	before, err := repository.CurrentInputs(ctx, "ws-1", "task-1")
	if err != nil {
		t.Fatal(err)
	}
	storage.taskFile("report.md", "saved from a released sandbox")
	storage.taskFile(".agentarea/executions/x", "the sandbox's own")
	after, err := repository.CurrentInputs(ctx, "ws-1", "task-1")
	if err != nil {
		t.Fatal(err)
	}
	if after.Revision != before.Revision {
		t.Fatal("a saved file moved the inputs revision: every operation on a live sandbox would rehydrate")
	}
	saved, err := repository.Saved(ctx, "ws-1", "task-1")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(paths(saved), " "); got != "report.md" {
		t.Fatalf("saved = %s, want what a released sandbox left, not inputs/ nor .agentarea/", got)
	}
	downloads, err := repository.Sign(ctx, saved)
	if err != nil || len(downloads) != 1 || downloads[0].SHA256 != digestOf("saved from a released sandbox") {
		t.Fatalf("downloads = %+v, %v", downloads, err)
	}
	if _, err := repository.Sign(ctx, []Input{{RelativePath: ".agentarea/x", SHA256: digestOf("")}}); err == nil {
		t.Fatal("a file in the sandbox's own area was signed")
	}
}

func TestAMovedRevisionCopiesOnlyWhatChanged(t *testing.T) {
	repository, storage := inputsFixture(t)
	ctx := context.Background()
	storage.taskFile("inputs/attachments/a.txt", "a")
	first, _ := repository.CurrentInputs(ctx, "ws-1", "task-1")
	again, _ := repository.CurrentInputs(ctx, "ws-1", "task-1")
	if first.Revision != again.Revision {
		t.Fatal("the revision moved with nothing written")
	}
	had, _ := repository.Expand(ctx, first)
	if err := repository.Remember(ctx, first, had); err != nil {
		t.Fatal(err)
	}

	storage.taskFile("inputs/tool-outputs/t1.txt", "long output")
	storage.skill(t, "estimate-1a2b3c4d", map[string]string{"SKILL.md": "# estimate"})
	next, _ := repository.CurrentInputs(ctx, "ws-1", "task-1")
	if next.Revision == first.Revision {
		t.Fatal("the revision did not move")
	}
	previous, err := repository.InputsAt(ctx, "ws-1", "task-1", first.Revision)
	if err != nil {
		t.Fatal(err)
	}
	now, _ := repository.Expand(ctx, next)
	if got := strings.Join(paths(Changed(previous, now)), " "); got != "inputs/skills/estimate-1a2b3c4d/SKILL.md inputs/tool-outputs/t1.txt" {
		t.Fatalf("changed = %s", got)
	}
	storage.taskFile("inputs/attachments/a.txt", "a, edited")
	edited, _ := repository.CurrentInputs(ctx, "ws-1", "task-1")
	after, _ := repository.Expand(ctx, edited)
	if got := strings.Join(paths(Changed(now, after)), " "); got != "inputs/attachments/a.txt" {
		t.Fatalf("an edited input = %s", got)
	}
	if _, err := repository.InputsAt(ctx, "ws-1", "task-1", strings.Repeat("0", 64)); !errors.Is(err, ErrWorkspaceNotFound) {
		t.Fatalf("an unrecorded revision = %v", err)
	}
}

func TestATaskFileWithoutARecordedDigestIsNotSigned(t *testing.T) {
	repository, storage := inputsFixture(t)
	ctx := context.Background()
	storage.put(domain.TaskFilesPrefix("ws-1", "task-1")+"inputs/attachments/x", []byte("x"), "", nil)
	current, _ := repository.CurrentInputs(ctx, "ws-1", "task-1")
	inputs, _ := repository.Expand(ctx, current)
	if _, err := repository.Sign(ctx, inputs); err == nil {
		t.Fatal("an input without a sha256 was signed")
	}
}

func TestASkillReferenceOutsideTheSkillsAreaIsRefused(t *testing.T) {
	repository, storage := inputsFixture(t)
	body, _ := json.Marshal(domain.SkillRef{Package: "workspaces/ws-2/", Files: []domain.SkillRefFile{{Path: "SKILL.md", SHA256: digestOf("")}}})
	storage.put(domain.TaskSkillRefKey("ws-1", "task-1", "x-00000000"), body, "", nil)
	current, err := repository.CurrentInputs(context.Background(), "ws-1", "task-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repository.Expand(context.Background(), current); err == nil {
		t.Fatal("a reference to another workspace's files was followed")
	}
}

func TestRepositoryStoresContentAddressedExecutionOutputWithoutConditions(t *testing.T) {
	repository, storage := inputsFixture(t)
	content := []byte("bounded stdout\n")
	for _, execution := range []string{"sexec_123", "sexec_456"} {
		entry, err := repository.PutExecutionOutput(context.Background(), "ws-1", "task-1", execution, "stdout", content)
		if err != nil {
			t.Fatal(err)
		}
		if entry.SHA256 != digestOf(string(content)) || entry.Size != int64(len(content)) || entry.RelativePath != ".agentarea/executions/"+execution+"/stdout.txt" {
			t.Fatalf("execution output entry = %#v", entry)
		}
	}
	if storage.conditional != 0 {
		t.Fatalf("%d conditional requests were sent", storage.conditional)
	}
}

func workspacePolicyEnv() map[string]string {
	return map[string]string{
		"AGENTAREA_SANDBOX_MAX_FILES":      "10000",
		"AGENTAREA_SANDBOX_MAX_FILE_SIZE":  "268435456",
		"AGENTAREA_SANDBOX_MAX_TOTAL_SIZE": "2147483648",
		"AGENTAREA_SANDBOX_S3_URL_TTL":     "1h",
		"AGENTAREA_SANDBOX_S3_PATH_STYLE":  "true",
	}
}

func loadWorkspaceConfig(vars map[string]string) (RepositoryConfig, error) {
	l := config.FromMap(vars)
	cfg := LoadConfig(l)
	return cfg, l.Err()
}

func TestLoadConfigUsesPlatformStorageFallbacksAndExplicitQuotas(t *testing.T) {
	vars := workspacePolicyEnv()
	vars["AGENTAREA_S3_ARTIFACTS_BUCKET"] = "artifacts-fallback"
	vars["AGENTAREA_S3_REGION"] = "eu-west-2"
	vars["AGENTAREA_S3_ENDPOINT"] = "http://rustfs:9000/"

	cfg, err := loadWorkspaceConfig(vars)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Bucket != "artifacts-fallback" || cfg.Region != "eu-west-2" || cfg.Endpoint != "http://rustfs:9000" {
		t.Fatalf("storage fallback config = %#v", cfg)
	}
	if cfg.MaxFiles != 10_000 || cfg.MaxFileBytes != 256*1024*1024 || cfg.MaxBytes != 2*1024*1024*1024 {
		t.Fatalf("workspace quota defaults = %#v", cfg)
	}
	if cfg.SignedURLTTL != time.Hour || !cfg.ForcePathStyle {
		t.Fatalf("signed URL TTL = %s, path style %v", cfg.SignedURLTTL, cfg.ForcePathStyle)
	}
}

func TestLoadConfigPrefersWorkspaceOverrides(t *testing.T) {
	vars := workspacePolicyEnv()
	vars["AGENTAREA_S3_ARTIFACTS_BUCKET"] = "platform-bucket"
	vars["AGENTAREA_S3_REGION"] = "platform-region"
	vars["AGENTAREA_S3_ENDPOINT"] = "http://platform.invalid"
	vars["AGENTAREA_SANDBOX_S3_BUCKET"] = "workspace-bucket"
	vars["AGENTAREA_SANDBOX_S3_REGION"] = "workspace-region"
	vars["AGENTAREA_SANDBOX_S3_ENDPOINT"] = "http://workspace.invalid/"

	cfg, err := loadWorkspaceConfig(vars)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Bucket != "workspace-bucket" || cfg.Region != "workspace-region" || cfg.Endpoint != "http://workspace.invalid" {
		t.Fatalf("workspace override config = %#v", cfg)
	}
}

func TestLoadConfigRejectsMissingQuotaPolicy(t *testing.T) {
	vars := workspacePolicyEnv()
	vars["AGENTAREA_S3_ARTIFACTS_BUCKET"] = "artifacts"
	delete(vars, "AGENTAREA_SANDBOX_MAX_FILES")
	if _, err := loadWorkspaceConfig(vars); err == nil || !strings.Contains(err.Error(), "AGENTAREA_SANDBOX_MAX_FILES") {
		t.Fatalf("missing workspace quota policy unexpectedly accepted: %v", err)
	}
}

func TestLoadConfigRequiresABucketAndAPathStyle(t *testing.T) {
	vars := workspacePolicyEnv()
	delete(vars, "AGENTAREA_SANDBOX_S3_PATH_STYLE")
	_, err := loadWorkspaceConfig(vars)
	if err == nil || !strings.Contains(err.Error(), "AGENTAREA_SANDBOX_S3_BUCKET") || !strings.Contains(err.Error(), "AGENTAREA_SANDBOX_S3_PATH_STYLE") {
		t.Fatalf("want bucket and path-style errors, got %v", err)
	}
}

type fakeObject struct {
	body     []byte
	etag     string
	metadata map[string]string
}

// fakeS3 behaves like a store without conditional writes: it refuses every
// If-Match and ignores If-None-Match, and counts both.
type fakeS3 struct {
	mu          sync.Mutex
	objects     map[string]fakeObject
	tag         int
	conditional int
}

func newFakeS3() *fakeS3 { return &fakeS3{objects: map[string]fakeObject{}} }

func (f *fakeS3) put(key string, body []byte, etag string, metadata map[string]string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if etag == "" {
		f.tag++
		etag = fmt.Sprintf("etag-%d", f.tag)
	}
	f.objects[key] = fakeObject{body: append([]byte(nil), body...), etag: etag, metadata: metadata}
}

func (f *fakeS3) GetObject(_ context.Context, input *s3.GetObjectInput, _ ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	object, ok := f.objects[aws.ToString(input.Key)]
	if !ok {
		return nil, &smithy.GenericAPIError{Code: "NoSuchKey", Message: "not found"}
	}
	return &s3.GetObjectOutput{Body: io.NopCloser(bytes.NewReader(object.body)), ETag: aws.String(object.etag), Metadata: object.metadata}, nil
}

func (f *fakeS3) HeadObject(_ context.Context, input *s3.HeadObjectInput, _ ...func(*s3.Options)) (*s3.HeadObjectOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	object, ok := f.objects[aws.ToString(input.Key)]
	if !ok {
		return nil, &smithy.GenericAPIError{Code: "NotFound", Message: "not found"}
	}
	return &s3.HeadObjectOutput{ContentLength: aws.Int64(int64(len(object.body))), ETag: aws.String(object.etag), Metadata: object.metadata}, nil
}

func (f *fakeS3) PutObject(_ context.Context, input *s3.PutObjectInput, _ ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	if input.IfNoneMatch != nil || input.IfMatch != nil {
		f.mu.Lock()
		f.conditional++
		f.mu.Unlock()
	}
	if input.IfMatch != nil {
		return nil, &smithy.GenericAPIError{Code: "PreconditionFailed", Message: "conditional writes are not supported"}
	}
	body, err := io.ReadAll(input.Body)
	if err != nil {
		return nil, err
	}
	f.put(aws.ToString(input.Key), body, "", input.Metadata)
	return &s3.PutObjectOutput{}, nil
}

func (f *fakeS3) ListObjectsV2(_ context.Context, input *s3.ListObjectsV2Input, _ ...func(*s3.Options)) (*s3.ListObjectsV2Output, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var keys []string
	for k := range f.objects {
		if strings.HasPrefix(k, aws.ToString(input.Prefix)) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	out := &s3.ListObjectsV2Output{IsTruncated: aws.Bool(false)}
	for _, k := range keys {
		o := f.objects[k]
		out.Contents = append(out.Contents, types.Object{Key: aws.String(k), ETag: aws.String(`"` + o.etag + `"`), Size: aws.Int64(int64(len(o.body)))})
	}
	return out, nil
}

func (f *fakeS3) PresignGetObject(_ context.Context, input *s3.GetObjectInput, _ ...func(*s3.PresignOptions)) (*v4.PresignedHTTPRequest, error) {
	return &v4.PresignedHTTPRequest{URL: "https://object-storage.invalid/" + aws.ToString(input.Key), Method: http.MethodGet, SignedHeader: http.Header{}}, nil
}

func TestManifestRefTakesFencingTokenZeroOnlyForTheUnleasedGenerationZero(t *testing.T) {
	ref := func(generation, base, token int64) ManifestRef {
		sum := strings.Repeat("a", 64)
		return ManifestRef{
			SchemaVersion: SchemaVersion, WorkspaceID: "ws-1", TaskID: "task-1", Generation: generation,
			BaseGeneration: base, FencingToken: token, ManifestSHA256: sum,
			ManifestURI: fmt.Sprintf("s3://trusted/root/workspaces/ws-1/tasks/task-1/manifests/%d-%s.json", generation, sum),
		}
	}
	if err := ref(0, 0, 0).Validate(); err != nil {
		t.Fatalf("generation 0 written before any lease was refused: %v", err)
	}
	for _, r := range []ManifestRef{ref(1, 0, 0), ref(0, 0, -1)} {
		if err := r.Validate(); err == nil {
			t.Fatalf("generation %d with fencing_token %d was accepted", r.Generation, r.FencingToken)
		}
	}
	if err := ref(1, 0, 1).Validate(); err != nil {
		t.Fatal(err)
	}
}
