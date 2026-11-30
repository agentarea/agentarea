package sandboxruntime

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	opensandbox "github.com/alibaba/OpenSandbox/sdks/sandbox/go"
)

type fakeOpenSandboxFiles struct {
	files map[string]string
	moves int
	perms opensandbox.PermissionsRequest
}

func (f *fakeOpenSandboxFiles) SetPermissions(_ context.Context, req opensandbox.PermissionsRequest) error {
	f.perms = req
	return nil
}

func (f *fakeOpenSandboxFiles) GetFileInfo(_ context.Context, path string) (map[string]opensandbox.FileInfo, error) {
	kind, ok := f.files[path]
	if !ok {
		return nil, &opensandbox.APIError{StatusCode: http.StatusNotFound}
	}
	owner := ""
	if path == WorkspaceRoot {
		owner = "sandbox"
	}
	return map[string]opensandbox.FileInfo{path: {Path: path, Type: kind, Owner: owner, Group: owner}}, nil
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
	f := &fakeOpenSandboxFiles{files: map[string]string{WorkspaceRoot: "directory", "/tmp/staged": "file", "/workspace/inputs/a.txt": "file"}}
	if err := commitOpenSandboxFile(ctx, f, "/tmp/staged", "/workspace/inputs/a.txt", 600); err != nil {
		t.Fatalf("replacing an existing file: %v", err)
	}
	f.files["/tmp/staged2"] = "file"
	if err := commitOpenSandboxFile(ctx, f, "/tmp/staged2", "/workspace/outputs/report/b.txt", 600); err != nil || f.moves != 2 {
		t.Fatalf("a new file: %v, moves %d", err, f.moves)
	}
	want := opensandbox.PermissionsRequest{
		"/workspace/outputs/report/b.txt": {Owner: "sandbox", Group: "sandbox", Mode: 600},
		"/workspace/outputs/report":       {Owner: "sandbox", Group: "sandbox", Mode: 755},
		"/workspace/outputs":              {Owner: "sandbox", Group: "sandbox", Mode: 755},
	}
	if fmt.Sprint(f.perms) != fmt.Sprint(want) {
		t.Fatalf("permissions = %v, want the file and its folders given to the workspace owner", f.perms)
	}
	f.files["/tmp/staged3"], f.files["/workspace/dir"] = "file", "directory"
	if err := commitOpenSandboxFile(ctx, f, "/tmp/staged3", "/workspace/dir", 600); err == nil {
		t.Fatal("a directory was replaced by a file")
	}
}
