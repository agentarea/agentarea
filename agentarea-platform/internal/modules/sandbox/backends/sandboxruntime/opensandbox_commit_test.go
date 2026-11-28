package sandboxruntime

import (
	"context"
	"errors"
	"net/http"
	"testing"

	opensandbox "github.com/alibaba/OpenSandbox/sdks/sandbox/go"
)

type fakeOpenSandboxFiles struct {
	files map[string]string
	moves int
}

func (f *fakeOpenSandboxFiles) GetFileInfo(_ context.Context, path string) (map[string]opensandbox.FileInfo, error) {
	kind, ok := f.files[path]
	if !ok {
		return nil, &opensandbox.APIError{StatusCode: http.StatusNotFound}
	}
	return map[string]opensandbox.FileInfo{path: {Path: path, Type: kind}}, nil
}

func (f *fakeOpenSandboxFiles) DeleteFiles(_ context.Context, paths []string) error {
	for _, p := range paths {
		delete(f.files, p)
	}
	return nil
}

func (f *fakeOpenSandboxFiles) MoveFiles(_ context.Context, req opensandbox.MoveRequest) error {
	for _, m := range req {
		if _, exists := f.files[m.Dest]; exists {
			return errors.New("destination path already exists")
		}
		f.files[m.Dest] = f.files[m.Src]
		delete(f.files, m.Src)
		f.moves++
	}
	return nil
}

func TestAPutReplacesAFileOpenSandboxAlreadyHolds(t *testing.T) {
	ctx := context.Background()
	f := &fakeOpenSandboxFiles{files: map[string]string{"/tmp/staged": "file", "/workspace/inputs/a.txt": "file"}}
	if err := commitOpenSandboxFile(ctx, f, "/tmp/staged", "/workspace/inputs/a.txt"); err != nil {
		t.Fatalf("replacing an existing file: %v", err)
	}
	f.files["/tmp/staged2"] = "file"
	if err := commitOpenSandboxFile(ctx, f, "/tmp/staged2", "/workspace/inputs/b.txt"); err != nil || f.moves != 2 {
		t.Fatalf("a new file: %v, moves %d", err, f.moves)
	}
	f.files["/tmp/staged3"], f.files["/workspace/dir"] = "file", "directory"
	if err := commitOpenSandboxFile(ctx, f, "/tmp/staged3", "/workspace/dir"); err == nil {
		t.Fatal("a directory was replaced by a file")
	}
}
