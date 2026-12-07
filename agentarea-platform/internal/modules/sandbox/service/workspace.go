package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/blob"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/domain"
)

// Limits are a task's file quotas.
type Limits struct {
	MaxFiles      int
	MaxFileBytes  int64
	MaxTotalBytes int64
}

// DefaultLimits are workspace.py's defaults.
func DefaultLimits() Limits {
	return Limits{MaxFiles: 10_000, MaxFileBytes: 256 << 20, MaxTotalBytes: 2 << 30}
}

// Workspaces is the task file store over the artifacts bucket (layout in
// domain/taskfiles.go). Every write is a whole object at its own key, so
// none needs a lease or a conditional request.
type Workspaces struct {
	Blob   blob.Store
	Bucket string
	Record func(ctx context.Context, workspaceID, path, action string, actor *api.Actor)
	Limits Limits
}

var identifierPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

func wsInvalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", api.ErrWorkspaceInvalid, fmt.Sprintf(format, a...))
}

func wsQuota(format string, a ...any) error {
	return fmt.Errorf("%w: %s", api.ErrWorkspaceQuota, fmt.Sprintf(format, a...))
}

// normalize is normalize_workspace_path with the repository's error.
func normalize(p string) (string, error) {
	n, err := domain.NormalizeWorkspacePath(p)
	if err != nil {
		return "", fmt.Errorf("%w: %s", api.ErrWorkspaceInvalid, err.Error())
	}
	return n, nil
}

func (w *Workspaces) taskPrefix(workspaceID, taskID string) (string, error) {
	if !identifierPattern.MatchString(workspaceID) || !identifierPattern.MatchString(taskID) {
		return "", wsInvalid("workspace_id and task_id must be opaque identifier segments")
	}
	return domain.TaskKeyPrefix(workspaceID, taskID), nil
}

// writable is a path a write may take: a skill directory only ever resolves
// through its reference.
func writable(p string) (string, error) {
	clean, err := normalize(p)
	if err != nil {
		return "", err
	}
	if clean == domain.TaskSkillsDir || strings.HasPrefix(clean, domain.TaskSkillsDir+"/") {
		return "", wsInvalid("%s is where activated skills appear; nothing is written there", domain.TaskSkillsDir)
	}
	return clean, nil
}

func (w *Workspaces) fileKey(workspaceID, taskID, clean string) (string, error) {
	if _, err := w.taskPrefix(workspaceID, taskID); err != nil {
		return "", err
	}
	return domain.TaskFilesPrefix(workspaceID, taskID) + clean, nil
}

func (w *Workspaces) record(ctx context.Context, workspaceID, taskID, path, action string, actor *api.Actor) {
	if actor == nil || w.Record == nil {
		return
	}
	w.Record(ctx, workspaceID, "tasks/"+taskID+"/workspace/"+path, action, actor)
}

// stored is every file of the task by path, with its size.
func (w *Workspaces) stored(ctx context.Context, workspaceID, taskID, under string) (map[string]blob.Info, error) {
	root := domain.TaskFilesPrefix(workspaceID, taskID)
	out := map[string]blob.Info{}
	for info, err := range w.Blob.List(ctx, root+under) {
		if err != nil {
			return nil, err
		}
		out[strings.TrimPrefix(info.Key, root)] = info
	}
	return out, nil
}

// List is api.TaskWorkspace.List.
func (w *Workspaces) List(ctx context.Context, workspaceID, taskID, prefix string) ([]string, error) {
	if _, err := w.taskPrefix(workspaceID, taskID); err != nil {
		return nil, err
	}
	files, err := w.stored(ctx, workspaceID, taskID, prefix)
	if err != nil {
		return nil, err
	}
	return slices.Sorted(maps.Keys(files)), nil
}

// checkQuotas refuses a write that would leave the task over its limits;
// sizes maps each path written to its new size.
func (w *Workspaces) checkQuotas(ctx context.Context, workspaceID, taskID string, sizes map[string]int64) error {
	for p, n := range sizes {
		if n > w.Limits.MaxFileBytes {
			return wsQuota("workspace file %s has %d bytes; limit is %d", domain.PyRepr(p), n, w.Limits.MaxFileBytes)
		}
	}
	current, err := w.stored(ctx, workspaceID, taskID, "")
	if err != nil {
		return err
	}
	total := int64(0)
	count := len(current)
	for p, info := range current {
		if _, replaced := sizes[p]; !replaced {
			total += info.Size
		}
	}
	for p, n := range sizes {
		total += n
		if _, had := current[p]; !had {
			count++
		}
	}
	if count > w.Limits.MaxFiles {
		return wsQuota("workspace has %d files; limit is %d", count, w.Limits.MaxFiles)
	}
	if total > w.Limits.MaxTotalBytes {
		return wsQuota("workspace has %d bytes; limit is %d", total, w.Limits.MaxTotalBytes)
	}
	return nil
}

