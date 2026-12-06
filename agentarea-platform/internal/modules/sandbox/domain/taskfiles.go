package domain

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// A task's files live under workspaces/{ws}/tasks/{task}/. Each file the task
// holds is one object under files/, written whole and never shared between
// writers, so no write needs a lock or a conditional request. A skill the
// task activated is not copied: skill-refs/{dir}.json points at the skill's
// immutable package, and inputs/skills/{dir}/ resolves through it.

// TaskSkillsDir is where a task's activated skills appear.
const TaskSkillsDir = "inputs/skills"

var skillDirPattern = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N}-]{0,127}$`)

// TaskKeyPrefix is the task's root in the artifacts bucket.
func TaskKeyPrefix(workspaceID, taskID string) string {
	return "workspaces/" + workspaceID + "/tasks/" + taskID
}

// TaskFilesPrefix holds one object per task file, keyed by its path.
func TaskFilesPrefix(workspaceID, taskID string) string {
	return TaskKeyPrefix(workspaceID, taskID) + "/files/"
}

// TaskSkillRefsPrefix holds one reference per activated skill.
func TaskSkillRefsPrefix(workspaceID, taskID string) string {
	return TaskKeyPrefix(workspaceID, taskID) + "/skill-refs/"
}

// TaskSkillRefKey is the reference of the skill shown at inputs/skills/{dir}.
func TaskSkillRefKey(workspaceID, taskID, dir string) string {
	return TaskSkillRefsPrefix(workspaceID, taskID) + dir + ".json"
}

// TaskSavedMarkerKey records that the sandbox manager saved the task's sandbox files into
// files/ before the sandbox went.
func TaskSavedMarkerKey(workspaceID, taskID string) string {
	return TaskKeyPrefix(workspaceID, taskID) + "/sandbox-saved.json"
}

// TaskInputViewKey records the inputs a sandbox was given at revision.
func TaskInputViewKey(workspaceID, taskID, revision string) string {
	return TaskKeyPrefix(workspaceID, taskID) + "/input-views/" + revision + ".json"
}

// ValidSkillDir reports a directory name under inputs/skills.
func ValidSkillDir(dir string) bool { return skillDirPattern.MatchString(dir) }

// SplitSkillPath splits inputs/skills/{dir}/{rest}; rest is "" for the
// directory itself.
func SplitSkillPath(p string) (dir, rest string, ok bool) {
	after, found := strings.CutPrefix(p, TaskSkillsDir+"/")
	if !found {
		return "", "", false
	}
	dir, rest, _ = strings.Cut(after, "/")
	if !ValidSkillDir(dir) {
		return "", "", false
	}
	return dir, rest, true
}

// SkillRef is a task's reference to the package of a skill it activated,
// pinned to the version it activated.
type SkillRef struct {
	// Package is the package's key prefix in the artifacts bucket, ending in "/".
	Package string         `json:"package"`
	Files   []SkillRefFile `json:"files"`
}

// SkillRefFile is one file of the package, relative to Package.
type SkillRefFile struct {
	Path        string `json:"path"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
	ContentType string `json:"content_type"`
}

// Validate checks the reference stays inside the skills area and names each
// file by a clean relative path and a digest.
func (r SkillRef) Validate() error {
	if !strings.HasPrefix(r.Package, "skills/") || !strings.HasSuffix(r.Package, "/") ||
		strings.Contains(r.Package, "\\") || containsDotDot(strings.Split(r.Package, "/")) {
		return fmt.Errorf("skill package %q is outside the skills area", r.Package)
	}
	if len(r.Files) == 0 {
		return errors.New("skill reference lists no files")
	}
	seen := map[string]bool{}
	for _, f := range r.Files {
		clean, err := NormalizeWorkspacePath(f.Path)
		if err != nil || clean != f.Path {
			return fmt.Errorf("skill file path %q is not a clean relative path", f.Path)
		}
		if seen[f.Path] {
			return fmt.Errorf("skill file %q is listed twice", f.Path)
		}
		seen[f.Path] = true
		if f.Size < 0 || !IsSHA256(f.SHA256) {
			return fmt.Errorf("skill file %q has no size or sha256", f.Path)
		}
	}
	return nil
}

// File finds a file of the package by its path.
func (r SkillRef) File(p string) (SkillRefFile, bool) {
	for _, f := range r.Files {
		if f.Path == p {
			return f, true
		}
	}
	return SkillRefFile{}, false
}

// IsSHA256 reports a lowercase hex sha256 digest.
func IsSHA256(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func containsDotDot(parts []string) bool {
	for _, p := range parts {
		if p == ".." || p == "." {
			return true
		}
	}
	return false
}
