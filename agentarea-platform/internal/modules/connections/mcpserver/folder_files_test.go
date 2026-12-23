package mcpserver

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	projectsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/api"
	sandboxapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
)

const (
	readFolder  = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	writeFolder = "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"
	otherFolder = "cccccccc-cccc-cccc-cccc-cccccccccccc"
)

// guestFolders lets the guest read readFolder and write writeFolder.
type guestFolders struct{}

func (guestFolders) FileURL(_ context.Context, _ authn.Caller, id, p string) (string, error) {
	return "https://api.example/v1/workspaces/acme/projects/" + id + "/files/download/" + p, nil
}

func (guestFolders) Authorize(_ context.Context, _ authn.Caller, id string, write bool) error {
	switch {
	case id == writeFolder:
		return nil
	case id == readFolder && !write:
		return nil
	case id == readFolder:
		return projectsapi.ErrNotWritable
	}
	return projectsapi.ErrProjectNotFound
}

// storeFiles records the paths the store was asked for.
type storeFiles struct {
	sandboxapi.PlatformFiles
	asked *[]string
}

func (f storeFiles) ListFiles(_ context.Context, _ scope.Workspace, prefix string, _ int) ([]sandboxapi.PlatformFile, error) {
	*f.asked = append(*f.asked, "list "+prefix)
	return nil, nil
}

func (f storeFiles) ReadFile(_ context.Context, _ scope.Workspace, p string) ([]byte, error) {
	*f.asked = append(*f.asked, "read "+p)
	return []byte("text"), nil
}

func (f storeFiles) OpenFile(_ context.Context, _ scope.Workspace, p string) (sandboxapi.FileStream, error) {
	*f.asked = append(*f.asked, "open "+p)
	return sandboxapi.FileStream{Size: 4}, nil
}

func (f storeFiles) StageUpload(_ context.Context, _ scope.Workspace, owner, name, _, _ string) (sandboxapi.StagedUpload, error) {
	*f.asked = append(*f.asked, "stage "+owner+" "+name)
	return sandboxapi.StagedUpload{ID: "ab/" + name, URL: "https://s3.test/put", ExpiresIn: time.Hour}, nil
}

func (f storeFiles) OpenStaged(_ context.Context, _ scope.Workspace, owner, id string) (sandboxapi.FileStream, error) {
	*f.asked = append(*f.asked, "staged "+owner+" "+id)
	return sandboxapi.FileStream{Size: 4}, nil
}

func (f storeFiles) PlanUploads(_ context.Context, _ scope.Workspace, _ string, entries []sandboxapi.UploadEntry) ([]sandboxapi.PlannedUpload, error) {
	*f.asked = append(*f.asked, "upload "+entries[0].Path)
	return []sandboxapi.PlannedUpload{{Path: entries[0].Path, Status: "upload"}}, nil
}

func (f storeFiles) ArchiveFile(_ context.Context, _ scope.Workspace, p string) (string, error) {
	*f.asked = append(*f.asked, "delete "+p)
	return ".trash/" + p, nil
}

func folderCaller(t *testing.T, member bool) context.Context {
	t.Helper()
	ws, err := scope.NewWorkspace(wsID, "acme")
	if err != nil {
		t.Fatal(err)
	}
	p := authn.Principal{UserID: "g1", AccessibleWorkspaces: []string{}, FolderWorkspaces: []string{wsID}}
	if member {
		p = authn.Principal{UserID: "u1", AccessibleWorkspaces: []string{wsID}, FolderWorkspaces: []string{}}
	}
	return authn.WithCaller(context.Background(), authn.Caller{Principal: p, Workspace: ws})
}

