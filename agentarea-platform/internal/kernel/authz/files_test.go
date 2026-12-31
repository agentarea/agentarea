package authz

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type fileAnswers struct {
	held  map[string]bool
	asked int
	err   error
}

func (f *fileAnswers) BatchCheck(_ context.Context, items []CheckItem) ([]bool, error) {
	f.asked += len(items)
	out := make([]bool, len(items))
	for i, it := range items {
		out[i] = f.held[it.ObjectID]
	}
	return out, f.err
}

func TestFilesAllowedByOwnGrantOrAFolderAbove(t *testing.T) {
	grant := func(paths ...string) *fileAnswers {
		f := &fileAnswers{held: map[string]bool{}}
		for _, p := range paths {
			f.held[FileObjectID("w", p)] = true
		}
		return f
	}
	all := []string{"a.md", "context/a.md", "context/deep/b.md", "contexts/c.md", ".hidden/d.md"}
	for _, c := range []struct {
		name        string
		grants      []string
		paths, want []string
	}{
		{"nothing granted", nil, all, []string{}},
		{"all the files", []string{""}, all, all},
		{"a folder, not its namesake", []string{"context"}, all, []string{"context/a.md", "context/deep/b.md"}},
		{"one file", []string{"context/a.md"}, all, []string{"context/a.md"}},
		{"a dot folder is its own name", []string{"hidden"}, all, []string{}},
		{"all the files as a path", []string{""}, []string{""}, []string{""}},
		{"a folder is not all", []string{"context"}, []string{"", "context"}, []string{"context"}},
		{"spellings that are not canonical", []string{"", "context"},
			[]string{"/a.md", "context/../a.md", "./a.md", "context//a.md", "..", "../x", ".", "context/"}, []string{}},
	} {
		got, err := FilesAllowed(context.Background(), grant(c.grants...), "Agent:x", CanRead, "w", c.paths)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v %v, want %v", c.name, got, err, c.want)
		}
	}
	folder := grant("context")
	if _, err := FilesAllowed(context.Background(), folder, "Agent:x", CanRead, "w", []string{"context/a.md", "context/b.md", "context/c.md"}); err != nil || folder.asked != 2 {
		t.Errorf("asked %d about a granted folder's files, want its folder and the root", folder.asked)
	}
	down := &fileAnswers{err: errors.New("down")}
	if got, err := FilesAllowed(context.Background(), down, "Agent:x", CanRead, "w", all); err == nil || got != nil {
		t.Errorf("a graph that cannot answer: %v %v", got, err)
	}
}

func TestFileObjectIDIsTheWorkspacesOwn(t *testing.T) {
	if FileObjectID("w1", "a") == FileObjectID("w2", "a") || FileObjectID("w1", "a") == FileObjectID("w1", "b") {
		t.Error("two files share an id")
	}
}