func (w *Workspaces) put(ctx context.Context, key string, data []byte, contentType string) error {
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	return w.Blob.Put(ctx, key, bytes.NewReader(data), int64(len(data)), blob.PutOptions{
		ContentType: contentType, Metadata: map[string]string{"sha256": digest}, SHA256: digest,
	})
}

func action(had bool) string {
	if had {
		return domain.ActionModified
	}
	return domain.ActionCreated
}

// PutFiles is put_files.
func (w *Workspaces) PutFiles(ctx context.Context, workspaceID, taskID string, files []api.WorkspaceFile, opts api.WriteOptions) error {
	if len(files) == 0 {
		return nil
	}
	byPath := map[string]api.WorkspaceFile{}
	sizes := map[string]int64{}
	var order []string
	for _, f := range files {
		p, err := writable(f.Path)
		if err != nil {
			return err
		}
		if _, seen := byPath[p]; !seen {
			order = append(order, p)
		}
		byPath[p] = f
		sizes[p] = int64(len(f.Data))
	}
	if err := w.checkQuotas(ctx, workspaceID, taskID, sizes); err != nil {
		return err
	}
	for _, p := range order {
		f := byPath[p]
		key, err := w.fileKey(workspaceID, taskID, p)
		if err != nil {
			return err
		}
		_, statErr := w.Blob.Stat(ctx, key)
		if statErr != nil && !errors.Is(statErr, blob.ErrNotFound) {
			return statErr
		}
		ct := f.ContentType
		if ct == "" {
			ct = domain.ContentTypeOf(p)
		}
		if err := w.put(ctx, key, f.Data, ct); err != nil {
			return err
		}
		w.record(ctx, workspaceID, taskID, p, action(statErr == nil), opts.Actor)
	}
	return nil
}

// PutStream is PutFiles for one file read from body, spooled to local disk.
func (w *Workspaces) PutStream(ctx context.Context, workspaceID, taskID, filePath string, body io.Reader, contentType string, opts api.WriteOptions) (int64, error) {
	p, err := writable(filePath)
	if err != nil {
		return 0, err
	}
	key, err := w.fileKey(workspaceID, taskID, p)
	if err != nil {
		return 0, err
	}
	spool, err := os.CreateTemp("", "agentarea-task-file-*")
	if err != nil {
		return 0, fmt.Errorf("spooling %s: %w", p, err)
	}
	defer func() {
		_ = spool.Close()
		_ = os.Remove(spool.Name())
	}()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(spool, h), io.LimitReader(body, w.Limits.MaxFileBytes+1))
	if err != nil {
		return 0, fmt.Errorf("reading %s: %w", p, err)
	}
	if err := w.checkQuotas(ctx, workspaceID, taskID, map[string]int64{p: n}); err != nil {
		return 0, err
	}
	if _, err := spool.Seek(0, io.SeekStart); err != nil {
		return 0, err
	}
	_, statErr := w.Blob.Stat(ctx, key)
	if statErr != nil && !errors.Is(statErr, blob.ErrNotFound) {
		return 0, statErr
	}
	if contentType == "" {
		contentType = domain.ContentTypeOf(p)
	}
	digest := hex.EncodeToString(h.Sum(nil))
	if err := w.Blob.Put(ctx, key, spool, n, blob.PutOptions{
		ContentType: contentType, Metadata: map[string]string{"sha256": digest}, SHA256: digest,
	}); err != nil {
		return 0, err
	}
	w.record(ctx, workspaceID, taskID, p, action(statErr == nil), opts.Actor)
	return n, nil
}

