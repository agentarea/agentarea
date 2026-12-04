package api

import (
	"slices"
	"strings"
)

// WorkspaceRoot is a task sandbox's working directory: the shell shows a task
// file at WorkspaceRoot/<path>.
const WorkspaceRoot = "/workspace"

// PrivateDir is the sandbox's own area under WorkspaceRoot, never a task file.
const PrivateDir = ".agentarea"

// CacheDirs are the directories of package caches, which are rebuilt rather than kept: a
// sandbox's files are saved and handed between tasks without them. Build output is kept.
func CacheDirs() []string {
	return []string{"node_modules", ".venv", "venv", "__pycache__", ".cache", ".npm", ".pytest_cache"}
}

// InCache is true for a path under one of CacheDirs.
func InCache(p string) bool {
	dirs := CacheDirs()
	for _, seg := range strings.Split(p, "/") {
		if slices.Contains(dirs, seg) {
			return true
		}
	}
	return false
}

// ReservedRoots are the store's own top folders under a workspace: task files,
// upload staging, events and the trash. They are not workspace files.
func ReservedRoots() []string { return []string{"tasks", "staging", "events", ".trash"} }

// IsReservedPath is true for a path under one of ReservedRoots.
func IsReservedPath(p string) bool {
	for _, seg := range strings.Split(strings.TrimLeft(p, "/"), "/") {
		if seg == "" || seg == "." {
			continue
		}
		return slices.Contains(ReservedRoots(), seg)
	}
	return false
}
