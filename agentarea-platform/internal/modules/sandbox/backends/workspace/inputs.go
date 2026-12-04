package workspace

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	sandboxapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/domain"
)

// inputsDir is the part of a task's files a live sandbox is kept in step with.
const inputsDir = "inputs/"

// privateDir is the sandbox's own area; no task file is hydrated into it.
const privateDir = sandboxapi.PrivateDir + "/"

// Input is one file a sandbox is given: a task file under inputs/, a file a released
// sandbox saved (Saved), or a file of a skill the task activated, read from the skill's
// package.
type Input struct {
	RelativePath string `json:"relative_path"`
	Key          string `json:"key"`
	Size         int64  `json:"size"`
	// Version changes whenever the content does: a task file's ETag, a
	// skill file's sha256.
	Version     string `json:"version"`
	SHA256      string `json:"sha256,omitempty"`
	ContentType string `json:"content_type,omitempty"`
}

// skillRefObject is one activated skill's reference as listed.
type skillRefObject struct {
	Dir  string `json:"dir"`
	Key  string `json:"key"`
	ETag string `json:"etag"`
}

// Inputs is what a task's inputs are at one moment, cheap to read: the
// listed task files and skill references, and the revision naming them.
type Inputs struct {
	WorkspaceID string
	TaskID      string
	Revision    string
	files       []Input
	skills      []skillRefObject
}

// CurrentInputs lists the task's inputs. Two listings, no reads: the
// revision changes exactly when a file or a skill reference does.
func (r *Repository) CurrentInputs(ctx context.Context, workspaceID, taskID string) (Inputs, error) {
	if err := ValidateIdentifier("workspace_id", workspaceID); err != nil {
		return Inputs{}, err
	}
	if err := ValidateIdentifier("task_id", taskID); err != nil {
		return Inputs{}, err
	}
	in := Inputs{WorkspaceID: workspaceID, TaskID: taskID}
	filesRoot := domain.TaskFilesPrefix(workspaceID, taskID)
	err := r.list(ctx, filesRoot+inputsDir, func(o s3Object) error {
		rel := strings.TrimPrefix(o.key, filesRoot)
		if clean, err := NormalizeRelativePath(rel); err != nil || clean != rel {
			return fmt.Errorf("task file %q has an invalid path", rel)
		}
		in.files = append(in.files, Input{RelativePath: rel, Key: o.key, Size: o.size, Version: o.etag})
		return nil
	})
	if err != nil {
		return Inputs{}, err
	}
	refsRoot := domain.TaskSkillRefsPrefix(workspaceID, taskID)
	err = r.list(ctx, refsRoot, func(o s3Object) error {
		dir, ok := strings.CutSuffix(strings.TrimPrefix(o.key, refsRoot), ".json")
		if !ok || !domain.ValidSkillDir(dir) {
			return fmt.Errorf("skill reference %q has an invalid name", o.key)
		}
		in.skills = append(in.skills, skillRefObject{Dir: dir, Key: o.key, ETag: o.etag})
		return nil
	})
	if err != nil {
		return Inputs{}, err
	}
	view, err := json.Marshal(struct {
		Files  []Input          `json:"files"`
		Skills []skillRefObject `json:"skills"`
	}{in.files, in.skills})
	if err != nil {
		return Inputs{}, err
	}
	sum := sha256.Sum256(view)
	in.Revision = hex.EncodeToString(sum[:])
	return in, nil
}

// Saved is every task file outside inputs/ and .agentarea/: what released sandboxes left. Only
// a sandbox started for the task is given them; they do not move the inputs revision, so a
// live sandbox's operations never list them.
func (r *Repository) Saved(ctx context.Context, workspaceID, taskID string) ([]Input, error) {
	if err := ValidateIdentifier("workspace_id", workspaceID); err != nil {
		return nil, err
	}
	if err := ValidateIdentifier("task_id", taskID); err != nil {
		return nil, err
	}
	filesRoot := domain.TaskFilesPrefix(workspaceID, taskID)
	var out []Input
	err := r.list(ctx, filesRoot, func(o s3Object) error {
		rel := strings.TrimPrefix(o.key, filesRoot)
		if strings.HasPrefix(rel, inputsDir) || strings.HasPrefix(rel, privateDir) {
			return nil
		}
		if clean, err := NormalizeRelativePath(rel); err != nil || clean != rel {
			return fmt.Errorf("task file %q has an invalid path", rel)
		}
		out = append(out, Input{RelativePath: rel, Key: o.key, Size: o.size, Version: o.etag})
		return nil
	})
	return out, err
}

// Expand is every input file, with each activated skill's package files
// read from its reference.
func (r *Repository) Expand(ctx context.Context, in Inputs) ([]Input, error) {
	out := slices.Clone(in.files)
	for _, ref := range in.skills {
		var skill domain.SkillRef
		if err := r.getJSON(ctx, ref.Key, &skill); err != nil {
			return nil, fmt.Errorf("read skill reference %s: %w", ref.Dir, err)
		}
		if err := skill.Validate(); err != nil {
			return nil, fmt.Errorf("skill reference %s: %w", ref.Dir, err)
		}
		for _, f := range skill.Files {
			out = append(out, Input{
				RelativePath: domain.TaskSkillsDir + "/" + ref.Dir + "/" + f.Path, Key: skill.Package + f.Path,
				Size: f.Size, Version: f.SHA256, SHA256: f.SHA256, ContentType: f.ContentType,
			})
		}
	}
	slices.SortFunc(out, func(a, b Input) int { return strings.Compare(a.RelativePath, b.RelativePath) })
	return out, nil
}