// AttachObject is attach_object.
func (w *Workspaces) AttachObject(ctx context.Context, workspaceID, taskID, path string, src api.AttachSource, opts api.WriteOptions) error {
	clean, err := writable(path)
	if err != nil {
		return err
	}
	if !isSHA256(src.SHA256) {
		return wsInvalid("attach expected_sha256 is not a lowercase hex digest")
	}
	if src.Size < 0 {
		return wsInvalid("attach expected_size must be a non-negative integer")
	}
	if src.ContentType == "" {
		return wsInvalid("attach content_type is required")
	}
	source := strings.Trim(src.Key, "/")
	if source == "" || containsString(strings.Split(source, "/"), "..") {
		return wsInvalid("attach source key is invalid")
	}
	dest, err := w.fileKey(workspaceID, taskID, clean)
	if err != nil {
		return err
	}
	sourceKey := "workspaces/" + workspaceID + "/" + source
	head, err := w.Blob.Stat(ctx, sourceKey)
	if errors.Is(err, blob.ErrNotFound) {
		return wsInvalid("attach source object is missing: %s", domain.PyRepr(source))
	}
	if err != nil {
		return err
	}
	if head.SHA256 != src.SHA256 || head.Size != src.Size {
		return wsInvalid("attach source identity does not match the declared sha256/size")
	}
	if err := w.checkQuotas(ctx, workspaceID, taskID, map[string]int64{clean: src.Size}); err != nil {
		return err
	}
	existing, statErr := w.Blob.Stat(ctx, dest)
	switch {
	case statErr == nil && existing.SHA256 == src.SHA256 && existing.Size == src.Size:
		return nil
	case statErr != nil && !errors.Is(statErr, blob.ErrNotFound):
		return statErr
	}
	if err := w.Blob.Copy(ctx, sourceKey, dest, blob.CopyOptions{Replace: true, ContentType: src.ContentType, Metadata: map[string]string{"sha256": src.SHA256}}); err != nil {
		return err
	}
	w.record(ctx, workspaceID, taskID, clean, action(statErr == nil), opts.Actor)
	return nil
}