func TestAFolderGuestReachesOnlyTheFilesOfItsFolders(t *testing.T) {
	var asked []string
	ts := toolsetNamed(t, Providers{WorkspaceFiles: storeFiles{asked: &asked}, Folders: guestFolders{}}, "workspace_files")
	for _, c := range []struct {
		tool, args, asked string
		refused           bool
	}{
		{"workspace_files_list", `{}`, "", true},
		{"workspace_files_list", `{"prefix":"projects/"}`, "", true},
		{"workspace_files_list", `{"prefix":"projects/` + readFolder + `"}`, "list projects/" + readFolder + "/", false},
		{"workspace_files_list", `{"prefix":"projects/` + readFolder + `/wiki/"}`, "list projects/" + readFolder + "/wiki/", false},
		{"workspace_files_list", `{"prefix":"projects/` + otherFolder + `/"}`, "", true},
		{"workspace_files_list", `{"prefix":"projects/` + readFolder + `/../` + otherFolder + `/"}`, "", true},
		{"workspace_files_read", `{"path":"projects/` + readFolder + `/wiki/a.md"}`, "read projects/" + readFolder + "/wiki/a.md", false},
		{"workspace_files_read", `{"path":"projects/` + otherFolder + `/a.md"}`, "", true},
		{"workspace_files_read", `{"path":"projects/` + readFolder + `/./../` + otherFolder + `/a.md"}`, "", true},
		{"workspace_files_read", `{"path":"agents/notes.md"}`, "", true},
		{"workspace_files_read", `{"path":"projects/` + strings.ToUpper(readFolder) + `/a.md"}`, "", true},
		{"workspace_files_upload_urls", `{"files":[{"path":"projects/{` + writeFolder + `}/a.pdf","sha256":"00"}]}`, "", true},
		{"workspace_files_upload_urls", `{"files":[{"path":"projects/` + readFolder + `/raw/a.pdf","sha256":"00"}]}`, "", true},
		{"workspace_files_upload_urls", `{"files":[{"path":"projects/` + writeFolder + `/raw/a.pdf","sha256":"00"}]}`, "upload projects/" + writeFolder + "/raw/a.pdf", false},
		{"workspace_files_delete", `{"path":"projects/` + readFolder + `/raw/a.pdf"}`, "", true},
		{"workspace_files_delete", `{"path":"projects/` + writeFolder + `/raw/a.pdf"}`, "delete projects/" + writeFolder + "/raw/a.pdf", false},
	} {
		asked = nil
		res, err := ts.Call(folderCaller(t, false), authn.Principal{UserID: "g1"}, c.tool, json.RawMessage(c.args))
		refused := err != nil || res.IsError
		if refused != c.refused || strings.Join(asked, ",") != c.asked {
			t.Errorf("%s %s: refused=%v err=%v asked=%v", c.tool, c.args, refused, err, asked)
		}
	}
	asked = nil
	if _, err := ts.Call(folderCaller(t, true), authn.Principal{UserID: "u1"}, "workspace_files_list", json.RawMessage(`{}`)); err != nil || len(asked) != 1 || asked[0] != "list " {
		t.Fatalf("a member lists the whole workspace: %v %v", err, asked)
	}
}

func TestAFolderGuestSendsOnlyTheFilesOfItsFolders(t *testing.T) {
	var asked []string
	p := Providers{WorkspaceFiles: storeFiles{asked: &asked}, Folders: guestFolders{}}
	ctx := folderCaller(t, false)
	c, _ := authn.CallerFrom(ctx)
	f, err := p.OpenCallerFile(ctx, c, "projects/"+readFolder+"/raw/v.mp4")
	if err != nil || f.Name != "v.mp4" || f.Size != 4 || len(asked) != 1 {
		t.Fatalf("opened %+v, asked %v, %v", f, asked, err)
	}
	for _, name := range []string{"projects/" + otherFolder + "/v.mp4", "v.mp4", "projects/" + readFolder + "/../" + otherFolder + "/v.mp4"} {
		if _, err := p.OpenCallerFile(ctx, c, name); err == nil || len(asked) != 1 {
			t.Fatalf("%s: opened, asked %v", name, asked)
		}
	}
}

func TestAGuestUploadsAFileForACallWithoutAFolder(t *testing.T) {
	var asked []string
	p := Providers{WorkspaceFiles: storeFiles{asked: &asked}, Folders: guestFolders{}, ConnectorTools: fakeConnectorTools{&recorder{}}}
	ctx := folderCaller(t, false)
	res, err := toolsetNamed(t, p, "tools").Call(ctx, authn.Principal{UserID: "g1"}, "tools_upload_url", json.RawMessage(`{"name":"v.mp4","sha256":"00"}`))
	if err != nil || res.IsError || !strings.Contains(res.Content[0].Text, `"upload:ab/v.mp4"`) {
		t.Fatalf("answered %+v %v", res, err)
	}
	c, _ := authn.CallerFrom(ctx)
	f, err := p.OpenCallerFile(ctx, c, "upload:ab/v.mp4")
	if err != nil || f.Name != "v.mp4" || strings.Join(asked, ",") != "stage g1 v.mp4,staged g1 ab/v.mp4" {
		t.Fatalf("opened %+v, asked %v, %v", f, asked, err)
	}
}