// InputsAt is the inputs a sandbox was given at revision, as Remember kept
// them; ErrWorkspaceNotFound when nothing was kept.
func (r *Repository) InputsAt(ctx context.Context, workspaceID, taskID, revision string) ([]Input, error) {
	var out []Input
	err := r.getJSON(ctx, domain.TaskInputViewKey(workspaceID, taskID, revision), &out)
	if isNotFound(err) {
		return nil, fmt.Errorf("%w: no inputs recorded at revision %s", ErrWorkspaceNotFound, revision)
	}
	return out, err
}

// Remember keeps the inputs a sandbox now holds, so a later revision can be
// reached by copying only what changed. The key names the revision, so
// writing it again writes the same bytes.
func (r *Repository) Remember(ctx context.Context, in Inputs, inputs []Input) error {
	body, err := json.Marshal(inputs)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(body)
	_, err = r.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(r.cfg.Bucket), Key: aws.String(domain.TaskInputViewKey(in.WorkspaceID, in.TaskID, in.Revision)),
		Body: bytes.NewReader(body), ContentLength: aws.Int64(int64(len(body))), ContentType: aws.String("application/json"),
		ChecksumSHA256: aws.String(base64.StdEncoding.EncodeToString(sum[:])),
	})
	if err != nil {
		return fmt.Errorf("record hydrated inputs: %w", err)
	}
	return nil
}

// Changed is every input of current that previous lacks or holds at
// another version.
func Changed(previous, current []Input) []Input {
	had := make(map[string]Input, len(previous))
	for _, in := range previous {
		had[in.RelativePath] = in
	}
	var out []Input
	for _, in := range current {
		if old, ok := had[in.RelativePath]; !ok || old.Version != in.Version || old.Size != in.Size || old.Key != in.Key {
			out = append(out, in)
		}
	}
	return out
}

// Sign makes each input a download. A task file's sha256 is the one its
// writer recorded; the sandbox verifies the bytes against it.
func (r *Repository) Sign(ctx context.Context, inputs []Input) ([]Download, error) {
	out := make([]Download, 0, len(inputs))
	for _, in := range inputs {
		if strings.HasPrefix(in.RelativePath, privateDir) {
			return nil, fmt.Errorf("input %q is in the sandbox's own %s", in.RelativePath, privateDir)
		}
		digest, contentType := in.SHA256, in.ContentType
		if digest == "" {
			head, err := r.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(r.cfg.Bucket), Key: aws.String(in.Key)})
			if err != nil {
				return nil, fmt.Errorf("read input %q: %w", in.RelativePath, err)
			}
			digest = head.Metadata["sha256"]
			if aws.ToInt64(head.ContentLength) != in.Size || len(digest) != 64 || !isLowerHex(digest) {
				return nil, fmt.Errorf("input %q has no recorded sha256 or changed size", in.RelativePath)
			}
			contentType = aws.ToString(head.ContentType)
		}
		signed, err := r.presign.PresignGetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(r.cfg.Bucket), Key: aws.String(in.Key)},
			func(o *s3.PresignOptions) { o.Expires = r.cfg.SignedURLTTL })
		if err != nil {
			return nil, fmt.Errorf("sign input %q: %w", in.RelativePath, err)
		}
		out = append(out, Download{
			RelativePath: in.RelativePath, URL: signed.URL, Headers: flattenHeaders(signed.SignedHeader),
			SHA256: digest, Size: in.Size, ContentType: contentType, Mode: 0o644,
		})
	}
	return out, nil
}

type s3Object struct {
	key, etag string
	size      int64
}

func (r *Repository) list(ctx context.Context, prefix string, each func(s3Object) error) error {
	var token *string
	for {
		page, err := r.client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
			Bucket: aws.String(r.cfg.Bucket), Prefix: aws.String(prefix), ContinuationToken: token,
		})
		if err != nil {
			return fmt.Errorf("list %s: %w", prefix, err)
		}
		for _, o := range page.Contents {
			if err := each(s3Object{key: aws.ToString(o.Key), etag: strings.Trim(aws.ToString(o.ETag), `"`), size: aws.ToInt64(o.Size)}); err != nil {
				return err
			}
		}
		if !aws.ToBool(page.IsTruncated) {
			return nil
		}
		token = page.NextContinuationToken
	}
}

func (r *Repository) getJSON(ctx context.Context, key string, v any) error {
	object, err := r.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(r.cfg.Bucket), Key: aws.String(key)})
	if err != nil {
		return err
	}
	defer func() { _ = object.Body.Close() }()
	dec := json.NewDecoder(io.LimitReader(object.Body, 16<<20))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}