// importedFile is what an import last copied from a source object.
type importedFile struct {
	ETag   string `json:"etag"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

func (w *Workspaces) importIndexKey(workspaceID, taskID, source, target string) string {
	sum := sha256.Sum256([]byte(source + "\x00" + target))
	return domain.TaskKeyPrefix(workspaceID, taskID) + "/imports/" + hex.EncodeToString(sum[:8]) + ".json"
}

// ImportPrefix is import_workspace_prefix: the target mirrors the source,
// and a source object whose ETag the last import saw is not read again.
func (w *Workspaces) ImportPrefix(ctx context.Context, workspaceID, taskID, sourcePrefix, targetPrefix string, opts api.WriteOptions) error {
	if !identifierPattern.MatchString(workspaceID) {
		return wsInvalid("workspace_id must be an opaque path segment")
	}
	source := strings.Trim(sourcePrefix, "/")
	if source == "" || containsString(strings.Split(source, "/"), "..") {
		return wsInvalid("source prefix is invalid")
	}
	target, err := writable(targetPrefix)
	if err != nil {
		return err
	}
	if _, err := w.taskPrefix(workspaceID, taskID); err != nil {
		return err
	}
	srcPrefix := "workspaces/" + workspaceID + "/" + source + "/"
	sources := map[string]blob.Info{}
	sizes := map[string]int64{}
	for info, err := range w.Blob.List(ctx, srcPrefix) {
		if err != nil {
			return err
		}
		rel, err := normalize(info.Key[len(srcPrefix):])
		if err != nil {
			return err
		}
		tp, err := normalize(target + "/" + rel)
		if err != nil {
			return err
		}
		sources[tp] = info
		sizes[tp] = info.Size
	}
	if len(sources) > w.Limits.MaxFiles {
		return wsQuota("workspace import has %d files; limit is %d", len(sources), w.Limits.MaxFiles)
	}
	if err := w.checkQuotas(ctx, workspaceID, taskID, sizes); err != nil {
		return err
	}
	indexKey := w.importIndexKey(workspaceID, taskID, source, target)
	index := map[string]importedFile{}
	if err := w.getJSON(ctx, indexKey, &index); err != nil && !errors.Is(err, blob.ErrNotFound) {
		return err
	}
	present, err := w.stored(ctx, workspaceID, taskID, target+"/")
	if err != nil {
		return err
	}
	next := map[string]importedFile{}
	for _, tp := range sortedKeys(sources) {
		src := sources[tp]
		last, seen := index[tp]
		if _, there := present[tp]; there && seen && last.ETag == src.ETag && last.Size == src.Size {
			next[tp] = last
			continue
		}
		digest, err := w.copyHashed(ctx, src, domain.TaskFilesPrefix(workspaceID, taskID)+tp, tp)
		if err != nil {
			return err
		}
		next[tp] = importedFile{ETag: src.ETag, Size: src.Size, SHA256: digest}
		_, had := present[tp]
		w.record(ctx, workspaceID, taskID, tp, action(had), opts.Actor)
	}
	for tp, info := range present {
		if _, kept := sources[tp]; kept {
			continue
		}
		if err := w.Blob.Delete(ctx, info.Key); err != nil && !errors.Is(err, blob.ErrNotFound) {
			return err
		}
		w.record(ctx, workspaceID, taskID, tp, domain.ActionDeleted, opts.Actor)
	}
	body, err := json.Marshal(next)
	if err != nil {
		return err
	}
	return w.put(ctx, indexKey, body, "application/json")
}

// copyHashed copies one source object to key with its sha256 recorded, streaming it through
// a temporary file so a large file is never held in memory.
func (w *Workspaces) copyHashed(ctx context.Context, src blob.Info, key, relative string) (string, error) {
	rc, info, err := w.Blob.Get(ctx, src.Key)
	if err != nil {
		return "", err
	}
	defer func() { _ = rc.Close() }()
	spool, err := os.CreateTemp("", "agentarea-task-import-*")
	if err != nil {
		return "", fmt.Errorf("spooling %s: %w", relative, err)
	}
	defer func() {
		_ = spool.Close()
		_ = os.Remove(spool.Name())
	}()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(spool, h), io.LimitReader(rc, w.Limits.MaxFileBytes+1))
	if err != nil {
		return "", err
	}
	if n != src.Size {
		return "", wsInvalid("source object size changed during import: %s", domain.PyRepr(relative))
	}
	if _, err := spool.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	ct := info.ContentType
	if ct == "" {
		ct = domain.ContentTypeOf(relative)
	}
	digest := hex.EncodeToString(h.Sum(nil))
	if err := w.Blob.Put(ctx, key, spool, n, blob.PutOptions{
		ContentType: ct, Metadata: map[string]string{"sha256": digest}, SHA256: digest,
	}); err != nil {
		return "", err
	}
	return digest, nil
}

// ReferenceSkill writes the reference that shows pkg at inputs/skills/{dir}.
func (w *Workspaces) ReferenceSkill(ctx context.Context, workspaceID, taskID, dir string, pkg api.SkillPackage) error {
	if _, err := w.taskPrefix(workspaceID, taskID); err != nil {
		return err
	}
	if !domain.ValidSkillDir(dir) {
		return wsInvalid("skill directory %s is invalid", domain.PyRepr(dir))
	}
	ref := domain.SkillRef{Package: strings.TrimRight(pkg.Prefix, "/") + "/"}
	for _, f := range pkg.Files {
		ct := f.ContentType
		if ct == "" {
			ct = domain.ContentTypeOf(f.Path)
		}
		ref.Files = append(ref.Files, domain.SkillRefFile{Path: f.Path, Size: f.Size, SHA256: f.SHA256, ContentType: ct})
	}
	slices.SortFunc(ref.Files, func(a, b domain.SkillRefFile) int { return strings.Compare(a.Path, b.Path) })
	if err := ref.Validate(); err != nil {
		return wsInvalid("%s", err.Error())
	}
	body, err := json.Marshal(ref)
	if err != nil {
		return err
	}
	return w.put(ctx, domain.TaskSkillRefKey(workspaceID, taskID, dir), body, "application/json")
}

func (w *Workspaces) getJSON(ctx context.Context, key string, v any) error {
	rc, _, err := w.Blob.Get(ctx, key)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	dec := json.NewDecoder(io.LimitReader(rc, 16<<20))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func (w *Workspaces) skillRef(ctx context.Context, workspaceID, taskID, dir string) (domain.SkillRef, error) {
	var ref domain.SkillRef
	err := w.getJSON(ctx, domain.TaskSkillRefKey(workspaceID, taskID, dir), &ref)
	if errors.Is(err, blob.ErrNotFound) {
		return domain.SkillRef{}, ErrFileNotFound
	}
	if err != nil {
		return domain.SkillRef{}, err
	}
	if err := ref.Validate(); err != nil {
		return domain.SkillRef{}, wsInvalid("skill reference %s: %s", dir, err.Error())
	}
	return ref, nil
}

// skillFiles is every activated skill's files, by the path the task shows
// them at.
func (w *Workspaces) skillFiles(ctx context.Context, workspaceID, taskID string) (map[string]located, error) {
	out := map[string]located{}
	root := domain.TaskSkillRefsPrefix(workspaceID, taskID)
	for info, err := range w.Blob.List(ctx, root) {
		if err != nil {
			return nil, err
		}
		dir, ok := strings.CutSuffix(strings.TrimPrefix(info.Key, root), ".json")
		if !ok || !domain.ValidSkillDir(dir) {
			continue
		}
		ref, err := w.skillRef(ctx, workspaceID, taskID, dir)
		if err != nil {
			return nil, err
		}
		for _, f := range ref.Files {
			out[domain.TaskSkillsDir+"/"+dir+"/"+f.Path] = located{key: ref.Package + f.Path, sha: f.SHA256, size: f.Size, contentType: f.ContentType}
		}
	}
	return out, nil
}

// located is a task file's object and what its body must be.
type located struct {
	key, sha, contentType string
	size                  int64
}

func (w *Workspaces) locate(ctx context.Context, workspaceID, taskID, path string) (located, error) {
	clean, err := normalize(path)
	if err != nil {
		return located{}, err
	}
	if _, err := w.taskPrefix(workspaceID, taskID); err != nil {
		return located{}, err
	}
	if dir, rest, ok := domain.SplitSkillPath(clean); ok {
		if rest == "" {
			return located{}, ErrFileNotFound
		}
		ref, err := w.skillRef(ctx, workspaceID, taskID, dir)
		if err != nil {
			return located{}, err
		}
		f, ok := ref.File(rest)
		if !ok {
			return located{}, ErrFileNotFound
		}
		return located{key: ref.Package + f.Path, sha: f.SHA256, size: f.Size, contentType: f.ContentType}, nil
	}
	key := domain.TaskFilesPrefix(workspaceID, taskID) + clean
	info, err := w.Blob.Stat(ctx, key)
	if errors.Is(err, blob.ErrNotFound) {
		return located{}, ErrFileNotFound
	}
	if err != nil {
		return located{}, err
	}
	if !isSHA256(info.SHA256) {
		return located{}, wsInvalid("workspace file %s has no recorded sha256", domain.PyRepr(clean))
	}
	ct := info.ContentType
	if ct == "" {
		ct = domain.ContentTypeOf(clean)
	}
	return located{key: key, sha: info.SHA256, size: info.Size, contentType: ct}, nil
}

// Stream is the verified stream of a task file.
func (w *Workspaces) Stream(ctx context.Context, workspaceID, taskID, path string) (Verified, error) {
	at, err := w.locate(ctx, workspaceID, taskID, path)
	if err != nil {
		return Verified{}, err
	}
	rc, info, err := w.Blob.Get(ctx, at.key)
	if errors.Is(err, blob.ErrNotFound) {
		return Verified{}, ErrFileNotFound
	}
	if err != nil {
		return Verified{}, err
	}
	defer func() { _ = rc.Close() }()
	fail := wsInvalid("workspace file verification failed for %s", domain.PyRepr(path))
	if info.Size != at.size {
		return Verified{}, fail
	}
	body, err := verify(rc, at.size, at.sha, fail)
	if err != nil {
		return Verified{}, err
	}
	return Verified{Body: body, ContentType: at.contentType, Size: at.size}, nil
}

// DownloadURLs presigns the file at path, or every file under it.
func (w *Workspaces) DownloadURLs(ctx context.Context, workspaceID, taskID, path string, ttl time.Duration) ([]api.FileURL, error) {
	clean, err := normalize(strings.TrimSuffix(path, "/"))
	if err != nil {
		return nil, err
	}
	picked := map[string]located{}
	if at, err := w.locate(ctx, workspaceID, taskID, clean); err == nil {
		picked[clean] = at
	} else if !errors.Is(err, ErrFileNotFound) {
		return nil, err
	} else {
		files, err := w.stored(ctx, workspaceID, taskID, clean+"/")
		if err != nil {
			return nil, err
		}
		for p := range files {
			at, err := w.locate(ctx, workspaceID, taskID, p)
			if err != nil {
				return nil, err
			}
			picked[p] = at
		}
		skills, err := w.skillFiles(ctx, workspaceID, taskID)
		if err != nil {
			return nil, err
		}
		for p, at := range skills {
			if strings.HasPrefix(p, clean+"/") {
				picked[p] = at
			}
		}
	}
	if len(picked) == 0 {
		return nil, ErrFileNotFound
	}
	out := make([]api.FileURL, 0, len(picked))
	for _, p := range sortedKeys(picked) {
		at := picked[p]
		signed, err := w.Blob.PresignGet(ctx, at.key, ttl)
		if err != nil {
			return nil, err
		}
		out = append(out, api.FileURL{Path: p, URL: signed.URL, SHA256: at.sha, Size: at.size})
	}
	return out, nil
}

var artifactIDPattern = regexp.MustCompile(`^art_[0-9a-f]{32}$`)

// ArtifactURL presigns the one object an artifact id holds.
func (w *Workspaces) ArtifactURL(ctx context.Context, workspaceID, taskID, artifactID string, ttl time.Duration) (api.FileURL, error) {
	root, err := w.taskPrefix(workspaceID, taskID)
	if err != nil {
		return api.FileURL{}, err
	}
	if !artifactIDPattern.MatchString(artifactID) {
		return api.FileURL{}, ErrFileNotFound
	}
	var found []blob.Info
	for info, err := range w.Blob.List(ctx, root+"/artifacts/"+artifactID+"/") {
		if err != nil {
			return api.FileURL{}, err
		}
		found = append(found, info)
	}
	if len(found) != 1 {
		return api.FileURL{}, ErrFileNotFound
	}
	signed, err := w.Blob.PresignGet(ctx, found[0].Key, ttl)
	if err != nil {
		return api.FileURL{}, err
	}
	return api.FileURL{Path: path.Base(found[0].Key), URL: signed.URL, SHA256: found[0].SHA256, Size: found[0].Size}, nil
}

// Get reads a task file whole.
func (w *Workspaces) Get(ctx context.Context, workspaceID, taskID, path string) ([]byte, string, error) {
	v, err := w.Stream(ctx, workspaceID, taskID, path)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = v.Body.Close() }()
	data, err := io.ReadAll(v.Body)
	return data, v.ContentType, err
}

// Exists reports a task file.
func (w *Workspaces) Exists(ctx context.Context, workspaceID, taskID, path string) (bool, error) {
	_, err := w.locate(ctx, workspaceID, taskID, path)
	if errors.Is(err, ErrFileNotFound) {
		return false, nil
	}
	return err == nil, err
}

// Digest is a task file's sha256, without reading its body.
func (w *Workspaces) Digest(ctx context.Context, workspaceID, taskID, path string) (string, error) {
	at, err := w.locate(ctx, workspaceID, taskID, path)
	if err != nil {
		return "", err
	}
	return at.sha, nil
}

// GetObjectRef is get_object_ref: a verified task object read by its
// reference, the content-addressed objects/{sha256} an execution's stdout or
// stderr is kept at.
func (w *Workspaces) GetObjectRef(ctx context.Context, workspaceID, taskID string, ref map[string]any) ([]byte, error) {
	prefix, err := w.taskPrefix(workspaceID, taskID)
	if err != nil {
		return nil, err
	}
	rel := strOf(ref["relative_path"])
	digest := strOf(ref["sha256"])
	size, isNum := ref["size"].(json.Number)
	n, nerr := size.Int64()
	if rel == "" || !isNum || nerr != nil || n < 0 || n > w.Limits.MaxFileBytes || !isSHA256(digest) {
		return nil, wsInvalid("workspace object reference identity is invalid")
	}
	if _, err := normalize(rel); err != nil {
		return nil, err
	}
	key := prefix + "/objects/" + digest
	if strOf(ref["object_uri"]) != "s3://"+w.Bucket+"/"+key {
		return nil, wsInvalid("workspace object URI does not match its sha256")
	}
	rc, _, err := w.Blob.Get(ctx, key)
	if errors.Is(err, blob.ErrNotFound) {
		return nil, wsInvalid("workspace object identity is unavailable for %s", domain.PyRepr(rel))
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(io.LimitReader(rc, n+1))
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	if int64(len(data)) != n || hex.EncodeToString(sum[:]) != digest {
		return nil, wsInvalid("workspace object verification failed for %s", domain.PyRepr(rel))
	}
	return data, nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func intOf(v any) int64 {
	switch x := v.(type) {
	case json.Number:
		n, err := x.Int64()
		if err != nil {
			f, _ := x.Float64()
			return int64(f)
		}
		return n
	case bool:
		if x {
			return 1
		}
	}
	return 0
}

func strOf(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case nil:
		return ""
	case json.Number:
		return x.String()
	}
	return fmt.Sprint(v)
}
